// Run in go-cross v1.5.0 with the overlay described in verification.md.
package engine

import (
	"math/big"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/contracts"
	"github.com/ethereum/go-ethereum/contracts/breakpoint"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
)

func TestOIP25_DistributeRewards(t *testing.T) {
	// Exercise the engine's fee calculation in isolation with one blob receipt.
	chain := &chainMock{config: params.TestChainConfig}
	header := &types.Header{
		Number: big.NewInt(100), Time: 1, Coinbase: addr1,
		BaseFee: big.NewInt(10), GasLimit: 10000000, Difficulty: new(big.Int),
	}
	tx := types.NewTx(&types.BlobTx{
		To: addr2, Gas: 21000, GasFeeCap: uint256.NewInt(20), GasTipCap: uint256.NewInt(2),
		BlobFeeCap: uint256.NewInt(5), BlobHashes: []common.Hash{{1}},
	})
	txs := []*types.Transaction{tx}
	receipts := []*types.Receipt{{GasUsed: 21000, BlobGasUsed: 131072, BlobGasPrice: big.NewInt(3)}}
	fees, tip := big.NewInt(21000*12+131072*3), big.NewInt(21000*2)
	db, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	require.NoError(t, err)
	db.AddBalance(addr1, uint256.MustFromBig(fees), tracing.BalanceChangeUnspecified)
	e := &Engine{
		rewardHub: breakpoint.NewRewardHub(), signer: addr1,
		signTx: func(_ accounts.Account, tx *types.Transaction, _ *big.Int) (*types.Transaction, error) {
			return tx, nil
		},
	}
	require.NoError(t, e.distributeRewards(chain, header, db, chain, &txs, &receipts, nil, new(uint64), nil))
	require.Len(t, txs, 2)
	require.Equal(t, fees, txs[1].Value())
	require.Equal(t, e.rewardHub.PackDistributeReward(addr1, tip), txs[1].Data())
	require.Equal(t, fees, db.GetBalance(contracts.RewardHubAddr).ToBig())
}

