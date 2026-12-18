// Run in go-cross v1.5.0 with the overlay in verification.md.
package vm

import (
	"bytes"
	"encoding/json"
	"math/big"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/require"
)

func TestOIP27_Precompile(t *testing.T) {
	var v struct {
		Single, Aggregate, Duplicate hexutil.Bytes
		OutsideG1, OutsideG2         hexutil.Bytes
	}
	raw, err := os.ReadFile(os.Getenv("OIP27_VECTORS"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &v))
	require.Len(t, v.Single, 176)
	require.Len(t, v.Aggregate, 224)
	require.Len(t, v.Duplicate, 224)
	require.Len(t, v.OutsideG1, 48)
	require.Len(t, v.OutsideG2, 96)
	replace := func(input []byte, offset int, field []byte) []byte {
		out := bytes.Clone(input)
		copy(out[offset:], field)
		return out
	}
	infinity := make([]byte, 96)
	infinity[0] = 0xc0
	cases := []struct {
		name  string
		input []byte
		keys  uint64
		want  []byte
		err   error
	}{
		{"single", v.Single, 1, []byte{1}, nil},
		{"aggregate", v.Aggregate, 2, []byte{1}, nil},
		{"duplicate", v.Duplicate, 2, []byte{1}, nil},
		{"wrong message", replace(v.Single, 0, []byte{0xff}), 1, nil, nil},
		{"wrong aggregate message", replace(v.Aggregate, 0, []byte{0xff}), 2, nil, nil},
		{"signature at infinity", replace(v.Single, 32, infinity), 1, nil, nil},
		{"key at infinity", replace(v.Single, 128, infinity[:48]), 1, nil, errBLSInvalidPublicKey},
		{"invalid signature", replace(v.Single, 32, make([]byte, 96)), 1, nil, errBLSInvalidSignature},
		{"invalid key", replace(v.Single, 128, make([]byte, 48)), 1, nil, errBLSInvalidPublicKey},
		{"signature outside subgroup", replace(v.Single, 32, v.OutsideG2), 1, nil, errBLSInvalidSignature},
		{"key outside subgroup", replace(v.Single, 128, v.OutsideG1), 1, nil, errBLSInvalidPublicKey},
		{"bad second key", replace(v.Aggregate, 176, v.OutsideG1), 2, nil, errBLSInvalidPublicKey},
		{"no key", v.Single[:128], 0, nil, errBLS12381InvalidInputLength},
		{"trailing byte", append(bytes.Clone(v.Single), 0), 0, nil, errBLS12381InvalidInputLength},
	}
	addr := common.HexToAddress("0xc0")
	cfg := *params.CrossChainConfig
	// Select the maps independently of a council and of each other.
	plain := cfg
	plain.BreakpointTime = nil
	istanbul := *plain.Istanbul
	istanbul.PoSA = nil
	plain.Istanbul = &istanbul
	for _, fork := range []struct {
		name       string
		config     *params.ChainConfig
		time, base uint64
		last       byte
	}{
		{"before Breakpoint", &cfg, *cfg.BreakpointTime - 1, 0, 9},
		{"Prague only", &plain, *cfg.PragueTime, 0, 17},
		{"Breakpoint", &cfg, *cfg.BreakpointTime, 1000, 17},
		{"before Osaka", &cfg, *cfg.OsakaTime - 1, 1000, 17},
		{"Osaka", &cfg, *cfg.OsakaTime, 150500, 17},
		{"Osaka without Breakpoint", &plain, *cfg.OsakaTime, 150500, 17},
	} {
		t.Run(fork.name, func(t *testing.T) {
			db, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
			require.NoError(t, err)
			ctx := BlockContext{BlockNumber: big.NewInt(1), Time: fork.time}
			evm := NewEVM(ctx, db, fork.config, Config{})
			defer evm.Release()
			var want []common.Address
			for i := byte(1); i <= fork.last; i++ {
				want = append(want, common.BytesToAddress([]byte{i}))
			}
			if fork.base != 0 {
				want = append(want, addr)
			}
			if fork.base == 150500 {
				want = append(want, common.HexToAddress("0x100"))
			}
			warm := ActivePrecompiles(evm.chainRules)
			require.ElementsMatch(t, want, warm)
			require.Len(t, evm.precompiles, len(want))
			// Keep 0xc0 distinct from sender, coinbase and destination.
			db.Prepare(evm.chainRules, common.Address{}, common.Address{}, nil, warm, nil)
			for _, a := range want {
				require.Contains(t, evm.precompiles, a)
				require.True(t, db.AddressInAccessList(a))
			}
			call := func(input []byte, gas uint64, want []byte, left uint64, wantErr error) {
				t.Helper()
				out, rem, err := evm.StaticCall(common.Address{}, addr, input, NewGasBudget(gas, 0))
				require.ErrorIs(t, err, wantErr)
				require.Equal(t, left, rem.ExecutionGas)
				require.True(t, bytes.Equal(want, out), "want %x, got %x", want, out)
			}
			if fork.base == 0 {
				require.False(t, db.AddressInAccessList(addr))
				call(v.Single, 4500, nil, 4500, nil)
				return
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					cost := fork.base + 3500*tc.keys
					require.Equal(t, cost, evm.precompiles[addr].RequiredGas(tc.input))
					call(tc.input, cost-1, nil, 0, ErrOutOfGas)
					call(tc.input, cost, tc.want, 0, tc.err)
					left := uint64(100)
					if tc.err != nil {
						left = 0
					}
					call(tc.input, cost+100, tc.want, left, tc.err)
				})
			}
		})
	}
}
