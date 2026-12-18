// Run in go-cross v1.5.0 with the overlay in verification.md.
package backend

import (
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/misc/eip4844"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/txpool"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/kzg4844"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
)

func TestOIP32_BlobBlocks(t *testing.T) {
	t.Run("mainnet", func(t *testing.T) {
		runBlobChain(t, *params.CrossChainConfig, 1, []int{9, 1})
	})
	t.Run("zonezero", func(t *testing.T) {
		runBlobChain(t, *params.ZoneZeroChainConfig, 1, []int{9, 1})
	})
	t.Run("cancun_then_prague", func(t *testing.T) {
		runBlobChain(t, *params.CrossChainConfig, 2, []int{6, 9, 1})
	})
}

func runBlobChain(t *testing.T, cfg params.ChainConfig, pragueBlock uint64, counts []int) {
	// Keep the blocks inside the availability window and isolate blobs from PoSA.
	start := uint64(time.Now().Unix()) - 60
	cancun, prague := start+1, start+pragueBlock
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	author := crypto.PubkeyToAddress(key.PublicKey)
	cfg.CancunTime, cfg.PragueTime, cfg.BreakpointTime = &cancun, &prague, &prague
	cfg.BreakpointAlphaTime, cfg.BreakpointBravoTime, cfg.OsakaTime = nil, nil, nil
	cfg.Istanbul = &params.IstanbulConfig{EpochLength: 30000, BlockPeriodSeconds: 1, Validators: []common.Address{author}}
	extra, err := rlp.EncodeToBytes(&types.IstanbulExtra{
		VanityData: make([]byte, types.IstanbulExtraVanity), Validators: cfg.Istanbul.Validators,
	})
	require.NoError(t, err)
	genesis := &core.Genesis{
		Config: &cfg, Timestamp: start, ExtraData: extra, Mixhash: types.IstanbulDigest,
		Difficulty: big.NewInt(1), GasLimit: 10000000, BaseFee: big.NewInt(params.InitialBaseFee),
		Alloc: types.GenesisAlloc{author: {Balance: big.NewInt(1e18)}},
	}
	disk := rawdb.NewMemoryDatabase()
	defer disk.Close()
	ib := New(&cfg, key, nil, disk, nil)
	engine := beacon.New(ib)
	chain, err := core.NewBlockChain(disk, genesis, engine, nil)
	require.NoError(t, err)
	defer chain.Stop()
	parent := chain.Genesis()
	for i, count := range counts {
		h := makeHeader(parent, ib.config, &cfg)
		require.NoError(t, engine.Prepare(chain, h))
		h.Time, h.Coinbase = parent.Time()+1, author
		excess := eip4844.CalcExcessBlobGas(&cfg, parent.Header(), h.Time)
		if h.Time > prague {
			require.Equal(t, uint64(3*params.BlobTxBlobGasPerBlob), excess)
		} else {
			require.Zero(t, excess)
		}
		h.ExcessBlobGas, h.BlobGasUsed = &excess, new(uint64)
		if h.Time >= prague {
			h.RequestsHash = &types.EmptyRequestsHash
		}
		sc := oip32Sidecar(t, count)
		signer := types.MakeSigner(&cfg, h.Number, h.Time)
		tx, err := types.SignNewTx(key, signer, &types.BlobTx{
			ChainID: uint256.MustFromBig(cfg.ChainID), Nonce: uint64(i), To: common.HexToAddress("0xdead"),
			Gas: params.TxGas, GasTipCap: uint256.NewInt(1), GasFeeCap: uint256.NewInt(2 * params.GWei),
			BlobFeeCap: uint256.NewInt(1), BlobHashes: sc.BlobHashes(), Sidecar: sc,
		})
		require.NoError(t, err)
		opts := &txpool.ValidationOptions{Config: &cfg, Accept: 1 << types.BlobTxType, MaxSize: tx.Size(), MaxBlobCount: count}
		err = txpool.ValidateTransaction(tx, h, signer, opts)
		require.ErrorIs(t, err, core.ErrTxTypeNotSupported)
		require.ErrorContains(t, err, "Istanbul")

		state, err := chain.State()
		require.NoError(t, err)
		evm := vm.NewEVM(core.NewEVMBlockContext(h, chain, &author), state, &cfg, vm.Config{})
		core.PreExecution(t.Context(), h.ParentBeaconRoot, parent.Header(), &cfg, evm, h.Number, h.Time)
		state.SetTxContext(tx.Hash(), 0, 1)
		bare := tx.WithoutBlobTxSidecar()
		if count == 9 {
			// Osaka limits each transaction separately from the block maximum.
			osaka := cfg
			osaka.OsakaTime = &h.Time
			probe := state.Copy()
			post := vm.NewEVM(evm.Context, probe, &osaka, vm.Config{})
			_, _, err := core.ApplyTransaction(t.Context(), post, core.NewGasPool(h.GasLimit), probe, h, bare)
			post.Release()
			require.ErrorIs(t, err, core.ErrTooManyBlobs)
		}
		receipt, _, err := core.ApplyTransaction(t.Context(), evm, core.NewGasPool(h.GasLimit), state, h, bare)
		evm.Release()
		require.NoError(t, err)
		require.Equal(t, types.ReceiptStatusSuccessful, receipt.Status)
		require.Equal(t, uint64(count*params.BlobTxBlobGasPerBlob), receipt.BlobGasUsed)
		h.GasUsed, *h.BlobGasUsed = receipt.GasUsed, receipt.BlobGasUsed
		body := &types.Body{Transactions: types.Transactions{bare}, Withdrawals: types.Withdrawals{}}
		block, _, err := engine.FinalizeAndAssemble(chain, h, state, body, []*types.Receipt{receipt}, nil)
		require.NoError(t, err)
		h = block.Header()
		seals := []istanbul.SignedSeal{commitSeal(t, key, block)}
		require.NoError(t, ib.Engine().CommitHeader(chain, h, seals, new(big.Int)))
		sidecars := types.BlobSidecars{types.NewBlobSidecarFromTx(tx)}
		block = block.WithSidecars(sidecars).WithSeal(h)
		snap, err := ib.snapshot(chain, parent.NumberU64(), parent.Hash(), nil)
		require.NoError(t, err)
		checkBlobImport(t, chain, ib, snap.ValSet, block)
		require.Equal(t, sidecars, rawdb.ReadBlobSidecars(disk, block.Hash(), block.NumberU64()))
		parent = block
	}
}

