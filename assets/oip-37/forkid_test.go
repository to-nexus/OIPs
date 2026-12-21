// Overlay in go-cross v1.5.0 core/forkid.
package forkid

import (
	"encoding/binary"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/core"
	"github.com/stretchr/testify/require"
)

func TestOIP37_ForkID(t *testing.T) {
	for _, tc := range []struct {
		name          string
		genesis       *core.Genesis
		at            uint64
		before, after uint32
	}{
		{"ZoneZero", core.DefaultZoneZeroGenesisBlock(), 1794286800, 0x88d73a5c, 0x4b760fd8},
		{"mainnet", core.DefaultCrossGenesisBlock(), 1797919200, 0x3950beda, 0x0824211c},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, genesis := tc.genesis.Config, tc.genesis.ToBlock()
			require.Equal(t, tc.at, *cfg.BreakpointBravoTime)
			require.Equal(t, tc.at, *cfg.OsakaTime)
			// All block-number forks in these presets are active at genesis.
			number := big.NewInt(1)
			require.False(t, cfg.IsBreakpointBravo(number, tc.at-1))
			require.True(t, cfg.IsBreakpointBravo(number, tc.at))
			require.True(t, cfg.IsBreakpointBravo(number, tc.at+1))
			noLondon := *cfg
			noLondon.LondonBlock = nil
			require.False(t, noLondon.IsBreakpointBravo(number, tc.at))

			before := NewID(cfg, genesis, 1, tc.at-1)
			after := NewID(cfg, genesis, 1, tc.at)
			require.Equal(t, tc.before, binary.BigEndian.Uint32(before.Hash[:]))
			require.Equal(t, tc.at, before.Next)
			require.Equal(t, tc.after, binary.BigEndian.Uint32(after.Hash[:]))
			require.Zero(t, after.Next)
			filter := newFilter(cfg, genesis, func() (uint64, uint64) { return 1, tc.at })
			require.NoError(t, filter(before))
			require.NoError(t, filter(after))
			require.ErrorIs(t, filter(ID{Hash: before.Hash}), ErrRemoteStale)
			require.ErrorIs(t, filter(ID{Hash: before.Hash, Next: tc.at + 1}), ErrRemoteStale)

			// Either fork alone contributes the same timestamp to the fork ID.
			noOsaka := *cfg
			noOsaka.OsakaTime = nil
			require.True(t, noOsaka.IsBreakpointBravo(number, tc.at))
			require.False(t, noOsaka.IsOsaka(number, tc.at))
			require.Equal(t, before, NewID(&noOsaka, genesis, 1, tc.at-1))
			require.Equal(t, after, NewID(&noOsaka, genesis, 1, tc.at))

			noBravo := *cfg
			noBravo.BreakpointBravoTime = nil
			require.False(t, noBravo.IsBreakpointBravo(number, tc.at))
			require.True(t, noBravo.IsOsaka(number, tc.at))
			require.Equal(t, before, NewID(&noBravo, genesis, 1, tc.at-1))
			require.Equal(t, after, NewID(&noBravo, genesis, 1, tc.at))
			require.Nil(t, cfg.CheckCompatible(&noBravo, 1, tc.at-1))
			conflict := cfg.CheckCompatible(&noBravo, 1, tc.at)
			require.NotNil(t, conflict)
			require.Equal(t, "BreakpointBravo fork timestamp", conflict.What)
			require.Equal(t, tc.at-1, conflict.RewindToTime)
		})
	}
}
