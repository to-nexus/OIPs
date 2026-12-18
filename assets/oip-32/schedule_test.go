package eip4844

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/require"
)

func TestOIP32_Schedule(t *testing.T) {
	cancun := BlobConfig{Target: 3, Max: 6, UpdateFraction: 3338477}
	prague := BlobConfig{Target: 6, Max: 9, UpdateFraction: 5007716}
	for name, cfg := range map[string]*params.ChainConfig{"mainnet": params.CrossChainConfig, "zonezero": params.ZoneZeroChainConfig} {
		t.Run(name, func(t *testing.T) {
			fork := *cfg.CancunTime
			require.Equal(t, fork, *cfg.PragueTime)
			require.Equal(t, fork, *cfg.BreakpointTime)
			require.Zero(t, MaxBlobsPerBlock(cfg, fork-1))
			for _, ts := range []uint64{fork, *cfg.OsakaTime} {
				got, err := latestBlobConfig(cfg, ts)
				require.NoError(t, err)
				require.Equal(t, prague, got)
				excess := uint64(5007716)
				require.Equal(t, big.NewInt(2), CalcBlobFee(cfg, &types.Header{Time: ts, ExcessBlobGas: &excess}))
				used := uint64(6 * params.BlobTxBlobGasPerBlob)
				parent := &types.Header{BlobGasUsed: &used, ExcessBlobGas: new(uint64), BaseFee: big.NewInt(params.GWei)}
				require.Zero(t, CalcExcessBlobGas(cfg, parent, ts))
			}
		})
	}

	cfg := *params.CrossChainConfig
	fork := *cfg.BreakpointTime
	cfg.CancunTime = new(uint64)
	cfg.PragueTime, cfg.OsakaTime = nil, nil
	for _, tc := range []struct {
		name string
		ts   uint64
		want BlobConfig
		fee  int64
	}{
		{"cancun", fork - 1, cancun, 4},
		{"breakpoint_without_prague_time", fork, prague, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := latestBlobConfig(&cfg, tc.ts)
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
			excess := uint64(5007716)
			parent := &types.Header{Number: big.NewInt(1), Time: tc.ts - 1, ExcessBlobGas: new(uint64), BlobGasUsed: new(uint64)}
			h := &types.Header{Number: big.NewInt(2), Time: tc.ts, ExcessBlobGas: &excess, BlobGasUsed: new(uint64)}
			require.Equal(t, big.NewInt(tc.fee), CalcBlobFee(&cfg, h))
			require.ErrorContains(t, VerifyEIP4844Header(&cfg, parent, h), "invalid excessBlobGas")
			excess = 0
			*h.BlobGasUsed = uint64(tc.want.Max * params.BlobTxBlobGasPerBlob)
			require.NoError(t, VerifyEIP4844Header(&cfg, parent, h))
			*h.BlobGasUsed += params.BlobTxBlobGasPerBlob
			require.ErrorContains(t, VerifyEIP4844Header(&cfg, parent, h), "exceeds maximum")
			*h.BlobGasUsed = 1
			require.ErrorContains(t, VerifyEIP4844Header(&cfg, parent, h), "not a multiple")
			h.BlobGasUsed = nil
			require.ErrorContains(t, VerifyEIP4844Header(&cfg, parent, h), "missing blobGasUsed")
			h.BlobGasUsed, h.ExcessBlobGas = new(uint64), nil
			require.ErrorContains(t, VerifyEIP4844Header(&cfg, parent, h), "missing excessBlobGas")
		})
	}

	// Isolate the execution selector from the fork-name lookup used by eth_config.
	t.Run("bravo_without_breakpoint_or_prague", func(t *testing.T) {
		cfg.BreakpointTime = nil
		ts := *cfg.BreakpointBravoTime
		got, err := latestBlobConfig(&cfg, ts)
		require.NoError(t, err)
		require.Equal(t, cancun, got)
		require.Equal(t, cfg.BlobScheduleConfig.Prague, cfg.BlobConfig(cfg.LatestFork(ts)))
	})
}
