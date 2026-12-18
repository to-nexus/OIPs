// Run in go-cross v1.5.0 with the overlay in verification.md.
package backend

import (
	"bytes"
	"crypto/ecdsa"
	"math/big"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/core"
	"github.com/ethereum/go-ethereum/consensus/istanbul/protocols"
	"github.com/ethereum/go-ethereum/consensus/istanbul/validator"
	"github.com/ethereum/go-ethereum/consensus/misc/eip1559"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	independent "github.com/protolambda/bls12-381-util"
	"github.com/stretchr/testify/require"
)

func TestOIP23_Commit(t *testing.T) {
	cfg := *params.CrossChainConfig
	bravo := *cfg.BreakpointTime + 3
	cfg.BreakpointBravoTime = &bravo
	chain := headerChain{beaconTestChainReader{config: &cfg}, make(map[common.Hash]*types.Header)}
	// Keep the addresses and rotate all four BLS keys at epoch 300.
	var addresses []common.Address
	outer := make(map[common.Address]*ecdsa.PrivateKey)
	var keys [8]independent.SecretKey
	var pubs []types.BLSPublicKey
	for i := range keys {
		var scalar [32]byte
		scalar[31] = byte(i + 1)
		require.NoError(t, keys[i].Deserialize(&scalar))
		pub, err := independent.SkToPk(&keys[i])
		require.NoError(t, err)
		pubs = append(pubs, types.BLSPublicKey(pub.Serialize()))
		if i < 4 {
			k, err := crypto.ToECDSA(scalar[:])
			require.NoError(t, err)
			addr := crypto.PubkeyToAddress(k.PublicKey)
			outer[addr] = k
			addresses = append(addresses, addr)
		}
	}
	slices.SortFunc(addresses, func(a, b common.Address) int { return bytes.Compare(a[:], b[:]) })
	db := rawdb.NewMemoryDatabase()
	defer db.Close()
	sb := New(&cfg, outer[addresses[0]], nil, db, nil)
	sb.chain = chain
	prev := &types.Header{
		Number: big.NewInt(299), Time: bravo - 2, GasLimit: 30_000_000, BaseFee: big.NewInt(params.GWei),
		BlobGasUsed: new(uint64), ExcessBlobGas: new(uint64), MixDigest: types.IstanbulDigest,
	}
	chain.headers[prev.Hash()] = prev
	old := validator.NewSet(addresses, pubs[:4], sb.config.ProposerPolicy)
	sb.recents.Add(prev.Hash(), newSnapshot(sb.config.Epoch, 299, prev.Hash(), old))
	sign := func(i int, data []byte) []byte {
		sig := independent.Sign(&keys[i], data).Serialize()
		return sig[:]
	}
	aggregate := func(hash common.Hash, indices ...int) []byte {
		var sigs []*independent.Signature
		for _, i := range indices {
			sigs = append(sigs, independent.Sign(&keys[i], hash[:]))
		}
		agg, err := independent.Aggregate(sigs)
		require.NoError(t, err)
		sig := agg.Serialize()
		return sig[:]
	}
	header := func(parent *types.Header, i int, x types.IstanbulExtra) *types.Header {
		t.Helper()
		h := &types.Header{
			Number: new(big.Int).Add(parent.Number, common.Big1), Time: parent.Time + 1, ParentHash: parent.Hash(),
			Coinbase: addresses[0], UncleHash: types.EmptyUncleHash, Difficulty: big.NewInt(1),
			GasLimit: parent.GasLimit, BaseFee: eip1559.CalcBaseFee(&cfg, parent),
			BlobGasUsed: new(uint64), ExcessBlobGas: new(uint64), WithdrawalsHash: &types.EmptyWithdrawalsHash,
			ParentBeaconRoot: new(common.Hash), RequestsHash: &types.EmptyRequestsHash,
		}
		x.VanityData = make([]byte, 32)
		x.RandomReveal = sign(i, append(h.Number.Bytes(), cfg.ChainID.Bytes()...))
		tail := crypto.Keccak256Hash(x.RandomReveal)
		for j := 0; j < 16; j++ {
			tail[j] ^= parent.MixDigest[16+j]
		}
		h.MixDigest = types.MakeIstanbulDigest(tail, h.Time >= bravo)
		var err error
		h.Extra, err = rlp.EncodeToBytes(&x)
		require.NoError(t, err)
		return h
	}
	h := header(prev, 0, types.IstanbulExtra{Validators: addresses, Signers: pubs[4:]})
	digest := filteredHash(t, h, 0)
	sealHash := filteredHash(t, h, 2)
	require.NotEqual(t, digest, sealHash)
	sb.proposedBlockHash.Store(&digest)
	receive := core.New(sb, sb.config).OIP23Receiver(old, types.NewBlockWithHeader(h), big.NewInt(2))
	send := func(i int, seal []byte, hash common.Hash, corrupt bool, want int, valid bool) {
		t.Helper()
		m := protocols.NewCommit(h.Number, big.NewInt(2), hash, seal)
		payload, err := m.EncodePayloadForSigning()
		require.NoError(t, err)
		sig, err := crypto.Sign(crypto.Keccak256(payload), outer[addresses[i]])
		require.NoError(t, err)
		if corrupt {
			sig[64] = 27
		}
		m.SetSignature(sig)
		raw, err := rlp.EncodeToBytes(m)
		require.NoError(t, err)
		count, err := receive(raw)
		if valid {
			require.NoError(t, err)
		} else {
			require.Error(t, err)
		}
		require.Equal(t, want, count)
	}
	a := sign(0, sealHash[:])
	// Invalid outer signature, wrong BLS source, wrong signed round and wrong proposal.
	send(0, a, digest, true, 0, false)
	send(1, a, digest, false, 0, false)
	send(0, sign(0, digest[:]), digest, false, 0, false)
	send(0, a, sealHash, false, 0, false)
	send(0, a, digest, false, 1, true)
	send(0, a, digest, false, 1, true)
	send(1, sign(1, sealHash[:]), digest, false, 2, true)
	send(3, sign(3, sealHash[:]), digest, false, 3, true)
	require.Len(t, sb.commitCh, 1)
	epoch := (<-sb.commitCh).Header()
	require.Equal(t, digest, epoch.Hash())
	require.NoError(t, sb.VerifyHeader(chain, epoch))
	checkAggregate(t, epoch, old)
	x, err := types.ExtractIstanbulExtra(epoch)
	require.NoError(t, err)
	require.Equal(t, uint32(2), x.Round)
	require.Equal(t, []uint64{11}, x.SignersBitset)
	require.Equal(t, aggregate(sealHash, 0, 1, 3), x.CommittedSeal[0])
	t.Logf("epoch seal %x", x.CommittedSeal[0])
	bad := func(bits []uint64, round uint32, seals ...[]byte) {
		t.Helper()
		changed := *x
		changed.SignersBitset, changed.Round, changed.CommittedSeal = bits, round, seals
		copy := *epoch
		raw, err := rlp.EncodeToBytes(&changed)
		require.NoError(t, err)
		copy.Extra = raw
		require.Equal(t, digest, copy.Hash())
		require.Error(t, sb.VerifyHeader(chain, &copy))
	}
	bad([]uint64{3}, 2, aggregate(sealHash, 0, 1))
	bad([]uint64{11, 0}, 2, x.CommittedSeal[0])
	bad([]uint64{27}, 2, x.CommittedSeal[0])
	bad([]uint64{7}, 2, x.CommittedSeal[0])
	bad([]uint64{11}, 3, x.CommittedSeal[0])
	bad([]uint64{11}, 2, a, a)
	bad([]uint64{11}, 2, a[:95])
	bad(nil, 2, x.CommittedSeal[0])
	broken := slices.Clone(pubs[:4])
	broken[1] = types.BLSPublicKey{}
	require.Error(t, sb.Engine().VerifyHeader(chain, epoch, nil, validator.NewSet(addresses, broken, sb.config.ProposerPolicy)))
	duplicate := []istanbul.SignedSeal{signedSeal(a), signedSeal(a)}
	require.ErrorIs(t, sb.Engine().CommitHeader(chain, types.CopyHeader(h), duplicate, big.NewInt(2)), istanbul.ErrDuplicatedSigner)

	// Use a different valid certificate so verification cannot reuse the local parent seal.
	chain.headers[digest] = epoch
	cert := &types.ParentCommit{Round: 2, SignersBitset: []uint64{7}, CommittedSeal: aggregate(sealHash, 0, 1, 2)}
	extra := types.IstanbulExtra{ParentCommit: cert, Round: 3, SignersBitset: []uint64{11}}
	childHash := filteredHash(t, header(epoch, 4, extra), 3)
	extra.CommittedSeal = [][]byte{aggregate(childHash, 4, 5, 7)}
	child := header(epoch, 4, extra)
	require.NoError(t, sb.VerifyHeader(chain, child))
	next, err := sb.snapshot(chain, 300, digest, nil)
	require.NoError(t, err)
	checkAggregate(t, child, next.ValSet)
	require.ErrorIs(t, sb.Engine().VerifyParentCommit(chain, child, epoch, next.ValSet), istanbul.ErrInvalidParentCommit)
	require.Error(t, sb.Engine().VerifyHeader(chain, child, nil, old))
}
