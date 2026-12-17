// Run in the go-cross revision for each network as described in verification.md.
package engine

import (
	"context"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/validator"
	"github.com/ethereum/go-ethereum/contracts"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/require"
)

func TestOIP22_Archive(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	client, err := ethclient.DialContext(ctx, os.Getenv("OIP22_RPC"))
	require.NoError(t, err)
	defer client.Close()
	id, err := client.ChainID(ctx)
	require.NoError(t, err)
	cfg := params.CrossChainConfig
	boundary, rollover := int64(34808967), int64(34884567)
	if id.Cmp(params.ZoneZeroChainConfig.ChainID) == 0 {
		cfg = params.ZoneZeroChainConfig
		boundary, rollover = 29365581, 29441180
	}
	require.Equal(t, cfg.ChainID, id)
	e := NewEngine(istanbul.NewConfig(cfg), common.Address{}, nil, nil, nil, nil, client)
	chain := &mockChainHeaderReader{config: cfg, headers: make(map[common.Hash]*types.Header)}
	header := func(n int64) *types.Header {
		t.Helper()
		h, err := client.HeaderByNumber(ctx, big.NewInt(n))
		require.NoError(t, err)
		chain.headers[h.Hash()] = h
		return h
	}
	block := func(n int64) *types.Block {
		t.Helper()
		b, err := client.BlockByNumber(ctx, big.NewInt(n))
		require.NoError(t, err)
		require.Equal(t, header(n-1).Hash(), b.ParentHash())
		return b
	}

	// Execute only the four archived initializers on the embedded runtimes.
	b := block(boundary)
	require.Equal(t, *cfg.BreakpointTime, b.Time())
	require.False(t, cfg.IsIstanbulPoSA(b.Number(), b.Time()))
	s, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(b.Transactions()), 4)
	calls := []*types.Transaction(b.Transactions()[len(b.Transactions())-4:])
	var receipts types.Receipts
	require.NoError(t, e.Finalize(chain, b.Header(), s, b.Body(), &[]*types.Transaction{}, &receipts, &calls, new(uint64), nil))
	require.Empty(t, calls)
	require.Len(t, receipts, 4)
	for _, addr := range []common.Address{contracts.ValidatorSetAddr, contracts.StakeHubAddr} {
		code, err := client.CodeAt(ctx, addr, b.Number())
		require.NoError(t, err)
		require.Equal(t, code, s.GetCode(addr))
	}

	// The first rollover was outside an epoch. Recompute its call from the
	// actual parent StakeHub and execute it against the initialized ValidatorSet.
	d := block(rollover)
	require.True(t, e.cfg.OnNewCouncilPeriod(chain.headers[d.ParentHash()].Time, d.Time()))
	require.False(t, e.cfg.OnNewValidatorEpoch(d.NumberU64()))
	require.NotEmpty(t, d.Transactions())
	update := d.Transactions()[len(d.Transactions())-1]
	require.Equal(t, contracts.ValidatorSetAddr, *update.To())
	sender, err := types.Sender(types.LatestSignerForChainID(id), update)
	require.NoError(t, err)
	require.Equal(t, d.Coinbase(), sender)
	s.SetNonce(d.Coinbase(), update.Nonce(), tracing.NonceChangeUnspecified)
	calls = []*types.Transaction{update}
	var result []*types.Receipt
	cx := &chainContext{Chain: chain}
	require.NoError(t, e.updateValidatorSet(d.Header(), s, cx, &[]*types.Transaction{}, &result, &calls, new(uint64), nil))
	require.Empty(t, calls)
	require.Len(t, result, 1)
	require.Equal(t, types.ReceiptStatusSuccessful, result[0].Status)
	actual, err := client.TransactionReceipt(ctx, update.Hash())
	require.NoError(t, err)
	require.Equal(t, d.Hash(), actual.BlockHash)
	require.Equal(t, result[0].Status, actual.Status)

	var initial types.IstanbulExtra
	for _, v := range cfg.Istanbul.PoSA.Validators {
		initial.Validators = append(initial.Validators, v.Validator)
		initial.Signers = append(initial.Signers, types.BytesToBLSPublicKey(v.Signer))
	}
	first, after := (boundary/300+1)*300, (rollover/300+1)*300
	for _, n := range []int64{boundary + 1, first, first + 1, rollover, after, after + 1} {
		parent, h := header(n-1), header(n)
		require.Equal(t, parent.Hash(), h.ParentHash)
		require.True(t, cfg.IsIstanbulPoSA(h.Number, h.Time))
		// A published list becomes authoritative in the following block.
		authority := &initial
		if epoch := (n - 1) / 300 * 300; epoch > boundary {
			authority, err = types.ExtractIstanbulExtra(header(epoch))
			require.NoError(t, err)
		}
		current := validator.NewSet(authority.Validators, authority.Signers, e.cfg.ProposerPolicy)
		require.NoError(t, e.verifyCommittedSeals(chain, h, nil, current), "block %d", n)
		extra, err := types.ExtractIstanbulExtra(h)
		require.NoError(t, err)
		applies, err := e.prepareValidators(chain, h, current)
		require.NoError(t, err)
		if n%300 != 0 {
			require.Empty(t, applies)
			require.Empty(t, extra.Validators)
			require.Empty(t, extra.Signers)
			continue
		}
		var want types.IstanbulExtra
		for _, apply := range applies {
			require.NoError(t, apply(&want))
		}
		require.Len(t, want.Validators, len(cfg.Istanbul.PoSA.Validators))
		require.Equal(t, want.Validators, extra.Validators)
		require.Equal(t, want.Signers, extra.Signers)
		t.Logf("epoch %d: %d pairs", n, len(extra.Validators))
	}
}
