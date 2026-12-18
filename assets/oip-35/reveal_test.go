// Overlay in go-cross v1.5.0 alongside the OIP-24 reveal test.
package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/require"
)

func TestOIP35_Reveal(t *testing.T) {
	data, err := os.ReadFile(os.Getenv("OIP24_VECTORS"))
	require.NoError(t, err)
	var vectors []revealVector
	require.NoError(t, json.Unmarshal(data, &vectors))
	// The signed payload omits time. Reuse each real reveal on both sides of the preset time.
	want := map[uint64]string{
		34808967: "0x28d03a0e0b00829952aab6f9955356bd9dd4d2974a5ca67512ae8c03f0755a8a",
		34808968: "0x8843bfd0e6e7603e4011bf9ffda23bc6690cbeb0bd005d5fe3d207ee2427cf01",
	}
	for _, v := range vectors {
		word, ok := want[v.Number]
		if !ok || v.ChainID != params.CrossChainConfig.ChainID.Uint64() {
			continue
		}
		delete(want, v.Number)
		t.Run(fmt.Sprint(v.Number), func(t *testing.T) {
			cfg := *params.CrossChainConfig
			if v.Number == 34808967 {
				ist := *cfg.Istanbul
				ist.PoSA = nil
				cfg.Istanbul = &ist
			}
			require.Equal(t, uint64(1797919200), *cfg.BreakpointBravoTime)
			v.Timestamp = *cfg.BreakpointBravoTime - 1
			checkReveal(t, &cfg, v)
			v.Timestamp++
			v.MixDigest[15] = 0x32
			v.PrevRandao = common.HexToHash(word)
			checkReveal(t, &cfg, v)
		})
	}
	require.Empty(t, want)
}