func TestOIP25_Archive(t *testing.T) {
	ctx := t.Context()
	client, err := ethclient.DialContext(ctx, os.Getenv("OIP25_RPC"))
	require.NoError(t, err)
	defer client.Close()
	id, err := client.ChainID(ctx)
	require.NoError(t, err)
	cfg := params.CrossChainConfig
	first, activation, start := int64(34808968), int64(34808987), int64(30748187)
	if id.Cmp(params.ZoneZeroChainConfig.ChainID) == 0 {
		cfg = params.ZoneZeroChainConfig
		first, activation, start = 29365582, 29365583, 26182221
	}
	require.Equal(t, cfg.ChainID, id)
	parent, err := client.HeaderByNumber(ctx, big.NewInt(first-1))
	require.NoError(t, err)
	require.False(t, cfg.IsIstanbulPoSA(parent.Number, parent.Time))
	read := func(n int64, to common.Address, method string, args ...common.Hash) *big.Int {
		t.Helper()
		data := crypto.Keccak256([]byte(method))[:4]
		for _, arg := range args {
			data = append(data, arg[:]...)
		}
		out, err := client.CallContract(ctx, ethereum.CallMsg{To: &to, Data: data}, big.NewInt(n))
		require.NoError(t, err)
		require.Len(t, out, 32)
		return new(big.Int).SetBytes(out)
	}
	hub := contracts.RewardHubAddr
	pool := common.BigToAddress(read(first, hub, "delegationPool()"))
	reserve := common.BigToAddress(read(first, pool, "crossReserve()"))
	protocol := common.BigToAddress(read(first, pool, "protocolReserve()"))
	require.Equal(t, big.NewInt(activation), read(first, pool, "posaActivation()"))
	require.Equal(t, big.NewInt(500), read(first, hub, "commissionRate()"))
	reward := new(big.Int).SetUint64(9512937600000000000)
	const period = 31536000
	lookup := func(n int64) *big.Int {
		return read(first, hub, "getRewardInfo(uint256)", common.BigToHash(big.NewInt(n)))
	}
	require.Zero(t, lookup(start-1).Sign())
	for i := range int64(10) {
		height := start + i*period
		for _, n := range []int64{height, height + period - 1} {
			want := new(big.Int).Rsh(reward, uint(i))
			require.Equal(t, want, lookup(n))
		}
	}
	require.Equal(t, new(big.Int).Rsh(reward, 9), lookup(start+10*period))
	// The legacy per-block rate is a separate storage word in the installed pool.
	rate, err := client.StorageAt(ctx, pool, common.HexToHash("0x09"), big.NewInt(first))
	require.NoError(t, err)
	legacy := new(big.Int).SetBytes(rate)
	require.Equal(t, reward, legacy)
	signer := types.LatestSignerForChainID(id)
	heights := []int64{activation - 1, activation, activation + 1}
	if first < activation-1 {
		heights = append([]int64{first}, heights...)
	}
	for _, n := range heights {
		t.Logf("height %d", n)
		block, err := client.BlockByNumber(ctx, big.NewInt(n))
		require.NoError(t, err)
		require.True(t, cfg.IsIstanbulPoSA(block.Number(), block.Time()))
		receipts, err := client.BlockReceipts(ctx, rpc.BlockNumberOrHashWithNumber(rpc.BlockNumber(n)))
		require.NoError(t, err)
		txs := block.Transactions()
		require.NotEmpty(t, txs)
		require.Len(t, receipts, len(txs))
		last := len(txs) - 1
		miner := block.Coinbase()
		delta := func(account common.Address) *big.Int {
			t.Helper()
			prev, err := client.BalanceAt(ctx, account, big.NewInt(n-1))
			require.NoError(t, err)
			now, err := client.BalanceAt(ctx, account, big.NewInt(n))
			require.NoError(t, err)
			return now.Sub(now, prev)
		}
		// These samples have zero-value ordinary calls and a single system transaction.
		fees, tips := new(big.Int), new(big.Int)
		charges := make(map[common.Address]*big.Int)
		for i, tx := range txs {
			require.Equal(t, block.Hash(), receipts[i].BlockHash)
			require.Equal(t, tx.Hash(), receipts[i].TxHash)
			sender, err := types.Sender(signer, tx)
			require.NoError(t, err)
			if i == last {
				require.Equal(t, miner, sender)
				break
			}
			require.Zero(t, tx.Value().Sign())
			require.Zero(t, receipts[i].BlobGasUsed)
			payer := sender
			if tx.FeePayer() != nil {
				payer, err = tx.FeePayerValidated(id)
				require.NoError(t, err)
				require.NotEqual(t, payer, sender)
				require.Zero(t, delta(sender).Sign())
			}
			if charges[payer] == nil {
				charges[payer] = new(big.Int)
			}
			gas := new(big.Int).SetUint64(receipts[i].GasUsed)
			fee := new(big.Int).Mul(gas, receipts[i].EffectiveGasPrice)
			tip, err := tx.EffectiveGasTip(block.BaseFee())
			require.NoError(t, err)
			tips.Add(tips, gas.Mul(gas, tip))
			fees.Add(fees, fee)
			charges[payer].Add(charges[payer], fee)
		}
		for payer, amount := range charges {
			require.Zero(t, amount.Add(amount, delta(payer)).Sign(), payer)
		}
		require.Equal(t, &hub, txs[last].To())
		require.Equal(t, breakpoint.NewRewardHub().PackDistributeReward(miner, tips), txs[last].Data())
		require.Zero(t, fees.Cmp(txs[last].Value()))
		require.Equal(t, types.ReceiptStatusSuccessful, receipts[last].Status)
		require.Zero(t, delta(miner).Sign())
		require.Zero(t, delta(hub).Sign())
		var beneficiary common.Address
		require.NoError(t, client.Client().CallContext(ctx, &beneficiary, "eth_beneficiary", rpc.BlockNumber(n)))
		require.Equal(t, cfg.GetBeneficiaryAddress(block.Number()), &beneficiary)
		require.NotEqual(t, miner, beneficiary)
		require.Zero(t, delta(beneficiary).Sign())
		burn := new(big.Int).Sub(fees, tips)
		require.Zero(t, burn.Cmp(delta(common.HexToAddress("0xdead"))))

		validator := common.BytesToHash(miner[:])
		operator := read(n, contracts.StakeHubAddr, "validatorToActiveOperator(address)", validator)
		require.Positive(t, operator.Sign())
		stake := func(h int64) *big.Int { return read(h, pool, "balanceOf(address)", common.BigToHash(operator)) }
		pooled, commission, paid, unpaid, success := new(big.Int), new(big.Int), new(big.Int), new(big.Int), new(big.Int)
		draw := new(big.Int).Set(reward)
		if n < activation {
			previous := read(n-1, pool, "lastRewardBlock()")
			draw.Mul(legacy, new(big.Int).Sub(big.NewInt(n), previous))
			unpaid.Set(tips)
		} else {
			commission.Div(reward, big.NewInt(20))
			pooled.Sub(reward, commission)
			paid.Set(tips)
			success.SetInt64(1)
		}
		require.Zero(t, success.Cmp(read(n, pool, "posaActive()")))
		require.Zero(t, new(big.Int).Add(commission, paid).Cmp(new(big.Int).Sub(stake(n), stake(n-1))))
		require.Zero(t, new(big.Int).Add(draw, delta(reserve)).Sign())
		require.Zero(t, new(big.Int).Add(draw, paid).Cmp(delta(pool)))
		require.Zero(t, unpaid.Cmp(delta(protocol)))
		logs := receipts[last].Logs
		require.NotEmpty(t, logs)
		event := logs[len(logs)-1]
		require.Equal(t, hub, event.Address)
		sig := crypto.Keccak256Hash([]byte("RewardDistributed(address,address,uint256,uint256,uint256,uint256,uint256,bool)"))
		require.Equal(t, []common.Hash{sig, validator, common.BigToHash(operator)}, event.Topics)
		var data []byte
		for _, field := range []*big.Int{pooled, commission, paid, burn, unpaid, success} {
			data = append(data, common.BigToHash(field).Bytes()...)
		}
		require.Equal(t, data, event.Data)
	}
}
