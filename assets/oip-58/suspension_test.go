// Run as a go-cross eth test using the overlay in verification.md.
package eth

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"path/filepath"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/contracts"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/eth/ethconfig"
	"github.com/ethereum/go-ethereum/node"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/ethereum/go-ethereum/version"
	"github.com/stretchr/testify/require"
)

func TestOIP58_SuspendIstanbulValidator(t *testing.T) {
	const (
		method     = "admin_suspendIstanbulValidator"
		deadline   = uint64(2_000_000_000)
		legacyNull = version.Major == 1 && version.Minor == 4
	)
	type response struct {
		hash common.Hash
		err  error
	}
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	other, err := crypto.GenerateKey()
	require.NoError(t, err)
	sender := crypto.PubkeyToAddress(key.PublicKey)
	ipc := filepath.Join(t.TempDir(), "s.ipc")

	// Follow the release fixture, with a local IPC endpoint and no discovery or dialing.
	start := func(t *testing.T, removeHub bool) (*Ethereum, *rpc.Client, func(...*types.Transaction)) {
		t.Helper()
		cfg := *params.CrossDev3ChainConfig
		istanbul := *cfg.Istanbul
		posa := *istanbul.PoSA
		cfg.Istanbul, istanbul.PoSA, cfg.BreakpointTime = &istanbul, &posa, nil
		posa.Validators = append([]params.PoSAValidator(nil), posa.Validators[:2]...)
		posa.Validators[0].Validator = sender
		posa.Validators[1].Validator = crypto.PubkeyToAddress(other.PublicKey)
		genesis := &core.Genesis{Config: &cfg, GasLimit: 30_000_000, Difficulty: big.NewInt(1), Alloc: make(types.GenesisAlloc)}
		for _, v := range posa.Validators {
			genesis.Alloc[v.Validator] = types.Account{Balance: big.NewInt(params.Ether)}
		}
		require.NoError(t, core.MakeGenesis(genesis, core.GenesisContracts{Breakpoint: true}))
		if removeHub {
			delete(genesis.Alloc, contracts.StakeHubAddr)
		}
		cfg.Istanbul, cfg.TerminalTotalDifficulty, cfg.AdventureTime = nil, common.Big0, nil
		stack, err := node.New(&node.Config{IPCPath: ipc, P2P: p2p.Config{PrivateKey: key, NoDiscovery: true, NoDial: true}})
		require.NoError(t, err)
		t.Cleanup(func() { stack.Close() })
		service, err := New(stack, &ethconfig.Config{Genesis: genesis, RPCGasCap: 50_000_000})
		require.NoError(t, err)
		require.NoError(t, stack.Start())
		client, err := rpc.DialIPC(t.Context(), stack.IPCEndpoint())
		require.NoError(t, err)
		t.Cleanup(client.Close)
		var history [][]*types.Transaction
		insert := func(txs ...*types.Transaction) {
			t.Helper()
			history = append(history, txs)
			db, blocks, _ := core.GenerateChainWithGenesis(genesis, beacon.New(ethash.NewFaker()), len(history), func(i int, b *core.BlockGen) {
				b.SetParentBeaconRoot(common.Hash{})
				for _, tx := range history[i] {
					b.AddTx(tx)
				}
			})
			defer db.Close()
			_, err := service.BlockChain().InsertChain(blocks)
			require.NoError(t, err)
		}
		return service, client, insert
	}
	send := func(client *rpc.Client, end any) <-chan response {
		done := make(chan response, 1)
		go func() {
			var hash common.Hash
			err := client.Call(&hash, method, end)
			done <- response{hash, err}
		}()
		return done
	}
	pending := func(t *testing.T, service *Ethereum, nonce uint64, end uint64) *types.Transaction {
		t.Helper()
		var tx *types.Transaction
		require.Eventually(t, func() bool {
			txs, _ := service.TxPool().ContentFrom(sender)
			for _, candidate := range txs {
				if candidate.Nonce() == nonce {
					tx = candidate
					return true
				}
			}
			return false
		}, 5*time.Second, 10*time.Millisecond)
		require.Equal(t, uint8(types.DynamicFeeTxType), tx.Type())
		require.Equal(t, contracts.StakeHubAddr, *tx.To())
		require.Zero(t, tx.Value().Sign())
		require.Equal(t, fmt.Sprintf("0x2649fef2%064x", end), hexutil.Encode(tx.Data()))
		signer, err := types.Sender(types.LatestSignerForChainID(service.BlockChain().Config().ChainID), tx)
		require.NoError(t, err)
		require.Equal(t, sender, signer)
		return tx
	}
	checkState := func(t *testing.T, client *rpc.Client, end uint64) {
		t.Helper()
		op := params.CrossDev3ChainConfig.Istanbul.PoSA.Validators[0].Operator
		call := map[string]any{"to": contracts.StakeHubAddr, "input": fmt.Sprintf("0xc9c21e82%064x", op.Bytes())}
		var info hexutil.Bytes
		require.NoError(t, client.Call(&info, "eth_call", call, "latest"))
		require.Len(t, info, 64)
		flag := 0
		if end != 0 {
			flag = 1
		}
		require.Equal(t, fmt.Sprintf("0x%064x%064x", end, flag), hexutil.Encode(info))
	}
	checkError := func(t *testing.T, err error, code int) {
		t.Helper()
		var rpcErr rpc.Error
		require.ErrorAs(t, err, &rpcErr)
		require.Equal(t, code, rpcErr.ErrorCode())
	}

	t.Run("set extend and clear", func(t *testing.T) {
		service, client, insert := start(t, false)
		for i, end := range []uint64{deadline, deadline + 3600, 0} {
			var arg any = end
			if end == 0 {
				// Check [null] while a deadline is active so a mistaken clear is visible.
				if legacyNull {
					arg = nil
				} else {
					checkError(t, client.Call(nil, method, nil), -32602)
					checkState(t, client, deadline+3600)
				}
			}
			done := send(client, arg)
			tx := pending(t, service, uint64(i), end)
			select {
			case res := <-done:
				t.Fatalf("returned before inclusion: %v", res)
			default:
			}
			insert(tx)
			res := <-done
			require.NoError(t, res.err)
			require.Equal(t, tx.Hash(), res.hash)
			checkState(t, client, end)
		}
	})

	t.Run("decoder and contract limits", func(t *testing.T) {
		service, client, _ := start(t, false)
		invalid := [][]any{nil, {"0x77359400"}, {"2000000000"}, {-1}, {1.5}, {0, 1}, {json.RawMessage("18446744073709551616")}}
		for _, args := range invalid {
			checkError(t, client.Call(nil, method, args...), -32602)
		}
		for _, end := range []uint64{1 << 48, ^uint64(0)} {
			err := client.Call(nil, method, end)
			checkError(t, err, 3)
			require.ErrorContains(t, err, "SafeCastOverflowedUintDowncast(uint8,uint256)")
			var data rpc.DataError
			require.ErrorAs(t, err, &data)
			require.Equal(t, fmt.Sprintf("0x6dfcc650%064x%064x", 48, end), data.ErrorData())
		}
		p, q := service.TxPool().Stats()
		require.Zero(t, p+q)
	})

	t.Run("missing proxy", func(t *testing.T) {
		service, client, _ := start(t, true)
		err := client.Call(nil, method, deadline)
		checkError(t, err, -32000)
		require.EqualError(t, err, "stake hub is not deployed")
		p, q := service.TxPool().Stats()
		require.Zero(t, p+q)
	})

	t.Run("three nonce conflicts", func(t *testing.T) {
		service, client, insert := start(t, false)
		done := send(client, deadline)
		for n := uint64(0); n < 3; n++ {
			tx := pending(t, service, n, deadline)
			insert(types.MustSignNewTx(key, types.LatestSignerForChainID(tx.ChainId()), &types.DynamicFeeTx{
				ChainID: tx.ChainId(), Nonce: n, GasTipCap: tx.GasTipCap(), GasFeeCap: tx.GasFeeCap(), Gas: params.TxGas, To: &sender,
			}))
		}
		res := <-done
		checkError(t, res.err, -32000)
		require.EqualError(t, res.err, "suspend tx is dropped 3 times")
		checkState(t, client, 0)
	})

	t.Run("failed receipt after another suspension", func(t *testing.T) {
		service, client, insert := start(t, false)
		done := send(client, deadline)
		tx := pending(t, service, 0, deadline)
		first := types.MustSignNewTx(other, types.LatestSignerForChainID(tx.ChainId()), &types.DynamicFeeTx{
			ChainID: tx.ChainId(), GasTipCap: tx.GasTipCap(), GasFeeCap: tx.GasFeeCap(), Gas: 1_000_000, To: tx.To(), Data: tx.Data(),
		})
		insert(first, tx)
		res := <-done
		checkError(t, res.err, -32000)
		require.EqualError(t, res.err, "suspend tx "+tx.Hash().Hex()+" failed: execution reverted: NotEnoughValidators()")
		checkState(t, client, 0)
	})

	t.Run("cancel after admission", func(t *testing.T) {
		service, client, insert := start(t, false)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan response, 1)
		go func() {
			hash, err := NewAdminAPI(service).SuspendIstanbulValidator(ctx, deadline)
			done <- response{hash, err}
		}()
		tx := pending(t, service, 0, deadline)
		cancel()
		res := <-done
		require.ErrorIs(t, res.err, context.Canceled)
		require.Equal(t, tx.Hash(), res.hash)
		insert(tx)
		checkState(t, client, deadline)
	})

	t.Run("timeout then inclusion", func(t *testing.T) {
		service, client, insert := start(t, false)
		begin := time.Now()
		done := send(client, deadline)
		tx := pending(t, service, 0, deadline)
		res := <-done
		require.GreaterOrEqual(t, time.Since(begin), 30*time.Second)
		checkError(t, res.err, -32000)
		require.EqualError(t, res.err, "suspend tx "+tx.Hash().Hex()+" is not included yet: context deadline exceeded")
		insert(tx)
		checkState(t, client, deadline)
	})
}
