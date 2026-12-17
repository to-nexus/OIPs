// Run in the go-cross revision for each network as described in verification.md.
package engine

import (
	"encoding/json"
	"math/big"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/contracts"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/trie"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
)

func TestOIP21_Breakpoint(t *testing.T) {
	data, err := os.ReadFile(os.Getenv("OIP21_VECTOR"))
	require.NoError(t, err)
	var v struct {
		ChainID      int64
		BlockNumber  int64
		Timestamp    uint64
		PoSA         params.PoSAConfig
		Initializers []struct {
			To           common.Address
			Selector     hexutil.Bytes
			CalldataHash common.Hash
			GasUsed      uint64
		}
		RuntimeHashes       map[common.Address]common.Hash
		PreexistingBalances map[common.Address]*big.Int
	}
	require.NoError(t, json.Unmarshal(data, &v))
	cfg := params.CrossChainConfig
	if v.ChainID == params.ZoneZeroChainConfig.ChainID.Int64() {
		cfg = params.ZoneZeroChainConfig
	}
	require.Equal(t, v.ChainID, cfg.ChainID.Int64())
	require.Equal(t, v.Timestamp, *cfg.BreakpointTime)
	require.Equal(t, v.Timestamp, *cfg.PragueTime)
	require.Equal(t, v.PoSA.Admin, cfg.Istanbul.PoSA.Admin)
	require.Equal(t, v.PoSA.DelegationPool, cfg.Istanbul.PoSA.DelegationPool)
	require.Equal(t, v.PoSA.RewardStartBlock, cfg.Istanbul.PoSA.RewardStartBlock)
	require.Equal(t, v.PoSA.Validators, cfg.Istanbul.PoSA.Validators)

	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	author := crypto.PubkeyToAddress(key.PublicKey)
	signer := types.LatestSignerForChainID(cfg.ChainID)
	e := &Engine{
		signer: author,
		signTx: func(_ accounts.Account, tx *types.Transaction, _ *big.Int) (*types.Transaction, error) {
			return types.SignTx(tx, signer, key)
		},
	}
	parent := &types.Header{Number: big.NewInt(v.BlockNumber - 1), Time: v.Timestamp - 1}
	chain := &mockChainHeaderReader{config: cfg, headers: map[common.Hash]*types.Header{parent.Hash(): parent}}
	h := &types.Header{
		Number: big.NewInt(v.BlockNumber), ParentHash: parent.Hash(), Time: v.Timestamp,
		Coinbase: author, GasLimit: 30_000_000, BaseFee: big.NewInt(params.InitialBaseFee),
		Difficulty: big.NewInt(1),
	}
	require.False(t, cfg.IsIstanbulPoSA(h.Number, h.Time))
	pre, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	require.NoError(t, err)
	pre.CreateAccount(contracts.CrossExAddr)
	for addr, balance := range v.PreexistingBalances {
		pre.AddBalance(addr, uint256.MustFromBig(balance), tracing.BalanceChangeUnspecified)
	}
	built := pre.Copy()
	block, receipts, err := e.FinalizeAndAssemble(chain, types.CopyHeader(h), built, nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, v.Initializers, 4)
	require.Len(t, block.Transactions(), 4)
	require.Len(t, receipts, 4)
	for i, want := range v.Initializers {
		tx := block.Transactions()[i]
		from, err := types.Sender(signer, tx)
		require.NoError(t, err)
		require.Equal(t, author, from)
		require.Equal(t, uint64(i), tx.Nonce())
		require.Equal(t, &want.To, tx.To())
		require.Equal(t, want.CalldataHash, crypto.Keccak256Hash(tx.Data()))
		require.Equal(t, []byte(want.Selector), tx.Data()[:4])
		require.Equal(t, types.ReceiptStatusSuccessful, receipts[i].Status)
		require.Equal(t, want.GasUsed, receipts[i].GasUsed)
	}

	// Replay the same signed suffix through the import path from a fresh copy.
	replay := pre.Copy()
	var (
		txs      []*types.Transaction
		imported types.Receipts
		gas      uint64
	)
	pending := []*types.Transaction(block.Transactions())
	require.NoError(t, e.Finalize(chain, block.Header(), replay, block.Body(), &txs, &imported, &pending, &gas, nil))
	require.Empty(t, pending)
	require.Equal(t, block.GasUsed(), gas)
	require.Equal(t, block.ReceiptHash(), types.DeriveSha(imported, trie.NewStackTrie(nil)))
	for addr, hash := range v.RuntimeHashes {
		require.Equal(t, hash, replay.GetCodeHash(addr), addr.Hex())
	}
	implSlot := common.HexToHash("0x360894a13ba1a3210667c828492db98dca3e2076cc3735a920a3ca505d382bbc")
	initSlot := common.HexToHash("0xf0c57e16840df040f15088dc2f81fe391c3923bec73e23a9662efc9c229c6a00")
	for i, call := range v.Initializers {
		impl := common.BigToAddress(big.NewInt(0xa001 + int64(i)))
		if _, proxy := v.RuntimeHashes[impl]; proxy {
			require.Equal(t, common.BytesToHash(impl.Bytes()), replay.GetState(call.To, implSlot))
			require.Equal(t, common.HexToHash("0xffffffffffffffff"), replay.GetState(impl, initSlot))
		} else {
			require.Empty(t, replay.GetCode(impl))
			require.Zero(t, replay.GetState(call.To, implSlot))
		}
	}
	require.Zero(t, replay.GetNonce(contracts.CrossExAddr))
	for addr, balance := range v.PreexistingBalances {
		require.Equal(t, balance, replay.GetBalance(addr).ToBig())
		// The ZoneZero client used code presence. The mainnet client used account existence.
		nonce := uint64(0)
		if cfg.ChainID.Cmp(params.ZoneZeroChainConfig.ChainID) == 0 {
			nonce = 1
		}
		require.Equal(t, nonce, replay.GetNonce(addr))
	}
	// StateDB changed its root API between the two historical clients.
	switch db := any(replay).(type) {
	case interface{ IntermediateRoot(bool) common.Hash }:
		require.Equal(t, block.Root(), db.IntermediateRoot(cfg.IsEIP158(h.Number)))
	case interface {
		IntermediateRoot(params.Rules) common.Hash
	}:
		require.Equal(t, block.Root(), db.IntermediateRoot(cfg.Rules(h.Number, false, h.Time)))
	default:
		t.Fatal("unsupported StateDB root API")
	}

	t.Run("missing or reordered calls", func(t *testing.T) {
		calls := block.Transactions()
		for want, seq := range map[string]types.Transactions{
			"systemTxs is not enough": calls[:3],
			"expected tx hash":        {calls[1], calls[0], calls[2], calls[3]},
		} {
			pending := []*types.Transaction(seq)
			err := e.Finalize(chain, h, pre.Copy(), &types.Body{Transactions: seq}, &[]*types.Transaction{}, &types.Receipts{}, &pending, new(uint64), nil)
			require.ErrorContains(t, err, want)
		}
	})
	t.Run("already initialized StakeHub", func(t *testing.T) {
		db := pre.Copy()
		db.SetState(contracts.StakeHubAddr, initSlot, common.BigToHash(common.Big1))
		_, _, err := e.FinalizeAndAssemble(chain, types.CopyHeader(h), db, nil, nil, nil)
		require.ErrorContains(t, err, "execution reverted")
	})
}
