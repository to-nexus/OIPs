// Run in go-cross v1.5.0 with the overlay in verification.md.
package backend

import (
	"crypto/ecdsa"
	"math"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/txpool"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
)

func TestOIP29_Delegation(t *testing.T) {
	t.Run("mainnet", func(t *testing.T) { runDelegation(t, *params.CrossChainConfig) })
	t.Run("zonezero", func(t *testing.T) { runDelegation(t, *params.ZoneZeroChainConfig) })
}

func runDelegation(t *testing.T, cfg params.ChainConfig) {
	key := func() *ecdsa.PrivateKey {
		k, err := crypto.GenerateKey()
		require.NoError(t, err)
		return k
	}
	validatorKey, senderKey, authKey, codeKey := key(), key(), key(), key()
	validator := crypto.PubkeyToAddress(validatorKey.PublicKey)
	sender := crypto.PubkeyToAddress(senderKey.PublicKey)
	authority := crypto.PubkeyToAddress(authKey.PublicKey)
	writer := crypto.PubkeyToAddress(codeKey.PublicKey)
	reverter, indirect := common.HexToAddress("0x2902"), common.HexToAddress("0x2903")
	require.Equal(t, *cfg.PragueTime, *cfg.BreakpointTime)
	// Prepare uses wall time to select the digest before the test restores the historical timestamp.
	cfg.BreakpointAlphaTime, cfg.BreakpointBravoTime, cfg.OsakaTime = nil, nil, nil
	cfg.Istanbul = &params.IstanbulConfig{EpochLength: 30000, BlockPeriodSeconds: 1, Validators: []common.Address{validator}}
	extra, err := rlp.EncodeToBytes(&types.IstanbulExtra{
		VanityData: make([]byte, types.IstanbulExtraVanity), Validators: cfg.Istanbul.Validators,
	})
	require.NoError(t, err)
	genesis := &core.Genesis{
		Config: &cfg, Timestamp: *cfg.PragueTime - 2, ExtraData: extra, Mixhash: types.IstanbulDigest,
		Difficulty: big.NewInt(1), GasLimit: 10_000_000, BaseFee: big.NewInt(params.InitialBaseFee),
		Alloc: types.GenesisAlloc{
			sender: {Balance: big.NewInt(1e18)}, authority: {Balance: big.NewInt(1)},
			writer:   {Code: common.FromHex("0x602a5f55")},       // Store 42 at slot zero.
			reverter: {Code: common.FromHex("0x602b5f555f5ffd")}, // Store 43, then revert.
			indirect: {Code: types.AddressToDelegation(writer)},
		},
	}
	db := rawdb.NewMemoryDatabase()
	defer db.Close()
	ib := New(&cfg, validatorKey, nil, db, nil)
	engine := beacon.New(ib)
	chain, err := core.NewBlockChain(db, genesis, engine, nil)
	require.NoError(t, err)
	defer chain.Stop()

	id := cfg.ChainID.Uint64()
	auth := func(k *ecdsa.PrivateKey, chainID, nonce uint64, target common.Address) types.SetCodeAuthorization {
		t.Helper()
		a, err := types.SignSetCode(k, types.SetCodeAuthorization{ChainID: *uint256.NewInt(chainID), Nonce: nonce, Address: target})
		require.NoError(t, err)
		return a
	}
	sign := func(nonce uint64, to common.Address, list ...types.SetCodeAuthorization) *types.Transaction {
		t.Helper()
		tx, err := types.SignTx(types.NewTx(&types.SetCodeTx{
			ChainID: uint256.NewInt(id), Nonce: nonce, To: to, Gas: 300000, AuthList: list,
			GasTipCap: uint256.NewInt(params.GWei), GasFeeCap: uint256.NewInt(3 * params.GWei),
		}), types.NewPragueSigner(cfg.ChainID), senderKey)
		require.NoError(t, err)
		return tx
	}
	install := sign(0, authority, auth(authKey, id, 0, writer))
	badSig := auth(authKey, id, 1, writer)
	badParity := badSig
	badParity.V = 27
	badSig.R.Clear()
	// Only the final tuple can apply. Its effect survives the failed storage write.
	revert := sign(1, authority,
		auth(authKey, id+1, 1, writer), auth(authKey, id, math.MaxUint64, writer), badSig, badParity,
		auth(codeKey, id, 0, reverter), auth(authKey, id, 2, writer), auth(authKey, 0, 1, reverter))
	// Following a second indicator would run writer instead of failing on opcode 0xef.
	first := auth(authKey, id, 2, writer)
	redirect := sign(2, authority, first, auth(authKey, id, 3, indirect), first)
	clearCode := sign(3, authority, auth(authKey, id, 4, common.Address{}))
	self := sign(4, sender, auth(senderKey, id, 5, writer))

	parent := chain.Genesis()
	for _, tc := range []struct {
		tx     *types.Transaction
		nonce  uint64
		target common.Address
		status uint64
	}{
		{nil, 0, common.Address{}, 0},
		{install, 1, writer, types.ReceiptStatusSuccessful},
		{revert, 2, reverter, types.ReceiptStatusFailed},
		{redirect, 4, indirect, types.ReceiptStatusFailed},
		{clearCode, 5, common.Address{}, types.ReceiptStatusSuccessful},
		{self, 5, common.Address{}, types.ReceiptStatusSuccessful},
	} {
		h := makeHeader(parent, ib.config, &cfg)
		require.NoError(t, engine.Prepare(chain, h))
		h.Time, h.Coinbase = parent.Time()+1, validator
		signer := types.MakeSigner(&cfg, h.Number, h.Time)
		opts := &txpool.ValidationOptions{Config: &cfg, Accept: 1 << types.SetCodeTxType, MaxSize: 128 * 1024, MinTip: new(big.Int)}
		body := new(types.Body)
		var receipts types.Receipts
		if tc.tx == nil {
			require.ErrorIs(t, txpool.ValidateTransaction(install, h, signer, opts), core.ErrTxTypeNotSupported)
			_, err := core.TransactionToMessage(install, signer, h.BaseFee)
			require.ErrorIs(t, err, types.ErrTxTypeNotSupported)
		} else {
			h.BlobGasUsed, h.ExcessBlobGas = new(uint64), new(uint64)
			h.RequestsHash, body.Withdrawals = &types.EmptyRequestsHash, types.Withdrawals{}
			require.NoError(t, txpool.ValidateTransaction(tc.tx, h, signer, opts))
			if tc.tx == install {
				empty := sign(0, authority)
				require.ErrorContains(t, txpool.ValidateTransaction(empty, h, signer, opts), "at least one authorization")
				checkSetCodeLimits(t, chain, h, install, empty)
			}
		}
		state, err := chain.State()
		require.NoError(t, err)
		evm := vm.NewEVM(core.NewEVMBlockContext(h, chain, &validator), state, &cfg, vm.Config{})
		core.PreExecution(t.Context(), h.ParentBeaconRoot, parent.Header(), &cfg, evm, h.Number, h.Time)
		if tc.tx != nil {
			state.SetTxContext(tc.tx.Hash(), 0, 1)
			receipt, _, err := core.ApplyTransaction(t.Context(), evm, core.NewGasPool(h.GasLimit), state, h, tc.tx)
			require.NoError(t, err)
			require.Equal(t, tc.status, receipt.Status)
			h.GasUsed = receipt.GasUsed
			body.Transactions, receipts = types.Transactions{tc.tx}, types.Receipts{receipt}
		}
		evm.Release()
		block, _, err := engine.FinalizeAndAssemble(chain, h, state, body, receipts, nil)
		require.NoError(t, err)
		h = block.Header()
		seals := []istanbul.SignedSeal{commitSeal(t, validatorKey, block)}
		require.NoError(t, ib.Engine().CommitHeader(chain, h, seals, new(big.Int)))
		raw, err := rlp.EncodeToBytes(block.WithSeal(h))
		require.NoError(t, err)
		parent = new(types.Block)
		require.NoError(t, rlp.DecodeBytes(raw, parent))
		_, err = chain.InsertChain(types.Blocks{parent})
		require.NoError(t, err)
		require.Equal(t, parent.Hash(), chain.CurrentBlock().Hash())
		if tc.tx == nil {
			continue
		}
		stored := chain.GetReceiptsByHash(parent.Hash())
		require.Len(t, stored, 1)
		require.Equal(t, byte(types.SetCodeTxType), stored[0].Type)
		require.Equal(t, tc.status, stored[0].Status)
		state, err = chain.State()
		require.NoError(t, err)
		require.Equal(t, tc.nonce, state.GetNonce(authority))
		if tc.target == (common.Address{}) {
			require.Empty(t, state.GetCode(authority))
		} else {
			require.Equal(t, types.AddressToDelegation(tc.target), state.GetCode(authority))
		}
		require.Equal(t, common.HexToHash("0x2a"), state.GetState(authority, common.Hash{}))
		require.Equal(t, common.Hash{}, state.GetState(writer, common.Hash{}))
		require.Zero(t, state.GetNonce(writer))
		switch tc.tx {
		case install:
			require.Equal(t, uint64(46000+22105-12500), stored[0].GasUsed)
		case revert:
			// Seven tuple charges, one refund and a cold write followed by REVERT.
			require.Equal(t, uint64(21000+7*25000-12500+5009), stored[0].GasUsed)
		case redirect:
			// The exceptional halt consumes all gas, then both valid tuples earn a refund.
			require.Equal(t, tc.tx.Gas()-2*12500, stored[0].GasUsed)
		case self:
			require.Equal(t, uint64(6), state.GetNonce(sender))
			require.Equal(t, types.AddressToDelegation(writer), state.GetCode(sender))
			require.Equal(t, common.HexToHash("0x2a"), state.GetState(sender, common.Hash{}))
		}
	}
}

