// Run in go-cross v1.5.0 with the overlay in verification.md.
package backend

import (
	"bytes"
	"fmt"
	"math/big"
	"os"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus/istanbul/validator"
	"github.com/ethereum/go-ethereum/contracts"
	"github.com/ethereum/go-ethereum/contracts/breakpoint"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/stateless"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/ethereum/go-ethereum/trie"
	"github.com/ethereum/go-ethereum/triedb"
	"github.com/stretchr/testify/require"
)

type penaltyBlock struct {
	height   int64
	hash     string
	round    uint32
	mitigate bool
}

func TestOIP26_Replay(t *testing.T) {
	ctx := t.Context()
	client, err := ethclient.DialContext(ctx, os.Getenv("OIP26_RPC"))
	require.NoError(t, err)
	defer client.Close()
	id, err := client.ChainID(ctx)
	require.NoError(t, err)
	cfg := params.CrossChainConfig
	samples := []penaltyBlock{
		{51323794, "0x683da8f33e0989bd3c9983f2183fab04ba6e884aff120d4ad234ff90899bf9dd", 1, false},
		{51385589, "0x48cc36fb8ed44d248ffcfb4e12f7983245a729ea7c2706100f630d25fb95310a", 0, true},
	}
	if id.Cmp(params.ZoneZeroChainConfig.ChainID) == 0 {
		cfg = params.ZoneZeroChainConfig
		samples = []penaltyBlock{
			{44754720, "0xd7062507a1b769210ac22cc85bf1358ba1357d5c95b718b65c7df7832b685c91", 3, false},
			{44755200, "0xb5f66c3c350ef205262ab95ec38b224c0c435e9d2f3e810249824dd9e4155954", 1, false},
			{44755201, "0x11ce081453d46c2d85c11ed75ed2cb07b7012f00aeaa8ec1f7481d27d6556385", 0, false},
			{44756701, "0xb9a6eae5fb517e1f1b5fc1a6e71d9090d506b2043a7be15bce097addd0fe5a4f", 0, false},
			{44816406, "0x0bf3dee4a50fa870545fd5b1a8df13410df5fb7a6a3a81e4fa7423806d653c28", 0, true},
			{44834405, "0x25fe1febcaf39a3f5389129d304aee7b50735e85eab051b1bc46002b155803c7", 0, false},
			{44834406, "0xc5fa7da752ed044cee0c159ce393863c04d92e0c9e178669d1761f0dc99e0ed4", 0, false},
			{44834407, "0x64c137be921d49386d1736b6962e915758bac864938822b13f7220e56b677ecf", 0, false},
			{44902806, "0x46ffb031d442c153d0268feac9b6ee59bce0f89052d3676e55602c425db30f93", 0, true},
			{44989206, "0x07e34520a1a5eeed10e2ea296f624658a1b2d17734bc7eac19e27fc2dacbfe50", 0, true},
			{45075606, "0xafca7e1a7ed978b4f33c5f00f234a534918cf3902f98a5c0fcf65429bb246b9b", 0, true},
		}
	}
	require.Equal(t, cfg.ChainID, id)
	for _, sample := range samples {
		t.Run(fmt.Sprint(sample.height), func(t *testing.T) {
			replayPenalty(t, client, cfg, sample)
		})
	}
}

