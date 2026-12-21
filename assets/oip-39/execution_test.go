// Overlay in go-cross v1.5.0 core/vm.
package vm

import (
	"encoding/binary"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/require"
)

func TestOIP39_Execution(t *testing.T) {
	vectors, err := loadJson("p256Verify")
	require.NoError(t, err)
	require.NotEmpty(t, vectors)
	require.Equal(t, "CallP256Verify", vectors[0].Name)
	valid := common.FromHex(vectors[0].Input)
	require.Len(t, valid, 160)

	for _, cfg := range []*params.ChainConfig{params.ZoneZeroChainConfig, params.CrossChainConfig} {
		t.Run(cfg.ChainID.String()+"/before", func(t *testing.T) {
			checkOsakaEVM(t, cfg, *cfg.OsakaTime-1, false, valid)
		})
		t.Run(cfg.ChainID.String()+"/at", func(t *testing.T) {
			checkOsakaEVM(t, cfg, *cfg.OsakaTime, true, valid)
		})
	}
}

func checkOsakaEVM(t *testing.T, cfg *params.ChainConfig, ts uint64, osaka bool, valid []byte) {
	db, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	require.NoError(t, err)
	// Execute CLZ on the first calldata word and return the result.
	probe := common.HexToAddress("0x3939")
	db.SetCode(probe, common.FromHex("5f351e5f5260205ff3"), tracing.CodeChangeUnspecified)
	evm := NewEVM(BlockContext{BlockNumber: big.NewInt(1), Time: ts}, db, cfg, Config{})
	defer evm.Release()
	require.Equal(t, osaka, evm.chainRules.IsOsaka)
	require.Contains(t, evm.precompiles, common.HexToAddress("0xc0"))
	call := func(to common.Address, data []byte, gas uint64) ([]byte, GasBudget, error) {
		return evm.StaticCall(common.Address{}, to, data, NewGasBudget(gas, 0))
	}

	word := func(n int64) []byte { return big.NewInt(n).FillBytes(make([]byte, 32)) }
	for _, tc := range []struct {
		input []byte
		want  int64
	}{
		{word(0), 256},
		{word(1), 255},
		{common.RightPadBytes([]byte{0x80}, 32), 0},
	} {
		out, left, err := call(probe, tc.input, 23)
		if !osaka {
			require.ErrorContains(t, err, "invalid opcode: CLZ")
			continue
		}
		require.NoError(t, err)
		require.Zero(t, left.ExecutionGas)
		require.Equal(t, word(tc.want), out)
	}

	modexp := common.HexToAddress("0x05")
	minGas := uint64(200)
	if osaka {
		minGas = 500
	}
	_, _, err = call(modexp, nil, minGas-1)
	require.ErrorIs(t, err, ErrOutOfGas)
	_, left, err := call(modexp, nil, minGas)
	require.NoError(t, err)
	require.Zero(t, left.ExecutionGas)
	// Declare one operand length at a time without supplying operand bytes.
	for _, offset := range []int{30, 62, 94} {
		for _, size := range []uint16{1024, 1025} {
			header := make([]byte, 96)
			binary.BigEndian.PutUint16(header[offset:], size)
			_, _, err := call(modexp, header, 1_000_000)
			if osaka && size > 1024 {
				require.ErrorContains(t, err, "exceeded 1024 bytes")
			} else {
				require.NoError(t, err)
			}
		}
	}

	p256 := common.HexToAddress("0x100")
	if !osaka {
		out, left, err := call(p256, valid, 6900)
		require.NoError(t, err)
		require.Empty(t, out)
		require.Equal(t, uint64(6900), left.ExecutionGas)
		return
	}
	for _, tc := range []struct{ input, want []byte }{
		{valid, word(1)},
		{valid[:159], nil},
		{make([]byte, 160), nil},
	} {
		_, _, err := call(p256, tc.input, 6899)
		require.ErrorIs(t, err, ErrOutOfGas)
		out, left, err := call(p256, tc.input, 6900)
		require.NoError(t, err)
		require.Zero(t, left.ExecutionGas)
		require.Equal(t, tc.want, out)
	}
}