func checkSetCodeLimits(t *testing.T, chain *core.BlockChain, h *types.Header, tx, empty *types.Transaction) {
	t.Helper()
	reject := func(cfg *params.ChainConfig, msg *core.Message, want error) {
		t.Helper()
		state, err := chain.State()
		require.NoError(t, err)
		evm := vm.NewEVM(core.NewEVMBlockContext(h, chain, &h.Coinbase), state, cfg, vm.Config{})
		_, err = core.ApplyMessage(evm, msg, core.NewGasPool(h.GasLimit))
		evm.Release()
		require.ErrorIs(t, err, want)
	}
	signer := types.MakeSigner(chain.Config(), h.Number, h.Time)
	msg, err := core.TransactionToMessage(empty, signer, h.BaseFee)
	require.NoError(t, err)
	reject(chain.Config(), msg, core.ErrEmptyAuthList)
	msg, err = core.TransactionToMessage(tx, signer, h.BaseFee)
	require.NoError(t, err)
	msg.To = nil
	reject(chain.Config(), msg, core.ErrSetCodeTxCreate)

	// The Breakpoint signer still accepts type 0x04 when Prague is unset.
	cfg := *chain.Config()
	cfg.PragueTime = nil
	signer = types.MakeSigner(&cfg, h.Number, h.Time)
	msg, err = core.TransactionToMessage(tx, signer, h.BaseFee)
	require.NoError(t, err)
	opts := &txpool.ValidationOptions{Config: &cfg, Accept: 1 << types.SetCodeTxType, MaxSize: 128 * 1024}
	require.ErrorIs(t, txpool.ValidateTransaction(tx, h, signer, opts), core.ErrTxTypeNotSupported)
	reject(&cfg, msg, core.ErrTxTypeNotSupported)

	// A type 0x07 wrapper requires a dynamic-fee payload in the first field.
	raw, err := tx.MarshalBinary()
	require.NoError(t, err)
	wrapped, err := rlp.EncodeToBytes([]any{rlp.RawValue(raw[1:]), h.Coinbase, uint(0), uint(0), uint(0)})
	require.NoError(t, err)
	var decoded types.Transaction
	require.Error(t, decoded.UnmarshalBinary(append([]byte{types.FeeDelegatedDynamicFeeTxType}, wrapped...)))
}
