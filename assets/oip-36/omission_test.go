// Overlay in the go-cross v1.5.0 Istanbul engine package as described in verification.md.
package engine

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/contracts"
	"github.com/ethereum/go-ethereum/contracts/breakpoint"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/trie"
	"github.com/stretchr/testify/require"
)

// Count LOG0 before rollback, including when the outer call later reverts.
type trialState struct {
	vm.StateDB
	emitted int
	created bool
	input   []byte
}

// AddLog observes trial execution while keeping the normal state journal.
func (s *trialState) AddLog(log *types.Log) {
	s.emitted++
	s.created = s.Exist(crypto.CreateAddress(log.Address, 0))
	s.input = log.Data
	s.StateDB.AddLog(log)
}

func omissionEngine(t *testing.T, active bool) (*Engine, *mockChainHeaderReader, *types.Header) {
	t.Helper()
	e, chain, h := newSlashTestEngine(t, newUint64(4))
	h.Difficulty = big.NewInt(1)
	if active {
		h.Time, h.MixDigest = 4, types.IstanbulDigestV2
	} else {
		h.Time, h.MixDigest = 3, types.IstanbulDigest
		setParentCommit(t, h, nil)
	}
	require.Equal(t, active, chain.config.IsBreakpointBravo(h.Number, h.Time))
	return e, chain, h
}

func TestOIP36_Trial(t *testing.T) {
	parsed, err := breakpoint.ValidatorSlashMetaData.ParseABI()
	require.NoError(t, err)
	list, err := parsed.Methods["getSlashedValidators"].Outputs.Pack([]common.Address{addr2})
	require.NoError(t, err)
	for _, tc := range []struct {
		name           string
		active, revert bool
		logs           int
		omitted        bool
	}{
		{"before/success", false, false, 0, false},
		{"before/revert", false, true, 0, false},
		{"at/success", true, false, 1, true},
		{"at/revert", true, true, 1, false},
	} {
		for _, input := range []struct {
			name               string
			mitigate, mismatch bool
		}{
			{"slash/missing", false, false},
			{"slash/calldata", false, true},
			{"mitigate/missing", true, false},
			{"mitigate/calldata", true, true},
		} {
			t.Run(tc.name+"/"+input.name, func(t *testing.T) {
				e, chain, h := omissionEngine(t, tc.active)
				call := e.slashValidators
				expected := e.validatorSlash.PackSlashOffline([]common.Address{addr2})
				if input.mitigate {
					selector := string(e.validatorSlash.PackGetSlashedValidators()[:4])
					e.contractBackend = &mockContractBackend{callResponses: map[string][][]byte{selector: {list}}}
					call = e.mitigateSlashedValidators
					expected = e.validatorSlash.PackMitigate()
				}
				// Write slot zero, create an account, log the entire calldata, then stop or revert.
				code := common.FromHex("6001600055600060006000f050366000600037366000a0")
				if tc.revert {
					code = append(code, revertCode...)
				}
				db := newSlashTestState(t, code)
				observed := &trialState{StateDB: db}
				var (
					pending, txs []*types.Transaction
					receipts     []*types.Receipt
					gas          uint64 = 21000
				)
				if input.mismatch {
					bad := types.NewTransaction(0, contracts.ValidatorSlashAddr, new(big.Int), math.MaxInt64, new(big.Int), []byte{0xff})
					signed, err := e.signTx(accounts.Account{Address: h.Coinbase}, bad, chain.config.ChainID)
					require.NoError(t, err)
					pending = append(pending, signed)
				}
				want := slices.Clone(pending)
				cx := &chainContext{Chain: chain, engine: e.consensus}
				err := call(h, observed, cx, &txs, &receipts, &pending, &gas, nil)
				require.ErrorIs(t, err, errSystemTxMismatch)
				require.Equal(t, tc.omitted, errors.Is(err, errOmittedSystemTx))
				require.Equal(t, tc.logs, observed.emitted)
				require.Equal(t, tc.active, observed.created)
				if tc.active {
					require.Equal(t, expected, observed.input)
				}
				require.Equal(t, want, pending)
				require.Empty(t, txs)
				require.Empty(t, receipts)
				require.Equal(t, uint64(21000), gas)
				require.Zero(t, db.GetState(contracts.ValidatorSlashAddr, common.Hash{}))
				require.Zero(t, db.GetNonce(contracts.ValidatorSlashAddr))
				require.False(t, db.Exist(crypto.CreateAddress(contracts.ValidatorSlashAddr, 0)))
				require.Zero(t, db.GetNonce(h.Coinbase))
				require.Empty(t, db.Logs())
			})
		}
	}
}