func checkBlobImport(t *testing.T, chain *core.BlockChain, ib *Backend, validators istanbul.ValidatorSet, block *types.Block) {
	// Keep the header, commitments and transaction hashes fixed for both failure cases.
	bad := *block.Sidecars()[0]
	bad.BlobTxSidecar = *bad.Copy()
	bad.Blobs[0][31] ^= 1
	for reason, sidecars := range map[string]types.BlobSidecars{
		"blob info mismatch": nil,
		"invalid blob 0":     {&bad},
	} {
		invalid := block.WithSidecars(sidecars)
		_, err := ib.Engine().VerifyBlockProposal(chain, invalid, validators)
		require.ErrorIs(t, err, istanbul.ErrUnavailableBlobData)
		require.ErrorContains(t, err, reason)
		_, err = chain.InsertChain(types.Blocks{invalid})
		require.ErrorContains(t, err, reason)
	}
	_, err := ib.Engine().VerifyBlockProposal(chain, block, validators)
	require.NoError(t, err)
	_, err = chain.InsertChain(types.Blocks{block})
	require.NoError(t, err)
	require.Equal(t, block.Hash(), chain.CurrentBlock().Hash())
}

func oip32Sidecar(t *testing.T, count int) *types.BlobTxSidecar {
	var sc types.BlobTxSidecar
	for i := range count {
		blob := kzg4844.Blob{}
		blob[31] = byte(i + 1)
		commitment, err := kzg4844.BlobToCommitment(&blob)
		require.NoError(t, err)
		proof, err := kzg4844.ComputeBlobProof(&blob, commitment)
		require.NoError(t, err)
		sc.Blobs = append(sc.Blobs, blob)
		sc.Commitments = append(sc.Commitments, commitment)
		sc.Proofs = append(sc.Proofs, proof)
	}
	return &sc
}
