// Run only with the count substitution described in verification.md.
package core

import (
	"math"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
)

func TestOIP30_Overflow(t *testing.T) {
	const (
		maxTokens  = (math.MaxUint64 - 21000) / 10
		maxNonzero = math.MaxUint64 / 4
	)
	for _, tc := range []struct {
		name    string
		z, nz   uint64
		want    uint64
		wantErr error
	}{
		{"last valid token", maxTokens % 4, maxTokens / 4, math.MaxUint64 - 5, nil},
		{"floor overflow", maxTokens%4 + 1, maxTokens / 4, 0, ErrGasUintOverflow},
		{"token addition overflow", 4, maxNonzero, 0, ErrGasUintOverflow},
		{"token multiplication overflow", 0, maxNonzero + 1, 0, ErrGasUintOverflow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			counts := &uint256.Int{tc.z, tc.nz}
			got, err := FloorDataGas(params.Rules{IsPrague: true}, common.Address{}, nil, counts, nil, nil)
			require.ErrorIs(t, err, tc.wantErr)
			require.Equal(t, tc.want, got)
		})
	}
}
