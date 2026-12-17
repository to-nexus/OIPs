// Run as a go-cross v1.5.0 overlay as described in verification.md.
package backend

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/engine"
	"github.com/ethereum/go-ethereum/consensus/istanbul/validator"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/require"
)

func TestOIP22_Snapshot(t *testing.T) {
	cfg := *params.CrossChainConfig
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	old := crypto.PubkeyToAddress(key.PublicKey)
	first, next := cfg.Istanbul.PoSA.Validators[0], cfg.Istanbul.PoSA.Validators[1]
	ist := *cfg.Istanbul
	ist.PoSA = &params.PoSAConfig{Validators: []params.PoSAValidator{first}}
	cfg.Istanbul = &ist
	chain := beaconTestChainReader{config: &cfg}
	sb := New(&cfg, key, nil, nil, nil)
	at := *cfg.BreakpointTime
	parent := &types.Header{Number: big.NewInt(297), Time: at - 1}
	snap := newSnapshot(sb.config.Epoch, 297, parent.Hash(),
		validator.NewSet([]common.Address{old}, nil, sb.config.ProposerPolicy))
	snap.Votes = []*Vote{{Validator: old, Address: next.Validator, Authorize: true}}
	snap.Tally[next.Validator] = Tally{Authorize: true, Votes: 1}

	apply := func(author common.Address, fields ...engine.ApplyExtra) error {
		h := &types.Header{ParentHash: parent.Hash(), Coinbase: author,
			Number: new(big.Int).Add(parent.Number, common.Big1), Time: parent.Time + 1}
		require.NoError(t, engine.ApplyHeaderIstanbulExtra(h, fields...))
		if err := sb.snapApplyHeader(snap, h, parent, chain); err != nil {
			return err
		}
		parent = h
		return nil
	}
	check := func(want params.PoSAValidator) {
		t.Helper()
		require.Equal(t, 1, snap.ValSet.Size())
		v := snap.ValSet.GetByIndex(0)
		require.Equal(t, want.Validator, v.Address())
		require.Equal(t, types.BytesToBLSPublicKey(want.Signer), v.SignerAddress())
	}

	// The outgoing set authorizes the boundary. Its pending and header votes expire.
	require.NoError(t, apply(old, engine.WriteVote(next.Validator, true)))
	require.Empty(t, snap.Votes)
	require.Empty(t, snap.Tally)
	check(first)
	require.NoError(t, apply(first.Validator))
	check(first)

	// Only the outgoing signer may publish the replacement at epoch 300.
	addrs := engine.WriteValidators([]common.Address{next.Validator})
	keys := engine.WriteSigners([]types.BLSPublicKey{types.BytesToBLSPublicKey(next.Signer)})
	require.ErrorIs(t, apply(next.Validator, addrs, keys), istanbul.ErrUnauthorized)
	require.ErrorIs(t, apply(first.Validator, addrs), istanbul.ErrInvalidSignersLength)
	require.NoError(t, apply(first.Validator, addrs, keys))
	check(next)
	require.ErrorIs(t, apply(first.Validator), istanbul.ErrUnauthorized)
	require.NoError(t, apply(next.Validator))
	check(next)
}
