// Run as a go-cross v1.5.0 overlay as described in verification.md.
package engine

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/validator"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	independent "github.com/protolambda/bls12-381-util"
	"github.com/stretchr/testify/require"
)

type revealVector struct {
	ChainID, Number, Timestamp             uint64
	Proposer                               common.Address
	Signer                                 types.BLSPublicKey
	Payload, Reveal                        hexutil.Bytes
	ParentMixDigest, MixDigest, PrevRandao common.Hash
	Registration                           *struct {
		Operator common.Address
		Proof    hexutil.Bytes
	}
}

func TestOIP24_Reveal(t *testing.T) {
	data, err := os.ReadFile(os.Getenv("OIP24_VECTORS"))
	require.NoError(t, err)
	var vectors []revealVector
	require.NoError(t, json.Unmarshal(data, &vectors))
	require.Len(t, vectors, 11)
	registrations := 0
	for _, v := range vectors {
		if v.Registration != nil {
			registrations++
		}
		t.Run(fmt.Sprintf("%d/%d", v.ChainID, v.Number), func(t *testing.T) {
			cfg := params.CrossChainConfig
			if v.ChainID == params.ZoneZeroChainConfig.ChainID.Uint64() {
				cfg = params.ZoneZeroChainConfig
			}
			require.Equal(t, cfg.ChainID.Uint64(), v.ChainID)
			checkReveal(t, cfg, v)
		})
	}
	require.Equal(t, 2, registrations)
}

func checkReveal(t *testing.T, cfg *params.ChainConfig, v revealVector) {
	parent := &types.Header{Number: new(big.Int).SetUint64(v.Number - 1), MixDigest: v.ParentMixDigest}
	chain := &mockChainHeaderReader{config: cfg, headers: map[common.Hash]*types.Header{parent.Hash(): parent}}
	h := &types.Header{
		Number: new(big.Int).SetUint64(v.Number), Time: v.Timestamp, ParentHash: parent.Hash(),
		Coinbase: v.Proposer, Difficulty: big.NewInt(1), MixDigest: v.MixDigest,
	}
	require.NoError(t, ApplyHeaderIstanbulExtra(h, func(x *types.IstanbulExtra) error {
		x.RandomReveal = v.Reveal
		return nil
	}))
	e := NewEngine(istanbul.NewConfig(cfg), v.Proposer, nil, nil, nil, nil, nil)
	set := func(key types.BLSPublicKey) istanbul.ValidatorSet {
		return validator.NewSet([]common.Address{v.Proposer}, []types.BLSPublicKey{key}, e.cfg.ProposerPolicy)
	}
	validators := set(v.Signer)
	require.Equal(t, []byte(v.Payload), makeRandomRevealData(h.Number, cfg.ChainID))
	require.NoError(t, e.VerifySeal(chain, h, validators))

	// Derive the expected digest separately from the client's mixing and prefix helpers.
	seed := crypto.Keccak256(v.Reveal)[:16]
	posa := cfg.IsIstanbulPoSA(h.Number, h.Time)
	if posa {
		var pk independent.Pubkey
		key := [48]byte(v.Signer)
		require.NoError(t, pk.Deserialize(&key))
		verify := func(message, sig []byte) {
			t.Helper()
			require.Len(t, sig, 96)
			var signature independent.Signature
			require.NoError(t, signature.Deserialize((*[96]byte)(sig)))
			require.True(t, independent.Verify(&pk, message, &signature))
			require.False(t, independent.Verify(&pk, crypto.Keccak256(message), &signature))
		}
		verify(v.Payload, v.Reveal)
		if reg := v.Registration; reg != nil {
			proofHash := crypto.Keccak256(reg.Operator.Bytes(), key[:], cfg.ChainID.FillBytes(make([]byte, 32)))
			verify(proofHash, reg.Proof)
		}
		for i := range seed {
			seed[i] ^= v.ParentMixDigest[16+i]
		}
	} else {
		require.Nil(t, v.Registration)
		require.Len(t, v.Reveal, 65)
		pub, err := crypto.SigToPub(crypto.Keccak256(v.Payload), v.Reveal)
		require.NoError(t, err)
		require.Equal(t, v.Proposer, crypto.PubkeyToAddress(*pub))
	}
	prefix := "Cross Istanbul. "
	if v.Timestamp >= *cfg.BreakpointBravoTime {
		prefix = "Cross Istanbul.2"
	}
	require.Equal(t, v.MixDigest, common.BytesToHash(append([]byte(prefix), seed...)))
	ctx := core.NewEVMBlockContext(h, &chainContext{Chain: chain}, &h.Coinbase)
	require.NotNil(t, ctx.Random)
	require.Equal(t, crypto.Keccak256Hash(v.MixDigest[:]), *ctx.Random)
	// Return the 32-byte PREVRANDAO word using the active instruction table.
	out, _, err := runtime.Execute(common.FromHex("0x445f5260205ff3"), nil, &runtime.Config{
		ChainConfig: cfg, BlockNumber: h.Number, Time: h.Time, Difficulty: h.Difficulty, Random: ctx.Random,
	})
	require.NoError(t, err)
	require.Equal(t, v.PrevRandao.Bytes(), out)

	bad := *h
	bad.Coinbase[19] ^= 1
	require.ErrorIs(t, e.VerifySeal(chain, &bad, validators), istanbul.ErrUnauthorized)
	bad = *h
	bad.MixDigest[15] ^= 0x20 ^ 0x32 // Switch between the two recognized prefixes.
	require.ErrorIs(t, e.VerifySeal(chain, &bad, validators), istanbul.ErrInvalidMixDigest)
	bad = *h
	bad.MixDigest[31] ^= 1
	require.ErrorIs(t, e.VerifySeal(chain, &bad, validators), istanbul.ErrInvalidMixDigest)
	// A new parent changes the tail only under PoSA.
	otherParent := *parent
	otherParent.MixDigest[31] ^= 1
	changed := *h
	changed.ParentHash = otherParent.Hash()
	chain.headers[changed.ParentHash] = &otherParent
	if !posa {
		require.NoError(t, e.VerifySeal(chain, &changed, validators))
		return
	}
	require.ErrorIs(t, e.VerifySeal(chain, &changed, validators), istanbul.ErrInvalidMixDigest)
	require.ErrorIs(t, e.VerifySeal(chain, h, set(types.BLSPublicKey{})), istanbul.ErrInvalidPublicKey)
	other := types.BytesToBLSPublicKey(cfg.Istanbul.PoSA.Validators[0].Signer)
	if other == v.Signer {
		other = types.BytesToBLSPublicKey(cfg.Istanbul.PoSA.Validators[1].Signer)
	}
	require.ErrorIs(t, e.VerifySeal(chain, h, set(other)), istanbul.ErrInvalidSignature)
	otherConfig := *cfg
	otherConfig.ChainID = new(big.Int).Add(cfg.ChainID, common.Big1)
	otherChain := &mockChainHeaderReader{config: &otherConfig, headers: chain.headers}
	require.ErrorIs(t, e.VerifySeal(otherChain, h, validators), istanbul.ErrInvalidSignature)
	bad = *h
	require.NoError(t, ApplyHeaderIstanbulExtra(&bad, func(x *types.IstanbulExtra) error {
		x.RandomReveal = v.Reveal[:95]
		return nil
	}))
	require.Error(t, e.VerifySeal(chain, &bad, validators))
}
