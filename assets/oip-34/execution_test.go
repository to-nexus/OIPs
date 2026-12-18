// Overlay this file into the tests package of go-cross v1.5.0.
package tests

import (
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/contracts"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/stretchr/testify/require"
)

func TestOIP34_Execution(t *testing.T) {
	for _, suite := range []struct {
		name, fork, dir string
		cases           int
	}{
		{"Adventure", "Shanghai", "for_shanghai/cancun/eip6780_selfdestruct", 129},
		{"Breakpoint", "Prague", "for_prague/cancun/eip6780_selfdestruct", 212},
		{"BLS", "Prague", "for_prague/prague/eip2537_bls_12_381_precompiles", 978},
	} {
		t.Run(suite.name, func(t *testing.T) {
			// Select the ONEchain instruction and precompile tables while preserving fixture fee accounting.
			original := Forks[suite.fork]
			cfg := *original
			cfg.AdventureTime = new(uint64)
			if suite.fork == "Prague" {
				cfg.BreakpointTime = new(uint64)
			}
			Forks[suite.fork] = &cfg
			defer func() { Forks[suite.fork] = original }()

			called := make(map[common.Address]bool)
			hooks := &tracing.Hooks{OnEnter: func(_ int, op byte, _, to common.Address, _ []byte, _ uint64, _ *big.Int) {
				switch vm.OpCode(op) {
				case vm.CALL, vm.STATICCALL, vm.CALLCODE, vm.DELEGATECALL:
					called[to] = true
				}
			}}
			files, err := filepath.Glob(filepath.Join(os.Getenv("OIP34_FIXTURES"), "state_tests", suite.dir, "*", "*.json"))
			require.NoError(t, err)
			count, transfers := 0, 0
			for _, file := range files {
				data, err := os.ReadFile(file)
				require.NoError(t, err)
				var cases map[string]json.RawMessage
				require.NoError(t, json.Unmarshal(data, &cases))
				for name, raw := range cases {
					var test StateTest
					require.NoError(t, json.Unmarshal(raw, &test))
					// StateTest decodes roots but omits the fixture receipt.
					var gas struct {
						Post map[string][]struct {
							Receipt struct{ CumulativeGasUsed string }
						}
					}
					require.NoError(t, json.Unmarshal(raw, &gas))
					require.Len(t, test.Subtests(), 1, name)
					sub := test.Subtests()[0]
					require.Equal(t, suite.fork, sub.Fork, name)
					post := test.json.Post[sub.Fork][sub.Index]
					require.Empty(t, post.ExpectException, name)
					want, err := strconv.ParseUint(gas.Post[sub.Fork][sub.Index].Receipt.CumulativeGasUsed, 0, 64)
					require.NoError(t, err, name)
					st, root, used, err := test.RunNoVerify(sub, vm.Config{Tracer: hooks}, false, rawdb.HashScheme)
					require.NoError(t, err, name)
					logs := st.StateDB.Logs()
					st.Close()
					require.Equal(t, common.Hash(post.Root), root, name)
					require.Equal(t, want, used, name)
					// The fixtures have no Ethereum logs. Positive transfers can add OIP-3 logs.
					require.Equal(t, common.Hash(post.Logs), rlpHash([]*types.Log{}), name)
					for _, event := range logs {
						require.Equal(t, contracts.CrossExAddr, event.Address, name)
						require.Len(t, event.Topics, 3, name)
						require.Equal(t, common.HexToHash("0x1b49dfd76419ac50d37de77c8afd5e57b6472c9ddd8399f88dc61343356a462b"), event.Topics[0], name)
						require.Len(t, event.Data, 96, name)
						transfers++
					}
					count++
				}
			}
			require.Equal(t, suite.cases, count)
			if suite.name == "BLS" {
				for i := byte(0x0b); i <= 0x11; i++ {
					require.True(t, called[common.Address{19: i}], "no call to %#x", i)
				}
			}
			t.Logf("%d fixtures, %d transfer logs", count, transfers)
		})
	}
}
