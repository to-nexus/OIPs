// Run in go-cross v1.5.0 with the overlay in verification.md.
package backend

import (
	"bytes"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/engine"
	"github.com/ethereum/go-ethereum/consensus/istanbul/validator"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/rlp"
	independent "github.com/protolambda/bls12-381-util"
	"github.com/stretchr/testify/require"
)

func TestOIP23_WordBoundary(t *testing.T) {
	var addrs []common.Address
	var keys []types.BLSPublicKey
	for i := byte(1); i <= 65; i++ {
		addrs = append(addrs, common.Address{i})
		keys = append(keys, types.BLSPublicKey{i})
	}
	set := validator.NewSet(addrs, keys, istanbul.NewRoundRobinProposerPolicy())
	raw, err := rlp.EncodeToBytes(&types.IstanbulExtra{SignersBitset: []uint64{1 << 63, 1}})
	require.NoError(t, err)
	got, pubs, err := (engine.Engine{}).BLSSigners(&types.Header{Extra: raw}, set)
	require.NoError(t, err)
	require.Equal(t, addrs[63:], got)
	require.Equal(t, keys[63:], pubs)
}

// Construct the filtered RLP without using the client's Istanbul filter.
func filteredHash(t *testing.T, h *types.Header, round uint32) common.Hash {
	t.Helper()
	x, err := types.ExtractIstanbulExtra(h)
	require.NoError(t, err)
	fields := []any{x.VanityData, x.Validators, x.Vote, round, [][]byte{}, x.RandomReveal}
	if bytes.Equal(h.MixDigest[:16], types.IstanbulDigestV2[:16]) && (len(x.Signers) > 0 || x.ParentCommit != nil) {
		fields = append(fields, []uint64{}, x.Signers)
	}
	if x.ParentCommit != nil {
		fields = append(fields, x.ParentCommit)
	}
	copy := *h
	copy.Extra, err = rlp.EncodeToBytes(fields)
	require.NoError(t, err)
	raw, err := rlp.EncodeToBytes(&copy)
	require.NoError(t, err)
	return crypto.Keccak256Hash(raw)
}

func checkAggregate(t *testing.T, h *types.Header, set istanbul.ValidatorSet) {
	t.Helper()
	require.True(t, validAggregate(t, h, set))
	x, err := types.ExtractIstanbulExtra(h)
	require.NoError(t, err)
	require.Equal(t, filteredHash(t, h, 0), h.Hash())
	hash := filteredHash(t, h, x.Round)
	require.Equal(t, hash, h.IstanbulHashWithRoundNumber(x.Round))
	t.Logf("height %d council %d round %d bits %x hash %s sealHash %s", h.Number, set.Size(), x.Round, x.SignersBitset, h.Hash(), hash)
}

// These fixtures have one bitset word and at most 21 validators.
func validAggregate(t *testing.T, h *types.Header, set istanbul.ValidatorSet) bool {
	t.Helper()
	x, err := types.ExtractIstanbulExtra(h)
	require.NoError(t, err)
	require.Len(t, x.SignersBitset, 1)
	require.Len(t, x.CommittedSeal, 1)
	require.Len(t, x.CommittedSeal[0], 96)
	vals := slices.Clone(set.List())
	slices.SortFunc(vals, func(a, b istanbul.Validator) int { return bytes.Compare(a.Address().Bytes(), b.Address().Bytes()) })
	word := x.SignersBitset[0]
	var pubs []*independent.Pubkey
	for i, v := range vals {
		if word&(1<<i) == 0 {
			continue
		}
		key := [48]byte(v.SignerAddress())
		pk := new(independent.Pubkey)
		require.NoError(t, pk.Deserialize(&key))
		pubs = append(pubs, pk)
	}
	if word>>len(vals) != 0 || 3*len(pubs) < 2*len(vals) {
		return false
	}
	var sig independent.Signature
	require.NoError(t, sig.Deserialize((*[96]byte)(x.CommittedSeal[0])))
	return independent.FastAggregateVerify(pubs, filteredHash(t, h, x.Round).Bytes(), &sig)
}
