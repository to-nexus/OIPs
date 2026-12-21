// Run as a go-cross eth test using the overlay in verification.md.
package eth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/txpool"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/eth/ethconfig"
	ethproto "github.com/ethereum/go-ethereum/eth/protocols/eth"
	"github.com/ethereum/go-ethereum/node"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/p2p/enode"
	wt "github.com/ethereum/go-ethereum/p2p/quic"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/quic-go/webtransport-go"
	"github.com/stretchr/testify/require"
)

func oip59Encode(t *testing.T, v any) []byte {
	t.Helper()
	b, err := rlp.EncodeToBytes(v)
	require.NoError(t, err)
	return b
}

func TestOIP59_WebTransport(t *testing.T) {
	data, err := os.ReadFile(os.Getenv("OIP2_VECTOR"))
	require.NoError(t, err)
	var v struct {
		ChainID int64 `json:"chain_id,string"`
		Sender  common.Address
		Payer   common.Address `json:"fee_payer"`
		Hash    common.Hash    `json:"transaction_hash"`
		Wrapper hexutil.Bytes  `json:"raw_transaction"`
		Inner   hexutil.Bytes  `json:"sender_raw_transaction"`
	}
	require.NoError(t, json.Unmarshal(data, &v))
	submit := oip59Encode(t, [][]byte{v.Wrapper})
	require.Len(t, submit, 209)
	require.Equal(t, common.FromHex("f8cfb8cd07"), submit[:5])

	run := func(t *testing.T, funded bool) {
		stack, err := node.New(&node.Config{Name: "oip59", P2P: p2p.Config{
			NoDial: true, NoDiscovery: true, ListenQUICAddr: "127.0.0.1:0", MaxBrowserPeers: 10,
		}})
		require.NoError(t, err)
		defer stack.Close()
		cfg := *params.AllDevChainProtocolChanges
		cfg.ChainID, cfg.AdventureTime = big.NewInt(v.ChainID), new(uint64)
		cfg.OsakaTime, cfg.BogotaTime = nil, nil
		alloc := types.GenesisAlloc{v.Sender: {Balance: big.NewInt(params.Ether)}}
		if funded {
			alloc[v.Payer] = types.Account{Balance: big.NewInt(params.Ether)}
		}
		genesis := &core.Genesis{Config: &cfg, GasLimit: 30_000_000, Difficulty: big.NewInt(1), Alloc: alloc}
		service, err := New(stack, &ethconfig.Config{Genesis: genesis})
		require.NoError(t, err)
		require.NoError(t, stack.Start())

		server := stack.Server()
		url := "https://" + server.ListenQUICAddr + "/devp2p"
		var hashes wt.CertHashEntry
		require.NoError(t, server.LocalNode().Node().Load(&hashes))
		require.Len(t, hashes, 64)
		dialer := webtransport.Dialer{TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, // Pin the loopback node's self-signed certificate from its ENR.
			VerifyConnection: func(cs tls.ConnectionState) error {
				hash := sha256.Sum256(cs.PeerCertificates[0].Raw)
				if !bytes.Equal(hash[:], hashes[:32]) {
					return errors.New("certificate does not match qh")
				}
				return nil
			},
		}}
		defer dialer.Close()
		if funded {
			for _, headers := range []http.Header{nil, {"Wt-Available-Protocols": {"42"}}} {
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				resp, _, err := dialer.Dial(ctx, url, headers)
				cancel()
				require.Error(t, err)
				require.NotNil(t, resp)
				require.Equal(t, http.StatusBadRequest, resp.StatusCode)
			}
		}
		dialer.ApplicationProtocols = []string{"eth/68", "webtx/1", "istanbul/100"}
		// Each exchange gets a fresh session. The pool persists across exchanges on this node.
		check := func(code uint64, payload []byte, result, disconnect string, retained []byte) {
			t.Helper()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			_, session, err := dialer.Dial(ctx, url, nil)
			require.NoError(t, err)
			defer session.CloseWithError(0, "")
			stream, err := session.AcceptStream(ctx)
			require.NoError(t, err)
			conn := wt.NewConn(session, stream, nil)
			require.NoError(t, conn.SetDeadline(time.Now().Add(15*time.Second)))
			caps := make([]byte, 9)
			_, err = io.ReadFull(conn, caps)
			require.NoError(t, err)
			require.Equal(t, common.FromHex("c88777656274782f31"), caps)
			conn.SetSnappy(true)
			if payload != nil {
				_, err = conn.WriteFrame(code, payload)
				require.NoError(t, err)
			}
			if result != "" {
				reply, data, _, err := conn.ReadFrame()
				require.NoError(t, err)
				require.Equal(t, uint64(0x11), reply)
				require.Equal(t, common.FromHex(result), data)
			}
			reason, data, _, err := conn.ReadFrame()
			require.NoError(t, err)
			require.Equal(t, uint64(1), reason)
			require.Equal(t, common.FromHex(disconnect), data)
			tx := service.TxPool().Get(v.Hash)
			if retained == nil {
				require.Nil(t, tx)
				return
			}
			require.NotNil(t, tx)
			raw, err := tx.MarshalBinary()
			require.NoError(t, err)
			require.Equal(t, retained, raw)
		}
		if !funded {
			check(0x10, submit, "c2c105", "c110", nil)
			check(0x10, oip59Encode(t, [][]byte{v.Wrapper, v.Inner}), "c4c105c180", "c110", v.Inner)
			return
		}
		check(0x10, submit, "c2c180", "c108", v.Wrapper)
		check(0x10, submit, "c2c101", "c110", v.Wrapper)
		check(0x10, oip59Encode(t, [][]byte{v.Inner}), "c2c101", "c110", v.Wrapper)
		check(0x10, []byte{0xc0}, "c0", "c108", v.Wrapper)
		check(0x11, []byte{0xc0}, "", "c102", v.Wrapper)
		check(0x10, []byte{0xc1, 1}, "", "c102", v.Wrapper)
		check(0, nil, "", "c10b", v.Wrapper)
	}
	t.Run("funded_payer", func(t *testing.T) { run(t, true) })
	t.Run("unfunded_payer", func(t *testing.T) { run(t, false) })
}

