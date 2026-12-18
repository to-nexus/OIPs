// Overlay in go-cross v1.5.0 alongside the OIP-23 archive and seal tests.
package backend

import (
	"fmt"
	"math/big"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/engine"
	"github.com/ethereum/go-ethereum/consensus/istanbul/validator"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/stretchr/testify/require"
)

func TestOIP35_Archive(t *testing.T) {
	ctx := t.Context()
	client, err := ethclient.DialContext(ctx, os.Getenv("OIP35_RPC"))
	require.NoError(t, err)
	defer client.Close()
	id, err := client.ChainID(ctx)
	require.NoError(t, err)
	cfg, heights := params.CrossChainConfig, []int64{52108200}
	if id.Cmp(params.ZoneZeroChainConfig.ChainID) == 0 {
		cfg, heights = params.ZoneZeroChainConfig, []int64{44834400, 44834405, 44834406, 44834407, 44834700}
	}
	require.Equal(t, cfg.ChainID, id)
	conf := istanbul.NewConfig(cfg)
	e := engine.NewEngine(conf, common.Address{}, nil, nil, nil, nil, nil)
	for _, n := range heights {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			chain := headerChain{beaconTestChainReader{config: cfg}, make(map[common.Hash]*types.Header)}
			get := func(height int64) *types.Header {
				t.Helper()
				h, err := client.HeaderByNumber(ctx, big.NewInt(height))
				require.NoError(t, err)
				require.Equal(t, height, h.Number.Int64())
				chain.headers[h.Hash()] = h
				return h
			}
			// Neither the parent nor the grandparent is an epoch in these samples.
			keys, err := types.ExtractIstanbulExtra(get((n - 2) / 300 * 300))
			require.NoError(t, err)
			set := validator.NewSet(keys.Validators, keys.Signers, conf.ProposerPolicy)
			grand, parent, h, child := get(n-2), get(n-1), get(n), get(n+1)
			require.Equal(t, grand.Hash(), parent.ParentHash)
			require.Equal(t, parent.Hash(), h.ParentHash)
			require.Equal(t, h.Hash(), child.ParentHash)
			require.NoError(t, e.VerifyHeader(chain, parent, nil, set))
			require.NoError(t, e.VerifyHeader(chain, h, nil, set))
			require.NoError(t, e.VerifyParentCommit(chain, h, parent, set))
			checkAggregate(t, h, set)

			const addr = "0x0000000000000000000000000000000000024024"
			override := map[string]any{addr: map[string]string{"code": "0x445f5260205ff3"}}
			var word common.Hash
			require.NoError(t, client.Client().CallContext(ctx, &word, "eth_call", map[string]string{"to": addr}, hexutil.EncodeBig(h.Number), override))
			require.Equal(t, crypto.Keccak256Hash(h.MixDigest[:]), word)
			t.Logf("time %d digest %s PREVRANDAO %s", h.Time, h.MixDigest, word)

			v2 := cfg == params.ZoneZeroChainConfig && n >= 44834406
			require.Equal(t, v2, cfg.IsBreakpointBravo(h.Number, h.Time))
			if n == 44834406 {
				require.Equal(t, *cfg.BreakpointBravoTime, h.Time)
				require.Equal(t, h.Time-1, parent.Time)
			}
			if v2 {
				checkDigestFilter(t, h, 9)
				// Exercise both shorter encodings in isolation. These parents require a certificate on chain.
				noCert := *h
				require.NoError(t, engine.ApplyHeaderIstanbulExtra(&noCert, func(x *types.IstanbulExtra) error {
					x.ParentCommit = nil
					return nil
				}))
				require.ErrorIs(t, e.VerifyParentCommit(chain, &noCert, parent, set), istanbul.ErrInvalidParentCommit)
				if n%300 == 0 {
					checkDigestFilter(t, &noCert, 8)
				} else {
					checkDigestFilter(t, &noCert, 6)
				}
			} else {
				checkDigestFilter(t, h, 6)
			}
			if n%300 != 0 {
				return
			}
			x, err := types.ExtractIstanbulExtra(h)
			require.NoError(t, err)
			require.GreaterOrEqual(t, len(x.Signers), 2)
			changed := *h
			x.Signers[0], x.Signers[1] = x.Signers[1], x.Signers[0]
			changed.Extra, err = rlp.EncodeToBytes(x)
			require.NoError(t, err)
			require.Equal(t, v2, h.Hash() != changed.Hash())
			require.Equal(t, v2, h.IstanbulHashWithRoundNumber(2) != changed.IstanbulHashWithRoundNumber(2))
			if v2 {
				require.ErrorIs(t, e.VerifyHeader(chain, &changed, nil, set), istanbul.ErrInvalidCommittedSeals)
			}
		})
	}
}

func checkDigestFilter(t *testing.T, h *types.Header, count int) {
	t.Helper()
	filtered := types.IstanbulFilteredHeader(h)
	require.NotNil(t, filtered)
	var fields []rlp.RawValue
	require.NoError(t, rlp.DecodeBytes(filtered.Extra, &fields))
	require.Len(t, fields, count)
	require.Equal(t, filteredHash(t, h, 0), h.Hash())
	require.Equal(t, filteredHash(t, h, 2), h.IstanbulHashWithRoundNumber(2))
	t.Logf("%d fields, block hash %s, round-2 hash %s", count, h.Hash(), h.IstanbulHashWithRoundNumber(2))
}
