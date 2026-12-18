// Run in go-cross v1.5.0 with the overlay in verification.md.
package backend

import (
	"crypto/sha256"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/stretchr/testify/require"
)

func TestOIP33_ForkOrder(t *testing.T) {
	for _, preset := range []*params.ChainConfig{params.CrossChainConfig, params.ZoneZeroChainConfig} {
		cfg := *preset
		require.Equal(t, *cfg.CancunTime, *cfg.PragueTime)
		require.Equal(t, map[string]common.Address{
			"HISTORY_STORAGE_ADDRESS": params.HistoryStorageAddress,
		}, cfg.ActiveSystemContracts(*cfg.PragueTime))
		lateGenesis := (&core.Genesis{Config: &cfg, Timestamp: *cfg.PragueTime}).ToBlock()
		checkBeaconEncoding(t, lateGenesis, true)
		require.Equal(t, common.Hash{}, *lateGenesis.BeaconRoot())
		require.Equal(t, common.Hash(sha256.Sum256(nil)), *lateGenesis.Header().RequestsHash)

		late := *cfg.PragueTime + 1
		cfg.CancunTime = &late
		require.ErrorContains(t, cfg.CheckConfigForkOrder(), "unsupported fork ordering")
		// The generic order check treats an unset Cancun as optional.
		cfg.CancunTime = nil
		require.NoError(t, cfg.CheckConfigForkOrder())
	}
}

func TestOIP33_Blocks(t *testing.T) {
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	author := crypto.PubkeyToAddress(key.PublicKey)
	cfg := *params.CrossChainConfig
	cancun, prague := uint64(2), uint64(3)
	cfg.CancunTime, cfg.PragueTime, cfg.BreakpointTime = &cancun, &prague, &prague
	cfg.BreakpointAlphaTime, cfg.BreakpointBravoTime, cfg.OsakaTime = nil, nil, nil
	cfg.Istanbul = &params.IstanbulConfig{EpochLength: 30000, BlockPeriodSeconds: 1, Validators: []common.Address{author}}
	extra, err := rlp.EncodeToBytes(&types.IstanbulExtra{
		VanityData: make([]byte, types.IstanbulExtraVanity), Validators: cfg.Istanbul.Validators,
	})
	require.NoError(t, err)
	genesis := &core.Genesis{
		Config: &cfg, ExtraData: extra, Mixhash: types.IstanbulDigest,
		Difficulty: big.NewInt(1), GasLimit: 10000000, BaseFee: big.NewInt(params.InitialBaseFee),
	}
	disk := rawdb.NewMemoryDatabase()
	defer disk.Close()
	ib := New(&cfg, key, nil, disk, nil)
	engine := beacon.New(ib)
	chain, err := core.NewBlockChain(disk, genesis, engine, nil)
	require.NoError(t, err)
	defer chain.Stop()

	// Genesis() holds only the header. Read the persisted body for the RLP check.
	parent := chain.GetBlockByNumber(0)
	require.NotNil(t, parent)
	checkBeaconEncoding(t, parent, true)
	for timestamp := uint64(1); timestamp <= prague; timestamp++ {
		h := makeHeader(parent, ib.config, &cfg)
		require.NoError(t, engine.Prepare(chain, h))
		h.Time, h.Coinbase = timestamp, author
		body := &types.Body{}
		if timestamp >= cancun {
			h.BlobGasUsed, h.ExcessBlobGas = new(uint64), new(uint64)
			body.Withdrawals = types.Withdrawals{}
		}
		if timestamp >= prague {
			h.RequestsHash = &types.EmptyRequestsHash
		}
		state, err := chain.State()
		require.NoError(t, err)
		evm := vm.NewEVM(core.NewEVMBlockContext(h, chain, &author), state, &cfg, vm.Config{})
		core.PreExecution(t.Context(), h.ParentBeaconRoot, parent.Header(), &cfg, evm, h.Number, timestamp)
		evm.Release()
		unsigned, _, err := engine.FinalizeAndAssemble(chain, h, state, body, nil, nil)
		require.NoError(t, err)
		sign := func(header *types.Header) *types.Block {
			seals := []istanbul.SignedSeal{commitSeal(t, key, unsigned.WithSeal(header))}
			require.NoError(t, ib.Engine().CommitHeader(chain, header, seals, new(big.Int)))
			return unsigned.WithSeal(header)
		}
		block := sign(unsigned.Header())
		require.NoError(t, engine.VerifyHeader(chain, block.Header()))
		checkBeaconEncoding(t, block, timestamp >= cancun)

		if timestamp < cancun {
			bad := unsigned.Header()
			bad.WithdrawalsHash = &types.EmptyWithdrawalsHash
			checkBeaconRejection(t, chain, sign(bad), "invalid withdrawalsHash")
			bad = unsigned.Header()
			bad.ParentBeaconRoot = new(common.Hash)
			checkBeaconRejection(t, chain, sign(bad), "invalid parentBeaconRoot")
			_, err = chain.InsertChain(types.Blocks{block.WithWithdrawals(types.Withdrawals{})})
			require.ErrorContains(t, err, "withdrawals present in block body")
		} else {
			for _, wrong := range []*common.Hash{nil, {1}} {
				bad := unsigned.Header()
				bad.WithdrawalsHash = wrong
				checkBeaconRejection(t, chain, sign(bad), "wrong WithdrawalsHash")
				bad = unsigned.Header()
				bad.ParentBeaconRoot = wrong
				checkBeaconRejection(t, chain, sign(bad), "invalid parentBeaconRoot")
			}
			_, err = chain.InsertChain(types.Blocks{block.WithWithdrawals(nil)})
			require.ErrorContains(t, err, "missing withdrawals in block body")
			_, err = chain.InsertChain(types.Blocks{block.WithWithdrawals(types.Withdrawals{{Amount: 1}})})
			require.ErrorContains(t, err, "withdrawals root hash mismatch")
		}

		bad := unsigned.Header()
		var expected []common.Address
		if timestamp < prague {
			bad.RequestsHash = &types.EmptyRequestsHash
			checkBeaconRejection(t, chain, sign(bad), "invalid RequestsHash")
		} else {
			bad.RequestsHash = nil
			checkBeaconRejection(t, chain, sign(bad), "nil RequestsHash")
			wrong := types.CalcRequestsHash([][]byte{{1, 2}})
			bad = unsigned.Header()
			bad.RequestsHash = &wrong
			invalid := sign(bad)
			require.NoError(t, engine.VerifyHeader(chain, invalid.Header()))
			snap, err := ib.snapshot(chain, parent.NumberU64(), parent.Hash(), nil)
			require.NoError(t, err)
			_, err = ib.Engine().VerifyBlockProposal(chain, invalid, snap.ValSet)
			require.NoError(t, err)
			_, err = chain.InsertBlockWithoutSetHead(t.Context(), invalid, false)
			require.ErrorContains(t, err, "invalid requests hash")
			_, err = chain.InsertChain(types.Blocks{invalid})
			require.ErrorContains(t, err, "invalid requests hash")
			expected = []common.Address{params.HistoryStorageAddress}
		}

		var calls []common.Address
		hooks := &tracing.Hooks{OnEnter: func(_ int, _ byte, _, to common.Address, _ []byte, _ uint64, _ *big.Int) {
			calls = append(calls, to)
		}}
		state, err = chain.State()
		require.NoError(t, err)
		res, err := chain.Processor().Process(t.Context(), block, state, nil, nil, vm.Config{Tracer: hooks}, nil)
		require.NoError(t, err)
		require.Equal(t, expected, calls)
		require.Empty(t, res.Requests)
		_, err = chain.InsertChain(types.Blocks{block})
		require.NoError(t, err)
		require.Equal(t, block.Hash(), chain.CurrentBlock().Hash())
		parent = block
	}
}

