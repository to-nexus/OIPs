// Overlay this file into go-cross v1.5.0's eth package.
package eth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi/bind/v2"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/consensus/istanbul/backend"
	"github.com/ethereum/go-ethereum/contracts"
	"github.com/ethereum/go-ethereum/contracts/latest"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/eth/protocols/eth"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/require"
)

type (
	admissionChain struct {
		consensus.ChainHeaderReader
		bind.ContractBackend
		head     atomic.Pointer[types.Header]
		eligible sync.Map
	}
	admissionStream struct {
		p2p.MsgReadWriter
		reads, writes int
	}
)

func (c *admissionChain) Config() *params.ChainConfig                 { return params.CrossChainConfig }
func (c *admissionChain) CurrentHeader() *types.Header                { return c.head.Load() }
func (c *admissionChain) GetHeader(common.Hash, uint64) *types.Header { return nil }
func (c *admissionChain) Genesis() *types.Block {
	return types.NewBlockWithHeader(&types.Header{Number: new(big.Int)})
}
func (c *admissionChain) GetTd(_ common.Hash, n uint64) *big.Int {
	return new(big.Int).SetUint64(n + 1)
}

func (c *admissionChain) CallContract(_ context.Context, msg ethereum.CallMsg, number *big.Int) ([]byte, error) {
	addr := common.BytesToAddress(msg.Data)
	if *msg.To != contracts.StakeHubAddr || number.Cmp(c.CurrentHeader().Number) != 0 || !bytes.Equal(msg.Data, latest.NewStakeHub().PackIsEligibleValidator(addr)) {
		return nil, errors.New("unexpected StakeHub query")
	}
	ok, known := c.eligible.Load(addr)
	if !known {
		return nil, errors.New("state unavailable")
	}
	if ok.(bool) {
		return common.LeftPadBytes([]byte{1}, 32), nil
	}
	return make([]byte, 32), nil
}

func (s *admissionStream) ReadMsg() (p2p.Msg, error) {
	s.reads++
	return s.MsgReadWriter.ReadMsg()
}

func (s *admissionStream) WriteMsg(msg p2p.Msg) error {
	s.writes++
	return s.MsgReadWriter.WriteMsg(msg)
}

func TestOIP28_Admission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := rawdb.NewMemoryDatabase()
		defer db.Close()
		chain := new(admissionChain)
		// Use real checkpoint decoding. Without a checkpoint the header lookup fails.
		head := func(n int64, members ...common.Address) {
			header := &types.Header{Number: big.NewInt(n), Time: *chain.Config().BreakpointTime + 1}
			if members != nil {
				hash := header.Hash()
				blob, err := json.Marshal(map[string]any{"number": n, "hash": hash, "validators": members})
				require.NoError(t, err)
				require.NoError(t, db.Put(append(rawdb.IstanbulSnapshotPrefix, hash[:]...), blob))
			}
			chain.head.Store(header)
		}
		h := &handler{peers: newPeerSet(), quitSync: make(chan struct{})}
		// After server shutdown, let LevelDB drain its pool before the test clock stops.
		t.Cleanup(func() { time.Sleep(2 * time.Second) })
		var (
			result error
			stream *admissionStream
		)
		start := func(local bool) (*p2p.Server, common.Address) {
			key, err := crypto.GenerateKey()
			require.NoError(t, err)
			protocol := p2p.Protocol{Name: "eth", Version: eth.ETH68, Length: 17}
			protocol.Run = func(p *p2p.Peer, rw p2p.MsgReadWriter) error {
				var perm *eth.PermissionPeers
				streamReader := rw
				if local {
					stream = &admissionStream{MsgReadWriter: rw}
					rw, perm = stream, h.permission
				}
				peer := eth.NewPeer(eth.ETH68, p, rw, nil, nil, chain.Config())
				defer peer.Close()
				err := peer.Handshake(612055, chain, eth.BlockRangeUpdatePacket{}, perm)
				if local {
					result = err
				}
				if err != nil {
					return err
				}
				if local {
					if err := h.peers.registerPeer(peer, nil); err != nil {
						return err
					}
					defer h.peers.unregisterPeer(peer.ID())
				}
				_, err = streamReader.ReadMsg()
				return err
			}
			srv := &p2p.Server{Config: p2p.Config{PrivateKey: key, MaxPeers: 8, NoDiscovery: true, NoDial: true, Protocols: []p2p.Protocol{protocol}}}
			require.NoError(t, srv.Start())
			t.Cleanup(srv.Stop)
			return srv, crypto.PubkeyToAddress(key.PublicKey)
		}
		local, self := start(true)
		old, previous := start(false)
		next, current := start(false)
		// Let each server finish signing its first ENR before Self takes the same lock.
		time.Sleep(time.Second)
		engine := backend.New(chain.Config(), local.PrivateKey, nil, db, chain)
		checker := eth.NewIstanbulValidatorChecker(engine, chain)
		require.NotNil(t, checker)
		h.permission = eth.NewPermissionPeers(local.Self().ID(), checker, nil)
		head(1)
		_, err := checker.IsValidator(self)
		require.ErrorContains(t, err, "state unavailable")
		h.wg.Add(1)
		go h.permissionSweepLoop()
		defer close(h.quitSync)
		synctest.Wait()

		connect := func(remote *p2p.Server, allow bool) {
			t.Helper()
			result, stream = nil, nil
			// Connection flag values from p2p/server.go.
			const dynDialedConn, inboundConn = 1, 4
			a, b := net.Pipe()
			done := make(chan error, 1)
			go func() { done <- remote.SetupConn(a, dynDialedConn, local.Self()) }()
			require.NoError(t, local.SetupConn(b, inboundConn, nil))
			require.NoError(t, <-done)
			synctest.Wait()
			require.NotNil(t, stream)
			if allow {
				require.NoError(t, result)
				require.Equal(t, 1, stream.reads)
				require.Equal(t, 1, stream.writes)
				require.NotNil(t, h.peers.peer(remote.Self().ID().String()))
			} else {
				require.ErrorContains(t, result, "peer rejected by consensus permissioning")
				require.Zero(t, stream.reads)
				require.Zero(t, stream.writes)
				require.Zero(t, remote.PeerCount())
			}
		}
		sweep := func(want int) {
			t.Helper()
			time.Sleep(30 * time.Second)
			synctest.Wait()
			require.Equal(t, want, h.peers.len())
			require.Equal(t, want, local.PeerCount())
		}

		// Unknown local state permits sync. Once self is known, a peer error fails closed.
		connect(old, true)
		head(1024, self)
		sweep(0)
		connect(old, false)

		// The old key still signs. Its replacement qualifies through StakeHub.
		chain.eligible.Store(previous, false)
		chain.eligible.Store(current, true)
		head(2048, self, previous)
		connect(old, true)
		connect(next, true)
		head(3072, self)
		chain.eligible.Store(current, false)
		sweep(1)
		require.Equal(t, 1, next.PeerCount())
		connect(old, false)
		sweep(0)
		connect(next, false)

		// A cached negative survives a head change but cannot override a snapshot.
		chain.eligible.Store(current, true)
		head(4096, self)
		connect(next, false)
		head(5120, self, current)
		connect(next, true)
		head(6144, self)
		sweep(0)
		connect(next, false)
		sweep(0)
		connect(next, true)

		// An explicit trust change grants an exception only while it lasts.
		local.AddTrustedPeer(old.Self())
		connect(old, true)
		local.RemoveTrustedPeer(old.Self())
		sweep(1)
		require.Equal(t, 1, next.PeerCount())
		connect(old, false)
	})
}