func TestOIP36_Filtered(t *testing.T) {
	e, chain, h := omissionEngine(t, true)
	// All three validators signed, including the missed proposer.
	setParentCommit(t, h, &types.ParentCommit{Round: 1, SignersBitset: []uint64{7}})
	db := newSlashTestState(t, common.FromHex("60006000a0"))
	observed := &trialState{StateDB: db}
	var (
		pending, txs []*types.Transaction
		receipts     []*types.Receipt
		gas          uint64
	)
	cx := &chainContext{Chain: chain, engine: e.consensus}
	require.NoError(t, e.slashValidators(h, observed, cx, &txs, &receipts, &pending, &gas, nil))
	require.Zero(t, observed.emitted)
	require.Empty(t, txs)
}

func TestOIP36_Finalization(t *testing.T) {
	for _, tc := range []struct {
		name      string
		code      []byte
		signError bool
		count     int
	}{
		{"success", slashStoreCode, false, 2},
		{"revert", revertCode, false, 1},
		{"signing failure", slashStoreCode, true, 1},
	} {
		for _, active := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/active=%t", tc.name, active), func(t *testing.T) {
				e, chain, h := omissionEngine(t, active)
				// Fail only the slash signature to produce an omission without changing the input state.
				if tc.signError {
					sign := e.signTx
					e.signTx = func(account accounts.Account, tx *types.Transaction, id *big.Int) (*types.Transaction, error) {
						if *tx.To() == contracts.ValidatorSlashAddr {
							return nil, errors.New("synthetic signing failure")
						}
						return sign(account, tx, id)
					}
				}
				block, built, err := e.FinalizeAndAssemble(chain, types.CopyHeader(h), newSlashTestState(t, tc.code), nil, nil, nil)
				require.NoError(t, err)
				require.Len(t, built, tc.count)
				require.Len(t, block.Transactions(), tc.count)
				if tc.count == 2 {
					require.Equal(t, contracts.ValidatorSlashAddr, *block.Transactions()[0].To())
				}
				reward := block.Transactions()[tc.count-1]
				require.Equal(t, contracts.RewardHubAddr, *reward.To())
				require.Equal(t, uint64(tc.count-1), reward.Nonce())

				db := newSlashTestState(t, tc.code)
				pending := slices.Clone([]*types.Transaction(block.Transactions()))
				var (
					txs      []*types.Transaction
					receipts types.Receipts
					gas      uint64
				)
				err = e.Finalize(chain, block.Header(), db, block.Body(), &txs, &receipts, &pending, &gas, nil)
				if active && tc.signError {
					require.ErrorIs(t, err, errOmittedSystemTx)
					require.Len(t, pending, 1)
					require.Empty(t, receipts)
					require.Zero(t, db.GetState(contracts.ValidatorSlashAddr, common.Hash{}))
					return
				}
				require.NoError(t, err)
				require.Empty(t, pending)
				require.Equal(t, block.GasUsed(), gas)
				require.Equal(t, block.ReceiptHash(), types.DeriveSha(receipts, trie.NewStackTrie(nil)))
				require.Equal(t, block.TxHash(), types.DeriveSha(types.Transactions(txs), trie.NewStackTrie(nil)))

				// Replay only the signed transactions present in the accepted body.
				replay := newSlashTestState(t, tc.code)
				cx := &chainContext{Chain: chain, engine: e.consensus}
				evm := vm.NewEVM(core.NewEVMBlockContext(block.Header(), cx, &h.Coinbase), replay, chain.config, vm.Config{})
				defer evm.Release()
				for i, tx := range block.Transactions() {
					system, err := e.IsSystemTransaction(tx, h, types.LatestSignerForChainID(chain.config.ChainID))
					require.NoError(t, err)
					require.True(t, system)
					require.Equal(t, uint64(i), tx.Nonce())
					require.NoError(t, e.ApplySystemTransaction(evm, block.Header(), tx, i))
				}
				require.Equal(t, uint64(tc.count), db.GetNonce(h.Coinbase))
				require.Equal(t, block.Root(), db.IntermediateRoot(evm.GetRules()))
				require.Equal(t, block.Root(), replay.IntermediateRoot(evm.GetRules()))
			})
		}
	}
}
