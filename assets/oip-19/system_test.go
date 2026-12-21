// Run in go-cross v1.5.0 with the overlay described in verification.md.
package eth

import (
	"encoding/json"
	"math"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/backend"
	"github.com/ethereum/go-ethereum/consensus/istanbul/engine"
	"github.com/ethereum/go-ethereum/consensus/misc/eip1559"
	"github.com/ethereum/go-ethereum/contracts"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/bls"
	"github.com/ethereum/go-ethereum/eth/ethconfig"
	"github.com/ethereum/go-ethereum/eth/tracers"
	"github.com/ethereum/go-ethereum/eth/tracers/logger"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/stretchr/testify/require"
)

type oip19Seal struct {
	author common.Address
	sig    []byte
}

// Index returns the only validator's position in the signer bitmap.
func (s oip19Seal) Index() uint { return 0 }

// Signer returns the validator's block author address.
func (s oip19Seal) Signer() common.Address { return s.author }

// Signature returns the BLS commit signature.
func (s oip19Seal) Signature() []byte { return s.sig }

func TestOIP19_SystemTransactions(t *testing.T) {
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	author := crypto.PubkeyToAddress(key.PublicKey)
	blsKey, err := bls.RandKey()
	require.NoError(t, err)
	cfg := *params.CrossTestChainConfig
	cfg.Istanbul = &params.IstanbulConfig{
		EpochLength: 30000, BlockPeriodSeconds: 1, Validators: []common.Address{author},
		PoSA: &params.PoSAConfig{
			Admin: author, CouncilPeriod: 86400, ValidatorEpochLength: 100,
			Validators: []params.PoSAValidator{{
				ID: "validator", Operator: common.HexToAddress("0x1111"), Validator: author, Signer: blsKey.PublicKey().Marshal(),
			}},
		},
	}
	extra, err := rlp.EncodeToBytes(&types.IstanbulExtra{
		VanityData: make([]byte, types.IstanbulExtraVanity), Validators: cfg.Istanbul.Validators,
	})
	require.NoError(t, err)
	genesis := &core.Genesis{
		Config: &cfg, ExtraData: extra, Mixhash: types.IstanbulDigest, Difficulty: big.NewInt(1),
		GasLimit: 10_000_000, BaseFee: big.NewInt(params.InitialBaseFee),
		Alloc: types.GenesisAlloc{author: {Balance: big.NewInt(1e18)}},
	}
	require.NoError(t, core.MakeGenesis(genesis, core.GenesisContracts{Breakpoint: true}))
	db := rawdb.NewMemoryDatabase()
	defer db.Close()
	ib := backend.New(&cfg, key, blsKey, db, nil)
	wrapper := beacon.New(ib)
	chain, err := core.NewBlockChain(db, genesis, wrapper, nil)
	require.NoError(t, err)
	defer chain.Stop()
	parent := chain.Genesis()
	h := &types.Header{
		ParentHash: parent.Hash(), Number: big.NewInt(1), GasLimit: parent.GasLimit(),
		BaseFee: eip1559.CalcBaseFee(&cfg, parent.Header()), WithdrawalsHash: &types.EmptyWithdrawalsHash,
		BlobGasUsed: new(uint64), ExcessBlobGas: new(uint64), ParentBeaconRoot: new(common.Hash),
		RequestsHash: &types.EmptyRequestsHash,
	}
	require.NoError(t, wrapper.Prepare(chain, h))
	// Prepare uses wall time. Restore the first PoSA timestamp before signing.
	h.Time, h.Coinbase = 1, author
	require.False(t, cfg.IsIstanbulPoSA(parent.Number(), parent.Time()))
	require.True(t, cfg.IsIstanbulPoSA(h.Number, h.Time))
	require.True(t, cfg.IsOsaka(h.Number, h.Time))
	signer := types.MakeSigner(&cfg, h.Number, h.Time)
	price := new(big.Int).Add(h.BaseFee, big.NewInt(params.GWei))
	transfer := types.NewTransaction(0, common.HexToAddress("0xdead"), big.NewInt(1), params.TxGas, price, nil)
	ordinary, err := types.SignTx(transfer, signer, key)
	require.NoError(t, err)
	state, err := chain.State()
	require.NoError(t, err)
	evm := vm.NewEVM(core.NewEVMBlockContext(h, chain, &author), state, &cfg, vm.Config{})
	defer evm.Release()
	core.PreExecution(t.Context(), h.ParentBeaconRoot, parent.Header(), &cfg, evm, h.Number, h.Time)
	state.SetTxContext(ordinary.Hash(), 0, 1)
	receipt, _, err := core.ApplyTransaction(t.Context(), evm, core.NewGasPool(h.GasLimit), state, h, ordinary)
	require.NoError(t, err)
	h.GasUsed = receipt.GasUsed
	body := &types.Body{Transactions: types.Transactions{ordinary}, Withdrawals: types.Withdrawals{}}
	block, receipts, err := wrapper.FinalizeAndAssemble(chain, h, state, body, []*types.Receipt{receipt}, nil)
	require.NoError(t, err)
	require.Len(t, block.Transactions(), 2)
	require.Len(t, receipts, 2)
	reward := block.Transactions()[1]
	require.Equal(t, uint8(types.LegacyTxType), reward.Type())
	require.Zero(t, reward.GasPrice().Sign())
	require.Equal(t, contracts.RewardHubAddr, *reward.To())
	require.Equal(t, uint64(math.MaxInt64), reward.Gas())
	require.Equal(t, uint64(1), reward.Nonce())
	require.Equal(t, new(big.Int).Mul(price, new(big.Int).SetUint64(params.TxGas)), reward.Value())
	require.Equal(t, common.FromHex("1ec8bb8c"), reward.Data()[:4])
	require.Equal(t, common.LeftPadBytes(author.Bytes(), 32), reward.Data()[4:36])
	require.Equal(t, new(big.Int).SetUint64(params.GWei*params.TxGas), new(big.Int).SetBytes(reward.Data()[36:]))
	require.Equal(t, types.ReceiptStatusSuccessful, receipts[1].Status)
	require.NotEmpty(t, receipts[1].Logs)
	require.Equal(t, receipt.GasUsed+receipts[1].GasUsed, block.GasUsed())
	require.Equal(t, block.GasUsed(), receipts[1].CumulativeGasUsed)

	h = block.Header()
	sig, err := ib.SignBLS(engine.PrepareCommittedSeal(h, 0))
	require.NoError(t, err)
	require.NoError(t, ib.Engine().CommitHeader(chain, h, []istanbul.SignedSeal{oip19Seal{author, sig}}, new(big.Int)))
	block = block.WithSeal(h)
	_, err = chain.InsertChain(types.Blocks{block})
	require.NoError(t, err)
	require.Equal(t, block.Hash(), chain.CurrentBlock().Hash())
	imported := chain.GetReceiptsByHash(block.Hash())
	require.Len(t, imported, 2)
	require.Equal(t, receipts[1].Bloom, imported[1].Bloom)
	require.Equal(t, receipts[1].GasUsed, imported[1].GasUsed)
	require.Equal(t, block.GasUsed(), imported[1].CumulativeGasUsed)

	node := &Ethereum{blockchain: chain, engine: wrapper, istanbul: ib, chainDb: db, config: &ethconfig.Defaults}
	tx, context, replay, release, err := node.stateAtTransaction(t.Context(), block, 1)
	require.NoError(t, err)
	defer release()
	require.Equal(t, reward.Hash(), tx.Hash())
	require.Equal(t, uint64(1), replay.GetNonce(author))
	t.Run("block gas limit", func(t *testing.T) {
		limited := block.Header()
		limited.GasLimit, limited.GasUsed = block.GasUsed()-1, receipt.GasUsed
		prefix := &types.Body{Transactions: types.Transactions{ordinary}, Withdrawals: types.Withdrawals{}}
		_, _, err := wrapper.FinalizeAndAssemble(chain, limited, replay.Copy(), prefix, []*types.Receipt{receipt}, nil)
		require.ErrorContains(t, err, "exceed the gas limit")
	})
	historical := vm.NewEVM(context, replay, &cfg, vm.Config{})
	defer historical.Release()
	require.NoError(t, ib.ApplySystemTransaction(historical, h, tx, 1))
	require.Equal(t, uint64(2), replay.GetNonce(author))
	require.Equal(t, block.Root(), replay.IntermediateRoot(historical.GetRules()))
	traces, err := tracers.NewAPI(&EthAPIBackend{eth: node}).TraceBlockByHash(t.Context(), block.Hash(), nil)
	require.NoError(t, err)
	require.Len(t, traces, len(receipts))
	for i, trace := range traces {
		require.Empty(t, trace.Error)
		require.Equal(t, receipts[i].TxHash, trace.TxHash)
		raw, ok := trace.Result.(json.RawMessage)
		require.True(t, ok)
		var result logger.ExecutionResult
		require.NoError(t, json.Unmarshal(raw, &result))
		require.False(t, result.Failed)
		require.Equal(t, receipts[i].GasUsed, result.Gas)
	}

	// Test execution checks directly so an earlier body-root check cannot mask them.
	other, err := crypto.GenerateKey()
	require.NoError(t, err)
	// Use the other sender's first nonce so the gas cap is the first failing check.
	call := types.NewTransaction(0, *reward.To(), reward.Value(), reward.Gas(), new(big.Int), reward.Data())
	nonAuthor, err := types.SignTx(call, signer, other)
	require.NoError(t, err)
	changed := func(nonce uint64, value *big.Int, data []byte) *types.Transaction {
		tx := types.NewTransaction(nonce, *reward.To(), value, reward.Gas(), new(big.Int), data)
		signed, err := types.SignTx(tx, signer, key)
		require.NoError(t, err)
		return signed
	}
	for _, tc := range []struct {
		name string
		txs  types.Transactions
		want string
	}{
		{"order", types.Transactions{reward, ordinary}, "after systemTx"},
		{"non-author reward", types.Transactions{ordinary, nonAuthor}, core.ErrGasLimitTooHigh.Error()},
		{"missing", types.Transactions{ordinary}, "system tx mismatch"},
		{"nonce", types.Transactions{ordinary, changed(2, reward.Value(), reward.Data())}, "system tx mismatch"},
		{"value", types.Transactions{ordinary, changed(1, new(big.Int), reward.Data())}, "system tx mismatch"},
		{"calldata", types.Transactions{ordinary, changed(1, reward.Value(), nil)}, "system tx mismatch"},
		{"duplicate", types.Transactions{ordinary, reward, reward}, "unexpected remaining system transaction"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, err := chain.StateAt(parent.Root(), parent.Number(), parent.Time())
			require.NoError(t, err)
			bad := block.WithBody(types.Body{Transactions: tc.txs, Withdrawals: types.Withdrawals{}})
			_, err = core.NewStateProcessor(chain).Process(t.Context(), bad, before, nil, nil, vm.Config{}, nil)
			require.ErrorContains(t, err, tc.want)
		})
	}
	t.Run("mandatory revert", func(t *testing.T) {
		before, err := chain.StateAt(parent.Root(), parent.Number(), parent.Time())
		require.NoError(t, err)
		before.SetCode(contracts.RewardHubAddr, common.FromHex("60006000fd"), tracing.CodeChangeUnspecified)
		_, err = core.NewStateProcessor(chain).Process(t.Context(), block, before, nil, nil, vm.Config{}, nil)
		require.ErrorIs(t, err, vm.ErrExecutionReverted)
	})
}
