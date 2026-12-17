// Run in go-cross v1.5.0 with the overlay described in verification.md.
package backend

import (
	"encoding/json"
	"math/big"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/txpool"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/stretchr/testify/require"
)

func TestOIP17_Activation(t *testing.T) {
	cfg := *params.TestChainConfig
	zero, later := uint64(0), uint64(1)
	cfg.ShanghaiTime, cfg.AdventureTime = &zero, nil
	require.False(t, cfg.IsAdventure(common.Big0, 0))
	cfg.AdventureTime = &zero
	require.NoError(t, cfg.CheckConfigForkOrder())
	require.True(t, cfg.IsAdventure(common.Big0, 0))
	cfg.ShanghaiTime = nil
	require.ErrorContains(t, cfg.CheckConfigForkOrder(), "shanghaiTime not enabled")
	cfg.ShanghaiTime = &later
	require.ErrorContains(t, cfg.CheckConfigForkOrder(), "shanghaiTime enabled")
	cfg.ShanghaiTime = &zero
	cfg.LondonBlock = common.Big1
	require.False(t, cfg.IsAdventure(common.Big0, 1))
}

func TestOIP17_Adventure(t *testing.T) {
	data, err := os.ReadFile(os.Getenv("OIP2_VECTOR"))
	require.NoError(t, err)
	var (
		v struct {
			Sender    common.Address
			Payer     common.Address `json:"fee_payer"`
			Ordinary  hexutil.Bytes  `json:"sender_raw_transaction"`
			Delegated hexutil.Bytes  `json:"raw_transaction"`
		}
		ordinary, delegated types.Transaction
	)
	require.NoError(t, json.Unmarshal(data, &v))
	require.NoError(t, ordinary.UnmarshalBinary(v.Ordinary))
	require.NoError(t, delegated.UnmarshalBinary(v.Delegated))

	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	validator := crypto.PubkeyToAddress(key.PublicKey)
	collector := common.HexToAddress("0xfee")
	shanghai, adventure := uint64(0), uint64(2)
	cfg := *params.TestChainConfig
	cfg.ChainID, cfg.Ethash = ordinary.ChainId(), nil
	cfg.Istanbul = &params.IstanbulConfig{
		EpochLength: 30000, BlockPeriodSeconds: 1, Validators: []common.Address{validator}, Beneficiary: &collector,
	}
	cfg.ShanghaiTime, cfg.AdventureTime = &shanghai, &adventure
	extra, err := rlp.EncodeToBytes(&types.IstanbulExtra{
		VanityData: make([]byte, types.IstanbulExtraVanity), Validators: cfg.Istanbul.Validators,
	})
	require.NoError(t, err)
	initial := big.NewInt(1e18)
	genesis := &core.Genesis{
		Config: &cfg, ExtraData: extra, Mixhash: types.IstanbulDigest, Difficulty: big.NewInt(1),
		GasLimit: 10_000_000, BaseFee: big.NewInt(params.InitialBaseFee),
		Alloc: types.GenesisAlloc{v.Sender: {Balance: initial}, v.Payer: {Balance: initial}},
	}
	for _, tc := range []struct {
		name  string
		time  uint64
		tx    *types.Transaction
		payer common.Address
	}{
		{"before", 1, &ordinary, v.Sender},
		{"at/sender", 2, &ordinary, v.Sender},
		{"at/payer", 2, &delegated, v.Payer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Both signed transactions use nonce zero. Start each case at the same genesis.
			db := rawdb.NewMemoryDatabase()
			defer db.Close()
			backend := New(&cfg, key, nil, db, nil)
			engine := beacon.New(backend)
			chain, err := core.NewBlockChain(db, genesis, engine, nil)
			require.NoError(t, err)
			defer chain.Stop()
			h := makeHeader(chain.Genesis(), backend.config, &cfg)
			h.Time = tc.time
			require.NoError(t, engine.Prepare(chain, h))
			// Prepare advances the timestamp to wall time.
			h.Time, h.Coinbase = tc.time, validator
			rules := cfg.Rules(h.Number, false, tc.time)
			require.True(t, rules.IsShanghai && !rules.IsCancun)
			require.Equal(t, tc.time >= adventure, rules.IsAdventure)
			signer := types.MakeSigner(&cfg, h.Number, h.Time)
			poolErr := txpool.ValidateTransaction(&delegated, h, signer, &txpool.ValidationOptions{
				Config: &cfg, Accept: 1 << types.FeeDelegatedDynamicFeeTxType, MaxSize: 128 * 1024, MinTip: new(big.Int),
			})
			env := &runtime.Config{ChainConfig: &cfg, BlockNumber: h.Number, Time: h.Time, Difficulty: h.Difficulty}
			if !rules.IsAdventure {
				require.ErrorIs(t, poolErr, core.ErrTxTypeNotSupported)
				_, err := core.TransactionToMessage(&delegated, signer, h.BaseFee)
				require.ErrorIs(t, err, types.ErrTxTypeNotSupported)
				for _, op := range []vm.OpCode{vm.TSTORE, vm.TLOAD, vm.MCOPY} {
					_, _, err := runtime.Execute([]byte{byte(op)}, nil, env)
					require.ErrorAs(t, err, new(*vm.ErrInvalidOpCode))
				}
			} else {
				require.NoError(t, poolErr)
				out, _, err := runtime.Execute(common.FromHex("0x602a5f5d5f5c5f5260205f60205e60206020f3"), nil, env)
				require.NoError(t, err)
				require.Equal(t, common.LeftPadBytes([]byte{42}, 32), out)
			}

			state, err := chain.State()
			require.NoError(t, err)
			state.SetTxContext(tc.tx.Hash(), 0, 0)
			evm := vm.NewEVM(core.NewEVMBlockContext(h, chain, &validator), state, &cfg, vm.Config{})
			gas := core.NewGasPool(h.GasLimit)
			receipt, _, err := core.ApplyTransaction(t.Context(), evm, gas, state, h, tc.tx)
			require.NoError(t, err)
			require.Equal(t, types.ReceiptStatusSuccessful, receipt.Status)
			require.Equal(t, params.TxGas, receipt.GasUsed)
			price := new(big.Int).Add(h.BaseFee, tc.tx.GasTipCap())
			require.LessOrEqual(t, price.Cmp(tc.tx.GasFeeCap()), 0)
			if rules.IsAdventure {
				require.Len(t, receipt.Logs, 1)
				log := receipt.Logs[0]
				require.Equal(t, common.HexToAddress("0xfeed00000000000000000000000000000000C0DE"), log.Address)
				require.Equal(t, []common.Hash{
					crypto.Keccak256Hash([]byte("CrossTransfer(address,address,uint256,uint256,uint256)")),
					common.BytesToHash(v.Sender.Bytes()), common.BytesToHash(tc.tx.To().Bytes()),
				}, log.Topics)
				// The transfer precedes the unused gas refund. Only the gas buyer prepaid.
				snapshot := new(big.Int).Sub(initial, tc.tx.Value())
				if tc.payer == v.Sender {
					snapshot.Sub(snapshot, new(big.Int).Mul(price, new(big.Int).SetUint64(tc.tx.Gas())))
				}
				want := make([]byte, 96)
				tc.tx.Value().FillBytes(want[:32])
				snapshot.FillBytes(want[32:64])
				tc.tx.Value().FillBytes(want[64:])
				require.Equal(t, want, log.Data)
			} else {
				require.Empty(t, receipt.Logs)
			}
			h.GasUsed = gas.Used()
			body := &types.Body{Transactions: types.Transactions{tc.tx}}
			block, _, err := engine.FinalizeAndAssemble(chain, h, state, body, []*types.Receipt{receipt}, nil)
			require.NoError(t, err)
			h = block.Header()
			seals := []istanbul.SignedSeal{commitSeal(t, key, block)}
			require.NoError(t, backend.Engine().CommitHeader(chain, h, seals, new(big.Int)))
			block = block.WithSeal(h)
			_, err = chain.InsertChain(types.Blocks{block})
			require.NoError(t, err)
			require.Equal(t, block.Hash(), chain.CurrentBlock().Hash())
			require.Nil(t, h.WithdrawalsHash)
			require.Nil(t, block.Withdrawals())

			state, err = chain.State()
			require.NoError(t, err)
			fee := new(big.Int).Mul(price, new(big.Int).SetUint64(receipt.GasUsed))
			balances := map[common.Address]*big.Int{
				v.Sender:    new(big.Int).Sub(initial, tc.tx.Value()),
				v.Payer:     new(big.Int).Set(initial),
				*tc.tx.To(): tc.tx.Value(),
				collector:   fee,
			}
			balances[tc.payer].Sub(balances[tc.payer], fee)
			for addr, want := range balances {
				require.Equal(t, want, state.GetBalance(addr).ToBig(), addr.Hex())
			}
		})
	}
}
