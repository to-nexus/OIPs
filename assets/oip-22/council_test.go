// Run as a go-cross v1.5.0 overlay as described in verification.md.
package engine

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/validator"
	"github.com/ethereum/go-ethereum/contracts/breakpoint"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/require"
)

func TestOIP22_Council(t *testing.T) {
	cfg := params.CrossTestChainConfig
	backend := &mockContractBackend{callResponses: make(map[string][][]byte)}
	e := NewEngine(istanbul.NewConfig(cfg), common.Address{}, nil, nil, nil, nil, backend)
	abi, err := breakpoint.StakeHubMetaData.ParseABI()
	require.NoError(t, err)
	get := abi.Methods["getValidators"]
	max := string(e.stakeHub.PackMaxCouncil()[:4])
	parent := &types.Header{Number: big.NewInt(299), Time: 86398}
	chain := &mockChainHeaderReader{config: cfg, headers: map[common.Hash]*types.Header{parent.Hash(): parent}}
	require.False(t, e.cfg.OnNewCouncilPeriod(0, 86400))
	require.True(t, e.cfg.OnNewCouncilPeriod(parent.Time, 86400))

	// A is re-keyed, B is jailed, C is newly registered and D ties C for the last seat.
	d := common.HexToAddress("0x4444444444444444444444444444444444444444")
	addrs := []common.Address{d, addr3, addr2, addr1}
	keys := [][]byte{params.CrossChainConfig.Istanbul.PoSA.Validators[0].Signer, signer3, signer2, signer4}
	powers := []*big.Int{big.NewInt(10), big.NewInt(10), big.NewInt(0), big.NewInt(20)}
	times := []*big.Int{big.NewInt(5), big.NewInt(5), big.NewInt(2), big.NewInt(1)}
	data, err := get.Outputs.Pack(addrs, keys, powers, times, big.NewInt(4))
	require.NoError(t, err)
	limit := packMaxCouncilResponse(t, 2)
	backend.callResponses[string(get.ID)] = [][]byte{data, data, data}
	backend.callResponses[max] = [][]byte{limit, limit, limit}
	want := []common.Address{addr1, addr3}
	signers := []types.BLSPublicKey{types.BytesToBLSPublicKey(signer4), types.BytesToBLSPublicKey(signer3)}
	h := createHeaderWithValidatorsAndSigners(t, 300, nil, nil)
	h.ParentHash, h.Time = parent.Hash(), 86400
	fields, err := e.prepareValidators(chain, h, nil)
	require.NoError(t, err)
	require.NoError(t, ApplyHeaderIstanbulExtra(h, fields...))
	extra, err := types.ExtractIstanbulExtra(h)
	require.NoError(t, err)
	require.Equal(t, want, extra.Validators)
	require.Equal(t, signers, extra.Signers)
	require.NoError(t, e.verifyValidators(chain, h))
	old := []types.BLSPublicKey{types.BytesToBLSPublicKey(signer1), signers[1]}
	require.NoError(t, ApplyHeaderIstanbulExtra(h, WriteSigners(old)))
	require.ErrorIs(t, e.verifyValidators(chain, h), errValidatorSignerMismatch)

	t.Run("inconsistent candidate counts", func(t *testing.T) {
		bad, err := get.Outputs.Pack(addrs, keys, powers[:3], times, big.NewInt(4))
		require.NoError(t, err)
		backend.callResponses[string(get.ID)] = [][]byte{bad}
		_, _, err = e.computeNextCouncil(299)
		require.ErrorContains(t, err, "validator length mismatch")
	})
	t.Run("empty active set", func(t *testing.T) {
		h.Time = 86399
		method := string(e.validatorSet.PackGetActiveValidators()[:4])
		backend.callResponses[method] = [][]byte{packActiveValidatorsResponse(t, nil, nil)}
		current := validator.NewSet(want, old, e.cfg.ProposerPolicy)
		fields, err := e.prepareValidators(chain, h, current)
		require.NoError(t, err)
		var got types.IstanbulExtra
		for _, apply := range fields {
			require.NoError(t, apply(&got))
		}
		require.Equal(t, want, got.Validators)
		require.Equal(t, old, got.Signers)
	})
	t.Run("lists outside epoch", func(t *testing.T) {
		bad := createHeaderWithValidatorsAndSigners(t, 301, want, signers)
		bad.Time = 86401
		require.ErrorIs(t, e.verifyCommittedSeals(chain, bad, nil, nil), istanbul.ErrInvalidCommittedSeals)
	})
}
