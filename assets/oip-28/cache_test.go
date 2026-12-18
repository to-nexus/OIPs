// Overlay this file into go-cross v1.5.0's consensus/istanbul/engine package.
package engine

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/stretchr/testify/require"
)

func TestOIP28_MinimumStake(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := new(mockContractBackend)
		e := NewEngine(nil, common.Address{}, nil, nil, nil, nil, calls)
		addr, operator := common.Address{1}, common.Address{2}
		selector := func(data []byte) string { return string(data[:4]) }
		repeat := func(b []byte) [][]byte {
			word := common.LeftPadBytes(b, 32)
			return [][]byte{word, word, word}
		}
		calls.callErrs = map[string]error{selector(e.stakeHubLatest.PackIsEligibleValidator(addr)): vm.ErrExecutionReverted}
		calls.callResponses = map[string][][]byte{
			selector(e.stakeHub.PackValidatorToOperator(addr)):     repeat(operator.Bytes()),
			selector(e.stakeHub.PackGetValidatorAddress(operator)): repeat(addr.Bytes()),
			selector(e.stakeHub.PackIsBlackListed(operator)):       repeat([]byte{0}),
			selector(e.stakeHub.PackGetStakedAmount(operator)):     repeat([]byte{10}),
			selector(e.stakeHub.PackMinValidatorStake()):           {common.LeftPadBytes([]byte{10}, 32), common.LeftPadBytes([]byte{11}, 32)},
		}
		check := func(block uint64, eligible bool, reads int) {
			t.Helper()
			got, err := e.IsEligibleValidator(addr, block)
			require.NoError(t, err)
			require.Equal(t, eligible, got)
			require.Equal(t, reads, calls.callCnt)
		}
		check(1, true, 5)
		time.Sleep(9 * time.Minute)
		check(2, true, 9) // Only the minimum stake is still cached.
		time.Sleep(time.Minute)
		check(3, false, 14)
	})
}
