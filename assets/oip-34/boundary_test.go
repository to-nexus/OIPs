// Overlay this file into consensus/istanbul/engine in go-cross v1.5.0.
package engine

import (
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/validator"
	"github.com/ethereum/go-ethereum/consensus/misc/eip1559"
	"github.com/ethereum/go-ethereum/contracts"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/bls"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/require"
)

func TestOIP34_Boundary(t *testing.T) {
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	author := crypto.PubkeyToAddress(key.PublicKey)
	signer, err := bls.RandKey()
	require.NoError(t, err)
	// Align the boundary with a council period and keep Prepare ahead of the wall clock.
	at := (uint64(time.Now().Unix())/86400 + 1) * 86400
	for _, tc := range []struct {
		name       string
		height     int64
		interval   uint64
		configured bool
	}{
		{"on time", 300, 1, true},
		{"no PoSA section", 300, 2, false},
		{"skip at epoch", 300, 2, true},
		{"skip outside epoch", 301, 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := *params.CrossChainConfig
			cfg.CancunTime, cfg.PragueTime, cfg.BreakpointTime = &at, &at, &at
			cfg.OsakaTime, cfg.BreakpointBravoTime = nil, nil
			ist := *cfg.Istanbul
			ist.BlockPeriodSeconds = tc.interval
			if !tc.configured {
				ist.PoSA = nil
			}
			cfg.Istanbul = &ist
			parent := &types.Header{
				Number: big.NewInt(tc.height - 1), Time: at - 1, GasLimit: 30_000_000,
				BaseFee: big.NewInt(params.InitialBaseFee), MixDigest: types.IstanbulDigest,
			}
			chain := &mockChainHeaderReader{config: &cfg, headers: map[common.Hash]*types.Header{parent.Hash(): parent}}
			conf := istanbul.NewConfig(&cfg)
			conf.AllowedFutureBlockTime = 86402
			outgoing := []common.Address{author}
			set := validator.NewSet(outgoing, nil, conf.ProposerPolicy)
			e := NewEngine(conf, author, func(data []byte) ([]byte, error) {
				return crypto.Sign(crypto.Keccak256(data), key)
			}, nil, func(data []byte) ([]byte, error) {
				return signer.Sign(data).Marshal(), nil
			}, &mockIstanbulEngine{validators: outgoing}, &mockContractBackend{})
			h := &types.Header{
				ParentHash: parent.Hash(), Number: big.NewInt(tc.height), GasLimit: parent.GasLimit, UncleHash: types.EmptyUncleHash,
				BaseFee: eip1559.CalcBaseFee(&cfg, parent), WithdrawalsHash: &types.EmptyWithdrawalsHash, ParentBeaconRoot: new(common.Hash),
				BlobGasUsed: new(uint64), ExcessBlobGas: new(uint64), RequestsHash: &types.EmptyRequestsHash,
			}
			require.NoError(t, e.Prepare(chain, h, set))
			h.Coinbase = author
			require.Equal(t, parent.Time+tc.interval, h.Time)
			require.True(t, cfg.IsOnBreakpoint(h.Number, parent.Time, h.Time))
			require.True(t, conf.OnNewCouncilPeriod(parent.Time, h.Time))
			require.False(t, cfg.IsIstanbulPoSA(parent.Number, parent.Time))
			require.Equal(t, uint64(3_000_000), e.EstimateGasForSystemTxs(chain, h))
			calls := contracts.InitSystemContract(&cfg, h, parent.Time)
			if tc.configured {
				require.Len(t, calls, 4)
			} else {
				require.Empty(t, calls)
			}

			posa := tc.configured && tc.interval == 2
			require.Equal(t, posa, cfg.IsIstanbulPoSA(h.Number, h.Time))
			digest := PrepareCommittedSeal(h, 0)
			var (
				seal []byte
				err  error
			)
			if posa {
				seal = signer.Sign(digest).Marshal()
				extra, err := types.ExtractIstanbulExtra(h)
				require.NoError(t, err)
				if tc.height == 300 {
					// No ValidatorSet code at the parent. Preparation copies the outgoing snapshot.
					require.Equal(t, outgoing, extra.Validators)
					require.Equal(t, []types.BLSPublicKey{{}}, extra.Signers)
					require.NoError(t, e.verifyValidators(chain, h))
				} else {
					require.Empty(t, extra.Validators)
					require.Empty(t, extra.Signers)
				}
			} else {
				seal, err = crypto.Sign(digest, key)
				require.NoError(t, err)
			}
			require.NoError(t, e.CommitHeader(chain, h, []istanbul.SignedSeal{signedSeal{0, seal}}, big.NewInt(0)))
			err = e.VerifyHeader(chain, h, nil, set)
			if posa {
				// The outgoing snapshot has no BLS key to verify this block's reveal.
				require.ErrorIs(t, err, istanbul.ErrInvalidPublicKey)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
