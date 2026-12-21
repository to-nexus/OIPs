// Overlay in go-cross v1.5.0 miner.
package miner

import (
	"crypto/ecdsa"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/istanbul/backend"
	"github.com/ethereum/go-ethereum/consensus/istanbul/engine"
	"github.com/ethereum/go-ethereum/consensus/misc/eip1559"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/txpool"
	"github.com/ethereum/go-ethereum/core/txpool/legacypool"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/kzg4844"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
)

func TestOIP38_GasLimit(t *testing.T) {
	require.Equal(t, uint64(1<<24), params.MaxTxGas)
	// Stay inside the blob availability window. Both candidates share a pre-Osaka parent.
	at := uint64(time.Now().Unix()) - 60
	start := at - 2
	authorKey, err := crypto.GenerateKey()
	require.NoError(t, err)
	author := crypto.PubkeyToAddress(authorKey.PublicKey)
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	sender := crypto.PubkeyToAddress(key.PublicKey)
	payerKey, err := crypto.GenerateKey()
	require.NoError(t, err)
	payer := crypto.PubkeyToAddress(payerKey.PublicKey)
	cfg := *params.ZoneZeroChainConfig
	cfg.CancunTime, cfg.PragueTime, cfg.BreakpointTime = &start, &start, &start
	cfg.BreakpointAlphaTime, cfg.BreakpointBravoTime, cfg.OsakaTime = nil, nil, &at
	cfg.Istanbul = &params.IstanbulConfig{EpochLength: 30000, BlockPeriodSeconds: 1, Validators: []common.Address{author}}
	extra, err := rlp.EncodeToBytes(&types.IstanbulExtra{VanityData: make([]byte, 32), Validators: cfg.Istanbul.Validators})
	require.NoError(t, err)
	genesis := &core.Genesis{
		Config: &cfg, Timestamp: start, GasLimit: 40_000_000, BaseFee: big.NewInt(params.InitialBaseFee),
		ExtraData: extra, Mixhash: types.IstanbulDigest, Difficulty: big.NewInt(1),
		Alloc: types.GenesisAlloc{sender: {Balance: big.NewInt(1e18)}, payer: {Balance: big.NewInt(1e18)}},
	}
	to := common.HexToAddress("0x3825")
	auth, err := types.SignSetCode(authorKey, types.SetCodeAuthorization{Address: to})
	require.NoError(t, err)
	blob := kzg4844.Blob{31: 1}
	commitment, err := kzg4844.BlobToCommitment(&blob)
	require.NoError(t, err)
	proof, err := kzg4844.ComputeBlobProof(&blob, commitment)
	require.NoError(t, err)
	sc := types.NewBlobTxSidecar(0, []kzg4844.Blob{blob}, []kzg4844.Commitment{commitment}, []kzg4844.Proof{proof})
	signer := types.MakeSigner(&cfg, common.Big1, at)
	fee, tip := big.NewInt(3*params.GWei), big.NewInt(params.GWei)
	id := uint256.MustFromBig(cfg.ChainID)
	for _, gas := range []uint64{params.MaxTxGas - 1, params.MaxTxGas, params.MaxTxGas + 1} {
		inner := types.DynamicFeeTx{ChainID: cfg.ChainID, Gas: gas, To: &to, GasFeeCap: fee, GasTipCap: tip}
		sign := func(data types.TxData) *types.Transaction {
			t.Helper()
			tx, err := types.SignNewTx(key, signer, data)
			require.NoError(t, err)
			return tx
		}
		dynamic := sign(&inner)
		inner.V, inner.R, inner.S = dynamic.RawSignatureValues()
		sponsored, err := types.SignNewTx(payerKey, types.NewFeeDelegationSigner(cfg.ChainID), types.NewFeeDelegatedDynamicFeeTx(&payer, inner))
		require.NoError(t, err)
		for _, tx := range []*types.Transaction{
			sign(&types.LegacyTx{Gas: gas, GasPrice: fee, To: &to}),
			sign(&types.AccessListTx{ChainID: cfg.ChainID, Gas: gas, GasPrice: fee, To: &to}),
			dynamic,
			sign(&types.BlobTx{
				ChainID: id, Gas: gas, To: to, GasFeeCap: uint256.MustFromBig(fee), GasTipCap: uint256.MustFromBig(tip),
				BlobFeeCap: uint256.NewInt(1), BlobHashes: sc.BlobHashes(), Sidecar: sc,
			}),
			sign(&types.SetCodeTx{
				ChainID: id, Gas: gas, To: to, GasFeeCap: uint256.MustFromBig(fee), GasTipCap: uint256.MustFromBig(tip),
				AuthList: []types.SetCodeAuthorization{auth},
			}),
			sponsored,
		} {
			t.Run(fmt.Sprintf("type%02x/gas%d", tx.Type(), gas), func(t *testing.T) {
				require.Equal(t, gas, tx.Gas())
				before := checkCapBlock(t, genesis, authorKey, tx, at-1, nil)
				checkCapBlock(t, genesis, authorKey, tx, at, before)
			})
		}
	}
}

