// Run in go-cross v1.5.0 with the overlay in verification.md.
package backend

import (
	"bytes"
	"crypto/ecdsa"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/txpool"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/eth/gasestimator"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
)

func TestOIP30_Settlement(t *testing.T) {
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	payerKey, err := crypto.GenerateKey()
	require.NoError(t, err)
	validatorKey, err := crypto.GenerateKey()
	require.NoError(t, err)
	validator := crypto.PubkeyToAddress(validatorKey.PublicKey)
	sender := crypto.PubkeyToAddress(key.PublicKey)
	payer := crypto.PubkeyToAddress(payerKey.PublicKey)
	collector := common.HexToAddress("0xfee")
	recipient := common.HexToAddress("0x3000")
	cfg := *params.CrossChainConfig
	fork := uint64(2)
	cfg.CancunTime, cfg.PragueTime, cfg.BreakpointTime = &fork, &fork, &fork
	cfg.Istanbul = &params.IstanbulConfig{
		EpochLength: 30000, BlockPeriodSeconds: 1, Validators: []common.Address{validator}, Beneficiary: &collector,
	}
	extra, err := rlp.EncodeToBytes(&types.IstanbulExtra{
		VanityData: make([]byte, types.IstanbulExtraVanity), Validators: cfg.Istanbul.Validators,
	})
	require.NoError(t, err)
	funds := big.NewInt(1e18)
	genesis := &core.Genesis{
		Config: &cfg, ExtraData: extra, Mixhash: types.IstanbulDigest, Difficulty: big.NewInt(1),
		GasLimit: 10_000_000, BaseFee: big.NewInt(params.InitialBaseFee),
		Alloc: types.GenesisAlloc{sender: {Balance: funds}, payer: {Balance: funds}},
	}
	// Each sponsored call clears a fresh storage slot and earns a 4,800 gas refund.
	contracts := []common.Address{common.HexToAddress("0x3001"), common.HexToAddress("0x3002")}
	for _, addr := range contracts {
		genesis.Alloc[addr] = types.Account{
			Code: common.FromHex("0x5f5f55"), Storage: map[common.Hash]common.Hash{{}: {1}},
		}
	}
	db := rawdb.NewMemoryDatabase()
	defer db.Close()
	ib := New(&cfg, validatorKey, nil, db, nil)
	engine := beacon.New(ib)
	chain, err := core.NewBlockChain(db, genesis, engine, nil)
	require.NoError(t, err)
	defer chain.Stop()

	parent := chain.Genesis()
	for n, contract := range contracts {
		h := makeHeader(parent, ib.config, &cfg)
		require.NoError(t, engine.Prepare(chain, h))
		h.Time, h.Coinbase = parent.Time()+1, validator
		body := new(types.Body)
		prague := h.Time == fork
		if prague {
			h.BlobGasUsed, h.ExcessBlobGas = new(uint64), new(uint64)
			h.RequestsHash, body.Withdrawals = &types.EmptyRequestsHash, types.Withdrawals{}
			checkFloorInputs(t, chain, h, sender, payerKey)
		}
		state, err := chain.State()
		require.NoError(t, err)
		var refund, extraGas, returned uint64
		hooks := &tracing.Hooks{OnGasChange: func(old, next uint64, reason tracing.GasChangeReason) {
			switch reason {
			case tracing.GasChangeTxRefunds:
				refund = next - old
			case tracing.GasChangeTxDataFloor:
				extraGas = old - next
			case tracing.GasChangeTxLeftOverReturned:
				returned = old
			}
		}}
		ctx := core.NewEVMBlockContext(h, chain, &validator)
		evm := vm.NewEVM(ctx, state, &cfg, vm.Config{Tracer: hooks})
		core.PreExecution(t.Context(), h.ParentBeaconRoot, parent.Header(), &cfg, evm, h.Number, h.Time)
		signer := types.MakeSigner(&cfg, h.Number, h.Time)
		gas := core.NewGasPool(h.GasLimit)
		var receipts types.Receipts
		for i, to := range []common.Address{recipient, contract} {
			delegated := i == 1
			sign := func(limit uint64) *types.Transaction {
				t.Helper()
				inner := types.DynamicFeeTx{
					ChainID: cfg.ChainID, Nonce: uint64(2*n + i), Gas: limit, To: &to, Value: big.NewInt(7),
					GasFeeCap: big.NewInt(3 * params.GWei), GasTipCap: big.NewInt(params.GWei), Data: bytes.Repeat([]byte{1}, 100),
				}
				tx, err := types.SignTx(types.NewTx(&inner), signer, key)
				require.NoError(t, err)
				if delegated {
					inner.V, inner.R, inner.S = tx.RawSignatureValues()
					wrapper := types.NewTx(types.NewFeeDelegatedDynamicFeeTx(&payer, inner))
					tx, err = types.SignTx(wrapper, types.NewFeeDelegationSigner(cfg.ChainID), payerKey)
					require.NoError(t, err)
				}
				return tx
			}
			tx := sign(100000)
			pool := &txpool.ValidationOptions{Config: &cfg, Accept: 1 << tx.Type(), MaxSize: 128 * 1024, MinTip: new(big.Int)}
			require.NoError(t, txpool.ValidateTransaction(sign(25000), h, signer, pool))
			low := sign(24999)
			poolErr := txpool.ValidateTransaction(low, h, signer, pool)
			if prague {
				require.ErrorIs(t, poolErr, core.ErrFloorDataGas)
				copyState := state.Copy()
				probe := vm.NewEVM(ctx, copyState, &cfg, vm.Config{})
				_, _, err := core.ApplyTransaction(t.Context(), probe, core.NewGasPool(h.GasLimit), copyState, h, low)
				probe.Release()
				require.ErrorIs(t, err, core.ErrFloorDataGas)
			} else {
				require.NoError(t, poolErr)
			}

			msg, err := core.TransactionToMessage(tx, signer, h.BaseFee)
			require.NoError(t, err)
			require.Equal(t, new(big.Int).Add(h.BaseFee, tx.GasTipCap()), msg.GasPrice.ToBig())
			opts := &gasestimator.Options{Config: &cfg, Chain: chain, Header: h, State: state}
			if prague {
				_, _, err := gasestimator.Estimate(t.Context(), msg, opts, 24999)
				require.ErrorIs(t, err, core.ErrFloorDataGas)
			}
			estimate, _, err := gasestimator.Estimate(t.Context(), msg, opts, 0)
			require.NoError(t, err)
			if prague && delegated {
				t.Run("sender holds only the value", func(t *testing.T) {
					// The estimator limits gas by the sender's balance even with a separate payer.
					limited := state.Copy()
					limited.SetBalance(sender, msg.Value, tracing.BalanceChangeUnspecified)
					opts.State = limited
					_, _, err := gasestimator.Estimate(t.Context(), msg, opts, 0)
					require.ErrorIs(t, err, core.ErrInsufficientFundsForTransfer)
					probe := vm.NewEVM(ctx, limited, &cfg, vm.Config{})
					defer probe.Release()
					receipt, _, err := core.ApplyTransaction(t.Context(), probe, core.NewGasPool(h.GasLimit), limited, h, tx)
					require.NoError(t, err)
					require.Equal(t, types.ReceiptStatusSuccessful, receipt.Status)
					require.Equal(t, uint64(25000), receipt.GasUsed)
				})
			}
			// Two PUSH0s and a cold SSTORE cost 5,004 gas before the refund.
			beforeFloor, wantRefund := uint64(22600), uint64(0)
			if delegated {
				beforeFloor, wantRefund = 27604-4800, 4800
			}
			want := beforeFloor
			if prague {
				want = 25000
			}
			require.Equal(t, max(want, beforeFloor+wantRefund), estimate)
			fromBalance := state.GetBalance(sender).ToBig()
			payerBalance := state.GetBalance(payer).ToBig()
			feeBalance := state.GetBalance(collector).ToBig()
			toBalance := state.GetBalance(to).ToBig()
			refund, extraGas, returned = 0, 0, 0
			state.SetTxContext(tx.Hash(), i, uint32(i+1))
			receipt, _, err := core.ApplyTransaction(t.Context(), evm, gas, state, h, tx)
			require.NoError(t, err)
			require.Equal(t, types.ReceiptStatusSuccessful, receipt.Status)
			require.Equal(t, want, receipt.GasUsed)
			require.Equal(t, wantRefund, refund)
			require.Equal(t, want-beforeFloor, extraGas)
			require.Equal(t, tx.Gas()-want, returned)
			h.GasUsed += want
			require.Equal(t, h.GasUsed, receipt.CumulativeGasUsed)
			require.Equal(t, h.GasLimit-h.GasUsed, gas.Available(false))

			fee := new(big.Int).Mul(new(big.Int).SetUint64(want), msg.GasPrice.ToBig())
			fromBalance.Sub(fromBalance, tx.Value())
			if delegated {
				payerBalance.Sub(payerBalance, fee)
			} else {
				fromBalance.Sub(fromBalance, fee)
			}
			require.Equal(t, fromBalance, state.GetBalance(sender).ToBig())
			require.Equal(t, payerBalance, state.GetBalance(payer).ToBig())
			require.Equal(t, feeBalance.Add(feeBalance, fee), state.GetBalance(collector).ToBig())
			require.Equal(t, toBalance.Add(toBalance, tx.Value()), state.GetBalance(to).ToBig())
			body.Transactions = append(body.Transactions, tx)
			receipts = append(receipts, receipt)
		}
		evm.Release()
		block, _, err := engine.FinalizeAndAssemble(chain, h, state, body, receipts, nil)
		require.NoError(t, err)
		h = block.Header()
		seals := []istanbul.SignedSeal{commitSeal(t, validatorKey, block)}
		require.NoError(t, ib.Engine().CommitHeader(chain, h, seals, new(big.Int)))
		parent = block.WithSeal(h)
		_, err = chain.InsertChain(types.Blocks{parent})
		require.NoError(t, err)
		require.Equal(t, parent.Hash(), chain.CurrentBlock().Hash())
	}
}

