package core_test

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/triedb"
	"github.com/stretchr/testify/require"
)

func TestOIP31_ProcessParentBlockHash(t *testing.T) {
	cfg := *params.CrossDev3ChainConfig
	zero := uint64(0)
	cfg.CancunTime, cfg.PragueTime = &zero, &zero
	spec := &core.Genesis{Config: &cfg, GasLimit: 30000000, Difficulty: big.NewInt(1)}
	require.NoError(t, core.MakeGenesis(spec, core.GenesisContracts{}))
	disk := rawdb.NewMemoryDatabase()
	defer disk.Close()
	tdb := triedb.NewDatabase(disk, triedb.HashDefaults)
	defer tdb.Close()
	genesis, err := spec.Commit(disk, tdb, nil)
	require.NoError(t, err)
	db, err := state.New(genesis.Root(), state.NewDatabase(tdb, state.NewCodeDB(disk)))
	require.NoError(t, err)
	addr := params.HistoryStorageAddress
	require.Equal(t, uint64(1), db.GetNonce(addr))
	require.Equal(t, params.HistoryStorageCode, db.GetCode(addr))
	require.Equal(t, common.HexToHash("0x6e49e66782037c0555897870e29fa5e552daf4719552131a0abce779daec0a5d"), db.GetCodeHash(addr))

	run := func(n int64, hash common.Hash) *vm.EVM {
		ctx := vm.BlockContext{BlockNumber: big.NewInt(n), Time: uint64(n), CanTransfer: core.CanTransfer, Transfer: core.Transfer}
		evm := vm.NewEVM(ctx, db, &cfg, vm.Config{})
		t.Cleanup(evm.Release)
		core.ProcessParentBlockHash(hash, evm, nil)
		db.Prepare(evm.GetRules(), common.Address{}, common.Address{}, nil, nil, nil)
		require.False(t, db.AddressInAccessList(addr))
		return evm
	}
	word := func(n int64) []byte { return common.BigToHash(big.NewInt(n)).Bytes() }
	check := func(evm *vm.EVM, input, want []byte, wantErr error) {
		t.Helper()
		out, _, err := evm.StaticCall(common.Address{}, addr, input, vm.NewGasBudget(100000, 0))
		require.ErrorIs(t, err, wantErr)
		require.Equal(t, want, out)
		require.NoError(t, db.Error())
	}

	first := run(1, genesis.Hash())
	check(first, word(0), genesis.Hash().Bytes(), nil)
	for _, input := range [][]byte{nil, make([]byte, 31), make([]byte, 33), word(1), word(2)} {
		check(first, input, nil, vm.ErrExecutionReverted)
	}
	t.Run("reverted system call", func(t *testing.T) {
		copy := db.Copy()
		// Write slot zero and revert so a leaked write changes the genesis hash.
		copy.SetCode(addr, common.FromHex("0x60015f555f5ffd"), tracing.CodeChangeUnspecified)
		evm := vm.NewEVM(first.Context, copy, &cfg, vm.Config{})
		defer evm.Release()
		core.ProcessParentBlockHash(common.Hash{}, evm, nil)
		require.Equal(t, genesis.Hash(), copy.GetState(addr, common.Hash{}))
		require.NoError(t, copy.Error())
	})

	// Jump directly to the two ends of the first window with synthetic parent hashes.
	last := run(8191, common.BigToHash(big.NewInt(8190)))
	check(last, word(0), genesis.Hash().Bytes(), nil)
	check(last, word(8190), word(8190), nil)
	check(last, word(1), word(0), nil)
	wrapped := run(8192, common.BigToHash(big.NewInt(8191)))
	check(wrapped, word(0), nil, vm.ErrExecutionReverted)
	check(wrapped, word(8191), word(8191), nil)
	require.Equal(t, common.BigToHash(big.NewInt(8191)), db.GetState(addr, common.Hash{}))
}