func checkCapBlock(t *testing.T, genesis *core.Genesis, authorKey *ecdsa.PrivateKey, tx *types.Transaction, ts uint64, previous *types.Block) *types.Block {
	cfg := genesis.Config
	author := crypto.PubkeyToAddress(authorKey.PublicKey)
	disk := rawdb.NewMemoryDatabase()
	defer disk.Close()
	ib := backend.New(cfg, authorKey, nil, disk, nil)
	wrapper := beacon.New(ib)
	chain, err := core.NewBlockChain(disk, genesis, wrapper, nil)
	require.NoError(t, err)
	defer chain.Stop()
	legacy := legacypool.New(legacypool.DefaultConfig, chain)
	pool, err := txpool.New(1, chain, []txpool.SubPool{legacy})
	require.NoError(t, err)
	defer pool.Close()
	miner := &Miner{config: &DefaultConfig, chainConfig: cfg, chain: chain, engine: wrapper, txpool: pool}
	parent := chain.Genesis().Header()
	h := &types.Header{
		ParentHash: parent.Hash(), Number: big.NewInt(1), GasLimit: parent.GasLimit, BaseFee: eip1559.CalcBaseFee(cfg, parent),
		BlobGasUsed: new(uint64), ExcessBlobGas: new(uint64), ParentBeaconRoot: new(common.Hash),
		WithdrawalsHash: &types.EmptyWithdrawalsHash, RequestsHash: &types.EmptyRequestsHash,
	}
	require.NoError(t, wrapper.Prepare(chain, h))
	h.Time, h.Coinbase = ts, author
	env, err := miner.makeEnv(parent, h, author, false)
	require.NoError(t, err)
	defer env.discard()
	require.NoError(t, miner.reserveSystemTxsGas(env))
	env.bal.Merge(core.PreExecution(t.Context(), h.ParentBeaconRoot, parent, cfg, env.evm, h.Number, h.Time))
	over := ts == *cfg.OsakaTime && tx.Gas() > params.MaxTxGas
	blobTx := tx.Type() == types.BlobTxType
	opts := &txpool.ValidationOptions{Config: cfg, Accept: 1 << tx.Type(), MaxSize: tx.Size(), MaxBlobCount: 1, MinTip: big.NewInt(1)}
	validation := txpool.ValidateTransaction(tx, h, env.signer, opts)
	switch {
	case blobTx:
		require.ErrorIs(t, validation, core.ErrTxTypeNotSupported)
		require.ErrorContains(t, validation, "Istanbul")
	case over:
		require.ErrorIs(t, validation, core.ErrGasLimitTooHigh)
	default:
		require.NoError(t, validation)
	}
	if !blobTx {
		require.NoError(t, pool.Add(types.Transactions{tx}, true)[0])
		require.True(t, pool.Has(tx.Hash()))
		_, count := pool.Pending(txpool.PendingFilter{})
		require.Equal(t, 1, count)
		require.NoError(t, miner.fillTransactions(t.Context(), nil, env))
		require.Empty(t, env.revertedTxs)
	}
	// Reach worker execution directly for blobs and transactions filtered before execution.
	if blobTx || over {
		require.Empty(t, env.txs)
		env.state.SetTxContext(tx.Hash(), 0, 1)
		err = miner.commitTransaction(t.Context(), env, tx)
		if over {
			require.ErrorIs(t, err, core.ErrGasLimitTooHigh)
			require.Empty(t, env.txs)
		} else {
			require.NoError(t, err)
		}
	}
	body := &types.Body{Transactions: env.txs, Withdrawals: types.Withdrawals{}}
	block, _, err := core.FinalizeAndAssemble(chain, wrapper, h, env.state, body, env.receipts, env.bal, nil)
	require.NoError(t, err)
	seal := func(block *types.Block) *types.Block {
		t.Helper()
		header := block.Header()
		header.Time = ts
		sig, err := crypto.Sign(engine.PrepareCommittedSeal(header, 0), authorKey)
		require.NoError(t, err)
		require.NoError(t, engine.ApplyHeaderIstanbulExtra(header, func(x *types.IstanbulExtra) error {
			x.CommittedSeal = [][]byte{sig}
			return nil
		}))
		return block.WithSeal(header)
	}
	block = seal(block.WithSidecars(env.sidecars))
	if over {
		// Re-seal the previously accepted block at activation to test import independently of the pool.
		require.NotNil(t, previous)
		_, err = chain.InsertChain(types.Blocks{seal(previous)})
		require.ErrorIs(t, err, core.ErrGasLimitTooHigh)
		require.Equal(t, parent.Hash(), chain.CurrentBlock().Hash())
		require.Empty(t, block.Transactions())
	} else {
		require.Len(t, block.Transactions(), 1)
		require.Equal(t, tx.Hash(), block.Transactions()[0].Hash())
		require.Less(t, block.GasUsed(), params.MaxTxGas-1)
	}
	_, err = chain.InsertChain(types.Blocks{block})
	require.NoError(t, err)
	require.Equal(t, block.Hash(), chain.CurrentBlock().Hash())
	if !over {
		receipts := chain.GetReceiptsByHash(block.Hash())
		require.Len(t, receipts, 1)
		require.Equal(t, types.ReceiptStatusSuccessful, receipts[0].Status)
	} else if !blobTx {
		require.NoError(t, pool.Sync())
		require.False(t, pool.Has(tx.Hash()))
		require.ErrorIs(t, pool.Add(types.Transactions{tx}, true)[0], core.ErrGasLimitTooHigh)
	}
	return block
}
