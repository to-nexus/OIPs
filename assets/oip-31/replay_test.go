package core_test

import (
	"maps"
	"math/big"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/backend"
	"github.com/ethereum/go-ethereum/contracts"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/stateless"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/ethclient/gethclient"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/ethereum/go-ethereum/trie"
	"github.com/ethereum/go-ethereum/triedb"
	"github.com/stretchr/testify/require"
)

func TestOIP31_Replay(t *testing.T) {
	t.Run("Mainnet", func(t *testing.T) {
		replayHistory(t, params.CrossChainConfig, "https://mainnet-archive.onechain.nexus:22001", 34808967,
			"0xaa41935146073766788f61c18b6543b6c35c225369235765ccf7e57c64f9403d")
	})
	t.Run("ZoneZero", func(t *testing.T) {
		replayHistory(t, params.ZoneZeroChainConfig, "https://testnet-archive.onechain.nexus:22001", 29365581,
			"0x4c5c1143b33e55c2a15baf9f2751337f8540e6984801740f138085c30645d015")
	})
}

func replayHistory(t *testing.T, cfg *params.ChainConfig, url string, height int64, childHash string) {
	ctx := t.Context()
	client, err := ethclient.DialContext(ctx, url)
	require.NoError(t, err)
	defer client.Close()
	genesis, err := client.HeaderByNumber(ctx, big.NewInt(0))
	require.NoError(t, err)
	parent, err := client.HeaderByNumber(ctx, big.NewInt(height-1))
	require.NoError(t, err)
	require.False(t, cfg.IsPrague(parent.Number, parent.Time))

	for _, n := range []int64{height, height + 1} {
		var block types.Block
		var raw hexutil.Bytes
		tag := hexutil.EncodeUint64(uint64(n))
		require.NoError(t, client.Client().CallContext(ctx, &raw, "debug_getRawBlock", tag))
		require.NoError(t, rlp.DecodeBytes(raw, &block))
		require.Equal(t, n, block.Number().Int64())
		require.Equal(t, parent.Hash(), block.ParentHash())
		if n == height+1 {
			require.Equal(t, common.HexToHash(childHash), block.Hash())
		}
		require.True(t, cfg.IsPrague(block.Number(), block.Time()))
		require.Equal(t, block.TxHash(), types.DeriveSha(block.Transactions(), trie.NewStackTrie(nil)))

		w, err := stateless.NewWitness(block.Header(), nil)
		require.NoError(t, err)
		w.Headers = []*types.Header{parent, genesis}
		// These older processors also touch the empty beacon roots account.
		paths := map[common.Address]map[string]common.Hash{params.BeaconRootsAddress: nil}
		if cfg == params.ZoneZeroChainConfig && n == height {
			zoneZeroPaths(t, client, &block, paths)
		} else {
			var data struct{ State, Codes []hexutil.Bytes }
			require.NoError(t, client.Client().CallContext(ctx, &data, "debug_executionWitness", tag))
			for _, node := range data.State {
				w.State[string(node)] = struct{}{}
			}
			for _, code := range data.Codes {
				w.AddCode(code)
			}
		}
		addProofs(t, client, w, paths)

		disk := w.MakeHashDB()
		defer disk.Close()
		rawdb.WriteCanonicalHash(disk, genesis.Hash(), 0)
		key, err := crypto.GenerateKey()
		require.NoError(t, err)
		engine := beacon.New(backend.New(istanbul.NewConfig(cfg), key, nil, disk, nil))
		chain, err := core.NewHeaderChain(disk, cfg, engine, nil)
		require.NoError(t, err)
		tdb := triedb.NewDatabase(disk, triedb.HashDefaults)
		defer tdb.Close()
		db, err := state.New(parent.Root, state.NewDatabase(tdb, nil))
		require.NoError(t, err)

		// These processors call the beacon roots account first, then history, then the signed suffix.
		require.NotNil(t, block.BeaconRoot())
		calls := 0
		hooks := &tracing.Hooks{OnSystemCallEnd: func() {
			calls++
			if calls != 2 {
				return
			}
			probe := db.Copy()
			evm := vm.NewEVM(core.NewEVMBlockContext(block.Header(), chain, nil), probe, cfg, vm.Config{})
			result, _, err := evm.StaticCall(common.Address{}, params.HistoryStorageAddress, common.BigToHash(parent.Number).Bytes(), 100000)
			require.NoError(t, err)
			require.NoError(t, probe.Error())
			if n == height {
				require.Empty(t, result)
			} else {
				require.Equal(t, parent.Hash().Bytes(), result)
			}
		}}
		res, err := core.NewStateProcessor(cfg, chain).Process(&block, db, vm.Config{Tracer: hooks})
		require.NoError(t, db.Error())
		require.NoError(t, err)
		require.GreaterOrEqual(t, calls, 2)
		require.Equal(t, params.HistoryStorageCode, db.GetCode(params.HistoryStorageAddress))
		require.Equal(t, common.HexToHash("0x6e49e66782037c0555897870e29fa5e552daf4719552131a0abce779daec0a5d"), db.GetCodeHash(params.HistoryStorageAddress))
		require.Equal(t, common.Hash{}, db.GetState(params.HistoryStorageAddress, common.BigToHash(big.NewInt((height-1)%8191))))
		require.NoError(t, core.NewBlockValidator(cfg, nil).ValidateState(&block, db, res, false))
		require.NoError(t, db.Error())
		parent = block.Header()
	}
}

// The archive's current registry cannot replay the four original ZoneZero initializers.
// Trace only the ordinary prefix and fetch the accessed paths at the parent root.
func zoneZeroPaths(t *testing.T, client *ethclient.Client, block *types.Block, paths map[common.Address]map[string]common.Hash) {
	ctx := t.Context()
	for _, addr := range []common.Address{
		params.SystemAddress, params.HistoryStorageAddress, params.BeneficiaryZoneZero,
		contracts.CrossExAddr, contracts.ValidatorSetAddr, contracts.StakeHubAddr, contracts.RewardHubAddr,
		contracts.ValidatorSlashAddr, common.HexToAddress("0xa002"), common.HexToAddress("0xa003"),
	} {
		paths[addr] = nil
	}
	require.Len(t, block.Transactions(), 9)
	for _, tx := range block.Transactions()[:5] {
		var trace map[common.Address]struct{ Storage map[string]common.Hash }
		opts := map[string]any{"tracer": "prestateTracer", "tracerConfig": map[string]bool{"disableCode": true}}
		require.NoError(t, client.Client().CallContext(ctx, &trace, "debug_traceTransaction", tx.Hash(), opts))
		for addr, account := range trace {
			if paths[addr] == nil {
				paths[addr] = make(map[string]common.Hash)
			}
			maps.Copy(paths[addr], account.Storage)
		}
	}
}

func addProofs(t *testing.T, client *ethclient.Client, w *stateless.Witness, paths map[common.Address]map[string]common.Hash) {
	ctx := t.Context()
	parent := w.Headers[0].Number
	geth := gethclient.New(client.Client())
	for addr, slots := range paths {
		proof, err := geth.GetProof(ctx, addr, slices.Sorted(maps.Keys(slots)), parent)
		require.NoError(t, err)
		nodes := proof.AccountProof
		for _, slot := range proof.StorageProof {
			nodes = append(nodes, slot.Proof...)
		}
		for _, node := range nodes {
			w.State[string(common.FromHex(node))] = struct{}{}
		}
		if proof.CodeHash != types.EmptyCodeHash {
			code, err := client.CodeAt(ctx, addr, parent)
			require.NoError(t, err)
			w.AddCode(code)
		}
	}
}
