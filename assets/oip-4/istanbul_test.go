// Run in go-cross v1.5.0 with the overlay described in verification.md.
package backend

import (
	"math"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/stretchr/testify/require"
)

// TestOIP4_Presets checks the network genesis blocks and the published PREVRANDAO vector.
func TestOIP4_Presets(t *testing.T) {
	for _, tc := range []struct {
		genesis *core.Genesis
		hash    common.Hash
	}{
		{core.DefaultCrossGenesisBlock(), params.CrossGenesisHash},
		{core.DefaultZoneZeroGenesisBlock(), params.ZoneZeroGenesisHash},
	} {
		cfg := tc.genesis.Config
		block := tc.genesis.ToBlock()
		require.Equal(t, tc.hash, block.Hash())
		require.Equal(t, big.NewInt(1), block.Difficulty())
		require.Equal(t, big.NewInt(math.MaxInt64), cfg.TerminalTotalDifficulty)
		require.True(t, cfg.IsIstanbulConsensus())
		rules := cfg.Rules(block.Number(), false, block.Time())
		require.True(t, rules.IsShanghai && rules.IsAdventure)
	}
	h := &types.Header{
		Number:     big.NewInt(1),
		Difficulty: big.NewInt(1),
		MixDigest:  common.HexToHash("0x43726f737320497374616e62756c2e200123456789abcdef0123456789abcdef"),
	}
	ctx := core.NewEVMBlockContext(h, nil, &h.Coinbase)
	require.NotNil(t, ctx.Random)
	require.Equal(t, "0x8a0657ff121883007437d73266604532ec282b3434f6719c66eb914f8ed66fff", ctx.Random.Hex())
}

// TestOIP4_Shanghai imports signed Istanbul blocks before, at and after Shanghai.
func TestOIP4_Shanghai(t *testing.T) {
	shanghai, later := uint64(2), uint64(3)
	for _, tc := range []struct {
		name      string
		adventure *uint64
	}{
		{"simultaneous", &shanghai},
		{"delayed", &later},
		{"disabled", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key, err := crypto.GenerateKey()
			require.NoError(t, err)
			signer := crypto.PubkeyToAddress(key.PublicKey)
			cfg := *params.TestChainConfig
			cfg.Ethash = nil
			cfg.Istanbul = &params.IstanbulConfig{EpochLength: 30000, BlockPeriodSeconds: 1, Validators: []common.Address{signer}}
			cfg.ShanghaiTime, cfg.AdventureTime = &shanghai, tc.adventure
			extra, err := rlp.EncodeToBytes(&types.IstanbulExtra{
				VanityData: make([]byte, types.IstanbulExtraVanity), Validators: cfg.Istanbul.Validators,
			})
			require.NoError(t, err)
			genesis := &core.Genesis{
				Config: &cfg, ExtraData: extra, Mixhash: types.IstanbulDigest,
				Difficulty: big.NewInt(1), GasLimit: 10_000_000, BaseFee: big.NewInt(params.InitialBaseFee),
			}
			db := rawdb.NewMemoryDatabase()
			defer db.Close()
			backend := New(&cfg, key, nil, db, nil)
			engine := beacon.New(backend)
			chain, err := core.NewBlockChain(db, genesis, engine, nil)
			require.NoError(t, err)
			defer chain.Stop()
			parent := chain.Genesis()
			require.Equal(t, big.NewInt(1), chain.GetTd(parent.Hash(), 0))
			for timestamp := uint64(1); timestamp <= 3; timestamp++ {
				h := makeHeader(parent, backend.config, &cfg)
				require.Equal(t, timestamp, h.Time)
				rules := cfg.Rules(h.Number, false, timestamp)
				require.Equal(t, timestamp >= shanghai, rules.IsShanghai)
				require.False(t, rules.IsCancun)
				require.Equal(t, tc.adventure != nil && timestamp >= *tc.adventure, rules.IsAdventure)
				require.Equal(t, rules.IsShanghai && !rules.IsAdventure, cfg.IsPostMerge(h.Number.Uint64(), timestamp))

				h.Difficulty = nil
				require.NoError(t, engine.Prepare(chain, h))
				require.Equal(t, big.NewInt(1), h.Difficulty)
				// Prepare uses wall time. Restore the fixture time before signing.
				h.Time, h.Coinbase = timestamp, signer
				state, err := chain.State()
				require.NoError(t, err)
				block, _, err := engine.FinalizeAndAssemble(chain, h, state, &types.Body{}, nil, nil)
				require.NoError(t, err)
				h = block.Header()
				seals := []istanbul.SignedSeal{commitSeal(t, key, block)}
				require.NoError(t, backend.Engine().CommitHeader(chain, h, seals, new(big.Int)))
				parent = block.WithSeal(h)
				require.NoError(t, engine.VerifyHeader(chain, h))
				_, err = chain.InsertChain(types.Blocks{parent})
				require.NoError(t, err)
				require.Equal(t, parent.Hash(), chain.CurrentBlock().Hash())
				require.Equal(t, new(big.Int).Add(h.Number, common.Big1), chain.GetTd(parent.Hash(), parent.NumberU64()))

				ctx := core.NewEVMBlockContext(h, chain, &signer)
				require.NotNil(t, ctx.Random)
				require.Equal(t, crypto.Keccak256Hash(h.MixDigest[:]), *ctx.Random)
				env := &runtime.Config{
					ChainConfig: &cfg, BlockNumber: h.Number, Time: timestamp, Random: ctx.Random, Difficulty: h.Difficulty,
				}
				// Return PREVRANDAO using PUSH0 for the memory offsets.
				out, _, err := runtime.Execute(common.FromHex("0x445f5260205ff3"), nil, env)
				if timestamp < shanghai {
					require.ErrorAs(t, err, new(*vm.ErrInvalidOpCode))
					require.ErrorContains(t, err, "PUSH0")
				} else {
					require.NoError(t, err)
					require.Equal(t, ctx.Random.Bytes(), out)
				}
			}
		})
	}
}