type oip59Pool struct {
	*testTxPool
	calls   int
	results []error
}

// Add records admission attempts and returns controlled per-item results.
func (p *oip59Pool) Add(txs []*types.Transaction, sync bool) []error {
	p.calls++
	if p.results != nil {
		return p.results
	}
	return p.testTxPool.Add(txs, sync)
}

func TestOIP59_Submit(t *testing.T) {
	h := newTestHandler(ethconfig.FullSync)
	defer h.close()
	batch := func(n int) []byte {
		txs := make(types.Transactions, n)
		for i := range txs {
			txs[i] = types.NewTx(&types.LegacyTx{Nonce: uint64(i)})
		}
		return oip59Encode(t, txs)
	}
	sized := func(n int) []byte {
		// The batch, transaction and data each have a four-byte prefix, plus eight empty fields.
		tx := types.NewTx(&types.LegacyTx{Data: make([]byte, n-20)})
		payload := oip59Encode(t, types.Transactions{tx})
		require.Len(t, payload, n)
		return payload
	}
	lookup := errors.New("eligibility lookup failed")
	badSecond := oip59Encode(t, []any{types.NewTx(&types.LegacyTx{}), []byte{1}})
	mixed := []error{
		nil, txpool.ErrAlreadyKnown, core.ErrNonceTooLow, txpool.ErrReplaceUnderpriced,
		txpool.ErrTxGasPriceTooLow, fmt.Errorf("wrapped: %w", core.ErrFeePayerInsufficientFunds),
		core.ErrIntrinsicGas, txpool.ErrUnderpriced, types.ErrInvalidSig,
	}
	for _, tc := range []struct {
		name      string
		payload   []byte
		denyAt    int
		lookupErr error
		results   []error
		want      string
		stop      error
		calls     int
	}{
		{name: "initial_validator", denyAt: 1, stop: p2p.DiscUselessPeer},
		{name: "initial_error", denyAt: 1, lookupErr: lookup, stop: p2p.DiscUselessPeer},
		{name: "late_validator", payload: batch(2), denyAt: 2, want: "c4c107c107"},
		{name: "late_error", payload: batch(2), denyAt: 2, lookupErr: lookup, want: "c4c107c107"},
		{name: "mixed", payload: batch(9), results: mixed, calls: 1,
			want: "d2c180c101c102c103c104c105c106c107c108", stop: p2p.DiscSubprotocolError},
		{name: "underpriced", payload: batch(1), results: []error{txpool.ErrUnderpriced}, calls: 1,
			want: "c2c107", stop: p2p.DiscSubprotocolError},
		{name: "sixteen", payload: batch(16), want: "e0" + strings.Repeat("c180", 16), calls: 1},
		{name: "seventeen", payload: batch(17), stop: p2p.DiscProtocolError},
		{name: "bad_second", payload: badSecond, stop: p2p.DiscProtocolError},
		{name: "max_bytes", payload: sized(262144), want: "c2c180", calls: 1},
		{name: "over_max", payload: sized(262145), stop: p2p.DiscProtocolError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := &oip59Pool{testTxPool: newTestTxPool(), results: tc.results}
			checks := 0
			checker := validatorFunc(func(common.Address) (bool, error) {
				checks++
				if checks == tc.denyAt {
					return tc.lookupErr == nil, tc.lookupErr
				}
				return false, nil
			})
			permission := ethproto.NewPermissionPeers(enode.ID{1}, checker, nil)
			service := &Ethereum{
				handler: &handler{chain: h.chain, txpool: pool, permission: permission},
				config:  &ethconfig.Config{},
			}
			var protocol p2p.Protocol
			for _, p := range service.Protocols() {
				if p.Name == "webtx" && p.Version == 1 {
					protocol = p
				}
			}
			require.True(t, protocol.AllowBrowser)
			client, server := p2p.MsgPipe()
			defer client.Close()
			done := make(chan error, 1)
			go func() {
				defer server.Close()
				done <- protocol.Run(nil, server)
			}()
			if tc.payload != nil {
				require.NoError(t, p2p.SendWithNoEncoding(client, 0, tc.payload))
			}
			if tc.want != "" {
				require.NoError(t, p2p.ExpectMsg(client, 1, rlp.RawValue(common.FromHex(tc.want))))
			}
			_, err := client.ReadMsg()
			require.ErrorIs(t, err, p2p.ErrPipeClosed)
			require.Equal(t, tc.stop, <-done)
			require.Equal(t, tc.calls, pool.calls)
		})
	}
}
