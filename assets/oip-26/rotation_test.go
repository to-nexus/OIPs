// Run in go-cross v1.5.0 with the overlay in verification.md.
package engine

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/validator"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto/bls"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/require"
)

type rotatingCouncil struct {
	mockIstanbulEngine
	next []common.Address
}

func (c *rotatingCouncil) ValidatorsAt(_ consensus.ChainHeaderReader, h *types.Header) []common.Address {
	if h.Number.Uint64() >= 300 {
		return c.next
	}
	return c.validators
}

func TestOIP26_RecentSigner(t *testing.T) {
	cfg := *params.CrossChainConfig
	cfg.BreakpointTime, cfg.BreakpointBravoTime = newUint64(0), newUint64(297)
	var addresses []common.Address
	var pubs []types.BLSPublicKey
	var keys []bls.SecretKey
	for i := int64(1); i <= 4; i++ {
		scalar := common.BigToHash(big.NewInt(i))
		k, err := bls.SecretKeyFromBytes(scalar[:])
		require.NoError(t, err)
		keys = append(keys, k)
		pubs = append(pubs, types.BytesToBLSPublicKey(k.PublicKey().Marshal()))
		addresses = append(addresses, common.BigToAddress(big.NewInt(i)))
	}
	council := &rotatingCouncil{mockIstanbulEngine{validators: addresses[:3]}, addresses[1:]}
	e := NewEngine(istanbul.NewConfig(&cfg), common.Address{}, nil, nil, nil, council, nil)

	// Validator 3 missed round zero. Its index changed from 2 to 1 after block 300.
	for _, tc := range []struct {
		name     string
		epochBit int
		want     []common.Address
	}{
		{"old index signed", 2, []common.Address{}},
		{"new index belonged to another validator", 1, []common.Address{addresses[2]}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chain := &mockChainHeaderReader{config: &cfg, headers: make(map[common.Hash]*types.Header)}
			var parent *types.Header
			for n := int64(295); n <= 302; n++ {
				h := &types.Header{Number: big.NewInt(n), Time: uint64(n), Coinbase: addresses[1], MixDigest: types.IstanbulDigest}
				if parent != nil {
					h.ParentHash = parent.Hash()
				}
				require.NoError(t, ApplyHeaderIstanbulExtra(h))
				if n >= 297 {
					h.MixDigest = types.IstanbulDigestV2
					start, bit, round := 0, 1, uint32(0)
					if n == 301 {
						bit = tc.epochBit
					}
					if n == 302 {
						start, bit, round = 1, 2, 1
					}
					set := validator.NewSet(addresses[start:start+3], pubs[start:start+3], e.cfg.ProposerPolicy)
					seal := func(r uint32) *types.Header {
						signed := types.CopyHeader(parent)
						var seals []istanbul.SignedSeal
						for _, i := range []int{0, bit} {
							sig := keys[start+i].Sign(PrepareCommittedSeal(parent, r))
							seals = append(seals, signedSeal{uint(i), sig.Marshal()})
						}
						require.NoError(t, e.CommitHeader(chain, signed, seals, big.NewInt(int64(r))))
						require.Equal(t, parent.Hash(), signed.Hash())
						return signed
					}
					if n == 302 {
						local := seal(0)
						require.NoError(t, e.verifyCommittedSeals(chain, local, nil, set))
						chain.headers[local.Hash()] = local
						parent = local
					}
					cert, err := extractParentCommit(seal(round))
					require.NoError(t, err)
					setParentCommit(t, h, cert)
					require.NoError(t, e.VerifyParentCommit(chain, h, parent, set))
				}
				chain.headers[h.Hash()] = h
				parent = h
			}
			got, err := e.offlineProposers(chain, parent)
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}