// TestOIP4_InvalidDifficulty changes only the difficulty of a signed header.
func TestOIP4_InvalidDifficulty(t *testing.T) {
	chain, block := newBeaconTestChain(t)
	require.NoError(t, chain.Engine().VerifyHeader(chain, block.Header()))
	for _, difficulty := range []int64{0, 2} {
		h := block.Header()
		h.Difficulty = big.NewInt(difficulty)
		bad := block.WithSeal(h)
		require.ErrorIs(t, chain.Engine().VerifyHeader(chain, h), istanbul.ErrInvalidDifficulty)
		_, err := chain.InsertHeaderChain([]*types.Header{h})
		require.ErrorIs(t, err, istanbul.ErrInvalidDifficulty)
		_, err = chain.InsertHeadersBeforeCutoff([]*types.Header{h})
		require.ErrorIs(t, err, istanbul.ErrInvalidDifficulty)
		_, err = chain.InsertReceiptChain(types.Blocks{bad}, []rlp.RawValue{rlp.EmptyList}, 0)
		require.ErrorIs(t, err, istanbul.ErrInvalidDifficulty)
		_, noHeadErr := chain.InsertBlockWithoutSetHead(t.Context(), bad, false)
		_, importErr := chain.InsertChain(types.Blocks{bad})
		for _, err := range []error{noHeadErr, importErr} {
			if difficulty == 0 {
				require.ErrorContains(t, err, "rejecting post-merge (difficulty 0)")
			} else {
				require.ErrorIs(t, err, istanbul.ErrInvalidDifficulty)
			}
		}
		require.False(t, chain.HasHeader(bad.Hash(), bad.NumberU64()))
		require.False(t, chain.HasBlock(bad.Hash(), bad.NumberU64()))
		require.Equal(t, chain.Genesis().Hash(), chain.CurrentBlock().Hash())
	}
}