func checkFloorInputs(t *testing.T, chain *core.BlockChain, h *types.Header, sender common.Address, authorityKey *ecdsa.PrivateKey) {
	t.Helper()
	to := common.HexToAddress("0x3000")
	auth, err := types.SignSetCode(authorityKey, types.SetCodeAuthorization{Address: to})
	require.NoError(t, err)
	access := types.AccessList{{Address: to, StorageKeys: []common.Hash{{}}}}
	data := bytes.Repeat([]byte{1}, 100)
	rules := chain.Config().Rules(h.Number, false, h.Time)
	for _, tc := range []struct {
		name                     string
		to                       *common.Address
		data                     []byte
		access                   types.AccessList
		auth                     []types.SetCodeAuthorization
		intrinsic, floor, charge uint64
	}{
		{"creation", nil, []byte{0}, nil, nil, 53006, 21010, 53006},
		{"long initcode", nil, append([]byte{0}, bytes.Repeat([]byte{1}, 1400)...), nil, nil, 75492, 77010, 77010},
		{"access list", &to, data, access, nil, 26900, 25000, 26900},
		{"authorization", &to, data, nil, []types.SetCodeAuthorization{auth}, 47600, 25000, 38080},
		{"authorization with floor", &to, bytes.Repeat([]byte{1}, 1000), nil, []types.SetCodeAuthorization{auth}, 62000, 61000, 61000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := new(uint256.Int)
			intrinsic, err := core.IntrinsicGas(tc.data, tc.access, tc.auth, sender, tc.to, value, rules)
			require.NoError(t, err)
			require.Equal(t, tc.intrinsic, intrinsic)
			floor, err := core.FloorDataGas(rules, sender, tc.to, value, tc.data, tc.access)
			require.NoError(t, err)
			require.Equal(t, tc.floor, floor)
			limit := max(intrinsic, floor)
			for _, gas := range []uint64{limit - 1, limit} {
				state, err := chain.State()
				require.NoError(t, err)
				evm := vm.NewEVM(core.NewEVMBlockContext(h, chain, &h.Coinbase), state, chain.Config(), vm.Config{})
				msg := &core.Message{
					From: sender, Nonce: state.GetNonce(sender), To: tc.to, Value: value, GasLimit: gas,
					GasPrice: uint256.MustFromBig(h.BaseFee), GasFeeCap: uint256.MustFromBig(h.BaseFee), GasTipCap: new(uint256.Int),
					Data: tc.data, AccessList: tc.access, SetCodeAuthorizations: tc.auth,
				}
				res, err := core.ApplyMessage(evm, msg, core.NewGasPool(h.GasLimit))
				evm.Release()
				switch {
				case gas < intrinsic:
					require.ErrorIs(t, err, core.ErrIntrinsicGas)
				case gas < floor:
					require.ErrorIs(t, err, core.ErrFloorDataGas)
				default:
					require.NoError(t, err)
					require.NoError(t, res.Err)
					require.Equal(t, tc.charge, res.UsedGas)
					if tc.auth != nil {
						require.Equal(t, types.AddressToDelegation(to), state.GetCode(crypto.PubkeyToAddress(authorityKey.PublicKey)))
					}
				}
			}
		})
	}
}
