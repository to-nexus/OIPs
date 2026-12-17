// Run in go-cross v1.5.0 with the overlay described in verification.md.
package engine

import (
	"testing"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/stretchr/testify/require"
)

func TestOIP19_OptionalSlash(t *testing.T) {
	e, chain, h := newSlashTestEngine(t, nil)
	build := func(code []byte) types.Transactions {
		block, _, err := e.FinalizeAndAssemble(chain, types.CopyHeader(h), newSlashTestState(t, code), nil, nil, nil)
		require.NoError(t, err)
		return block.Transactions()
	}
	withSlash, withoutSlash := build(slashStoreCode), build(revertCode)
	require.Len(t, withSlash, 2)
	require.Len(t, withoutSlash, 1)
	slash, reward := withSlash[0], withoutSlash[0]
	require.Zero(t, reward.Nonce())
	require.Equal(t, uint64(1), withSlash[1].Nonce())

	// Before Bravo, omission is allowed but a changed slash cannot replace the reward.
	bad := types.NewTransaction(slash.Nonce(), *slash.To(), slash.Value(), slash.Gas(), slash.GasPrice(), nil)
	bad, err := e.signTx(accounts.Account{Address: h.Coinbase}, bad, chain.config.ChainID)
	require.NoError(t, err)
	for _, tc := range []struct {
		name    string
		first   *types.Transaction
		wantErr error
	}{
		{"changed calldata", bad, errSystemTxMismatch},
		{"matched revert", slash, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := newSlashTestState(t, revertCode)
			body := &types.Body{Transactions: types.Transactions{tc.first, reward}}
			pending := []*types.Transaction(body.Transactions)
			var (
				txs      []*types.Transaction
				receipts types.Receipts
				gas      uint64
			)
			err := e.Finalize(chain, h, state, body, &txs, &receipts, &pending, &gas, nil)
			require.ErrorIs(t, err, tc.wantErr)
			if tc.wantErr != nil {
				require.Len(t, pending, 2)
				require.Empty(t, receipts)
				return
			}
			// Finalize consumes both entries. The processor requires one receipt per body entry.
			require.Empty(t, pending)
			require.Len(t, receipts, 1)
			require.Equal(t, reward.Hash(), receipts[0].TxHash)
			require.Equal(t, receipts[0].GasUsed, gas)
			require.Equal(t, uint64(1), state.GetNonce(h.Coinbase))
		})
	}
}