func checkBeaconEncoding(t *testing.T, block *types.Block, present bool) {
	t.Helper()
	raw, err := rlp.EncodeToBytes(block)
	require.NoError(t, err)
	var fields []rlp.RawValue
	require.NoError(t, rlp.DecodeBytes(raw, &fields))
	if present {
		require.Equal(t, 4, len(fields))
		require.Equal(t, rlp.RawValue{0xc0}, fields[3])
		require.True(t, block.Header().EmptyWithdrawalsHash())
	} else {
		require.Equal(t, 3, len(fields))
		require.Nil(t, block.Header().WithdrawalsHash)
	}
}

func checkBeaconRejection(t *testing.T, chain *core.BlockChain, bad *types.Block, reason string) {
	t.Helper()
	headers := []*types.Header{bad.Header()}
	require.ErrorContains(t, chain.Engine().VerifyHeader(chain, bad.Header()), reason)
	_, err := chain.InsertHeaderChain(headers)
	require.ErrorContains(t, err, reason)
	_, err = chain.InsertHeadersBeforeCutoff(headers)
	require.ErrorContains(t, err, reason)
	_, err = chain.InsertReceiptChain(types.Blocks{bad}, []rlp.RawValue{rlp.EmptyList}, 0)
	require.ErrorContains(t, err, reason)
	_, err = chain.InsertBlockWithoutSetHead(t.Context(), bad, false)
	require.ErrorContains(t, err, reason)
	_, err = chain.InsertChain(types.Blocks{bad})
	require.ErrorContains(t, err, reason)
	require.False(t, chain.HasHeader(bad.Hash(), bad.NumberU64()))
}