func replayPenalty(t *testing.T, client *ethclient.Client, cfg *params.ChainConfig, s penaltyBlock) {
	ctx := t.Context()
	header := func(n int64) *types.Header {
		t.Helper()
		h, err := client.HeaderByNumber(ctx, big.NewInt(n))
		require.NoError(t, err)
		require.Equal(t, n, h.Number.Int64())
		return h
	}
	extra := func(h *types.Header) *types.IstanbulExtra {
		t.Helper()
		x, err := types.ExtractIstanbulExtra(h)
		require.NoError(t, err)
		return x
	}
	tag := hexutil.EncodeUint64(uint64(s.height))
	var raw hexutil.Bytes
	require.NoError(t, client.Client().CallContext(ctx, &raw, "debug_getRawBlock", tag))
	var b types.Block
	require.NoError(t, rlp.DecodeBytes(raw, &b))
	require.Equal(t, common.HexToHash(s.hash), b.Hash())
	require.Equal(t, b.TxHash(), types.DeriveSha(b.Transactions(), trie.NewStackTrie(nil)))
	parent, grand, genesis := header(s.height-1), header(s.height-2), header(0)
	require.Equal(t, parent.Hash(), b.ParentHash())
	require.Equal(t, grand.Hash(), parent.ParentHash)

	var data struct{ State, Codes []hexutil.Bytes }
	require.NoError(t, client.Client().CallContext(ctx, &data, "debug_executionWitness", tag))
	w, err := stateless.NewWitness(b.Header(), nil, false)
	require.NoError(t, err)
	w.Headers = []*types.Header{parent, grand, genesis}
	for _, node := range data.State {
		w.State[string(node)] = struct{}{}
	}
	for _, code := range data.Codes {
		w.AddCode(code)
	}
	disk := w.MakeHashDB()
	defer disk.Close()
	rawdb.WriteCanonicalHash(disk, genesis.Hash(), 0)
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	sb := New(cfg, key, nil, disk, client)
	chain, err := core.NewHeaderChain(disk, cfg, sb, nil)
	require.NoError(t, err)

	// Seed the grandparent snapshot. The backend must apply a rotation in the parent itself.
	epoch := extra(header((s.height - 2) / 300 * 300))
	require.NotEmpty(t, epoch.Validators)
	set := validator.NewSet(epoch.Validators, epoch.Signers, sb.config.ProposerPolicy)
	sb.recents.Add(grand.Hash(), newSnapshot(sb.config.Epoch, grand.Number.Uint64(), grand.Hash(), set))
	require.NoError(t, sb.Engine().VerifyHeader(chain, parent, nil, set))
	require.NoError(t, sb.VerifyHeader(chain, b.Header()))
	round := extra(parent).Round
	if cfg.IsBreakpointBravo(b.Number(), b.Time()) {
		cert := extra(b.Header()).ParentCommit
		require.NotNil(t, cert)
		round = cert.Round
	}
	require.Equal(t, s.round, round)

	tdb := triedb.NewDatabase(disk, triedb.HashDefaults)
	defer tdb.Close()
	db, err := state.New(parent.Root, state.NewDatabase(tdb, nil))
	require.NoError(t, err)
	res, err := core.NewStateProcessor(chain).Process(ctx, &b, db, nil, nil, vm.Config{}, nil)
	require.NoError(t, err)
	require.NoError(t, db.Error())
	require.NoError(t, core.NewBlockValidator(cfg, nil).ValidateState(&b, db, res, false))
	require.NoError(t, db.Error())
	var calls [][]byte
	for i, tx := range b.Transactions() {
		if tx.To() != nil && *tx.To() == contracts.ValidatorSlashAddr {
			require.Equal(t, types.ReceiptStatusSuccessful, res.Receipts[i].Status)
			calls = append(calls, tx.Data())
		}
	}
	switch {
	case s.mitigate:
		require.Equal(t, [][]byte{common.FromHex("0x8d02d4be")}, calls)
		// OIP-36: remove only mitigation and keep the signed council update at its original nonce.
		body := b.Body()
		i := len(body.Transactions) - 2
		require.Positive(t, i)
		require.Equal(t, contracts.ValidatorSlashAddr, *body.Transactions[i].To())
		require.Equal(t, contracts.ValidatorSetAddr, *body.Transactions[i+1].To())
		nonce := body.Transactions[i].Nonce()
		require.Equal(t, nonce+1, body.Transactions[i+1].Nonce())
		body.Transactions = slices.Delete(slices.Clone(body.Transactions), i, i+1)
		before, err := state.New(parent.Root, state.NewDatabase(tdb, nil))
		require.NoError(t, err)
		// Enter the processor directly so a transaction-root mismatch cannot mask finalization.
		_, err = core.NewStateProcessor(chain).Process(ctx, b.WithBody(*body), before, nil, nil, vm.Config{}, nil)
		require.NoError(t, before.Error())
		if cfg.IsBreakpointBravo(b.Number(), b.Time()) {
			require.ErrorContains(t, err, "block omits a required system tx")
			require.ErrorContains(t, err, fmt.Sprintf("nonce %d, to %s", nonce, contracts.ValidatorSlashAddr))
		} else {
			require.ErrorContains(t, err, "system tx mismatch")
			require.ErrorContains(t, err, fmt.Sprintf("nonce %d, to %s", nonce, contracts.ValidatorSetAddr))
			require.NotContains(t, err.Error(), "block omits a required system tx")
		}
	case s.round > 0:
		// The nonzero archived rounds precede Bravo and have no signer filter.
		require.Nil(t, extra(b.Header()).ParentCommit)
		vs := epoch.Validators
		byAddress := func(a, b common.Address) int { return bytes.Compare(a[:], b[:]) }
		slices.SortFunc(vs, byAddress)
		last := slices.Index(vs, grand.Coinbase)
		require.GreaterOrEqual(t, last, 0)
		var missed []common.Address
		for i := range int(round) {
			missed = append(missed, vs[(last+1+i)%len(vs)])
		}
		slices.SortFunc(missed, byAddress)
		want := breakpoint.NewValidatorSlash().PackSlashOffline(slices.Compact(missed))
		require.Equal(t, [][]byte{want}, calls)
	default:
		require.Empty(t, calls)
	}
}
