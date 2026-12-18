// Run in go-cross v1.5.0 with the overlay in verification.md.
package backend

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/validator"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/stretchr/testify/require"
)

type headerChain struct {
	beaconTestChainReader
	headers map[common.Hash]*types.Header
}

func (c headerChain) GetHeader(hash common.Hash, number uint64) *types.Header {
	if h := c.headers[hash]; h != nil && h.Number.Uint64() == number {
		return h
	}
	return nil
}

func TestOIP23_Archive(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("OIP23_HEADERS"))
	require.NoError(t, err)
	var batch []struct {
		ID     int
		Result json.RawMessage
	}
	require.NoError(t, json.Unmarshal(raw, &batch))
	var id hexutil.Uint64
	headers := make(map[int64]*types.Header)
	for _, result := range batch {
		if result.ID == 0 {
			require.NoError(t, json.Unmarshal(result.Result, &id))
			continue
		}
		var h types.Header
		var meta struct{ Hash common.Hash }
		require.NoError(t, json.Unmarshal(result.Result, &h))
		require.NoError(t, json.Unmarshal(result.Result, &meta))
		require.Equal(t, meta.Hash, h.Hash())
		headers[h.Number.Int64()] = &h
	}
	cfg := params.CrossChainConfig
	fork, rotation := int64(34808967), int64(35575800)
	if uint64(id) == params.ZoneZeroChainConfig.ChainID.Uint64() {
		cfg = params.ZoneZeroChainConfig
		fork, rotation = 29365581, 31168500
	}
	require.Equal(t, cfg.ChainID.Uint64(), uint64(id))
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	db := rawdb.NewMemoryDatabase()
	defer db.Close()
	sb := New(cfg, key, nil, db, nil)
	chain := headerChain{beaconTestChainReader{config: cfg}, make(map[common.Hash]*types.Header)}
	get := func(n int64) *types.Header {
		t.Helper()
		h := headers[n]
		require.NotNil(t, h, "missing header %d", n)
		chain.headers[h.Hash()] = h
		return h
	}
	// Seed the snapshot at the parent and let the backend apply each transition.
	check := func(n, source int64) {
		t.Helper()
		pairs, err := types.ExtractIstanbulExtra(get(source))
		require.NoError(t, err)
		require.NotEmpty(t, pairs.Validators)
		old := validator.NewSet(pairs.Validators, pairs.Signers, sb.config.ProposerPolicy)
		parent, h, child := get(n-1), get(n), get(n+1)
		require.Equal(t, parent.Hash(), h.ParentHash)
		require.Equal(t, h.Hash(), child.ParentHash)
		sb.recents.Add(parent.Hash(), newSnapshot(sb.config.Epoch, parent.Number.Uint64(), parent.Hash(), old))
		if cfg.IsBreakpointBravo(h.Number, h.Time) {
			grand := get(n - 2)
			require.Equal(t, grand.Hash(), parent.ParentHash)
			sb.recents.Add(grand.Hash(), newSnapshot(sb.config.Epoch, grand.Number.Uint64(), grand.Hash(), old))
			require.NoError(t, sb.VerifyHeader(chain, parent))
			require.Equal(t, *cfg.BreakpointBravoTime, h.Time)
			require.False(t, cfg.IsBreakpointBravo(parent.Number, parent.Time))
		}
		require.NoError(t, sb.VerifyHeader(chain, h), "header %d", n)
		require.NoError(t, sb.VerifyHeader(chain, child), "child %d", n+1)
		next, err := sb.snapshot(chain, uint64(n), h.Hash(), nil)
		require.NoError(t, err)
		if n == fork {
			require.Equal(t, *cfg.BreakpointTime, h.Time)
			require.False(t, cfg.IsIstanbulPoSA(h.Number, h.Time))
			require.True(t, cfg.IsIstanbulPoSA(child.Number, child.Time))
			// Omitting the empty key list still yields a valid seven-field header.
			var fields []rlp.RawValue
			require.NoError(t, rlp.DecodeBytes(child.Extra, &fields))
			require.Len(t, fields, 8)
			short := types.CopyHeader(child)
			short.Extra, err = rlp.EncodeToBytes(fields[:7])
			require.NoError(t, err)
			require.Equal(t, child.Hash(), short.Hash())
			require.NoError(t, sb.VerifyHeader(chain, short))
		} else {
			checkAggregate(t, h, old)
			if n == rotation {
				require.Error(t, sb.Engine().VerifyHeader(chain, h, nil, next.ValSet))
				require.Error(t, sb.Engine().VerifyHeader(chain, child, nil, old))
				require.False(t, validAggregate(t, h, next.ValSet))
				require.False(t, validAggregate(t, child, old))
			} else {
				// Check the certificate rule separately from the child's own signature.
				var fields []rlp.RawValue
				require.NoError(t, rlp.DecodeBytes(h.Extra, &fields))
				require.Len(t, fields, 9)
				for _, count := range []int{7, 8} {
					short := types.CopyHeader(h)
					short.Extra, err = rlp.EncodeToBytes(fields[:count])
					require.NoError(t, err)
					require.ErrorIs(t, sb.Engine().VerifyParentCommit(chain, short, parent, old), istanbul.ErrInvalidParentCommit)
				}
			}
		}
		checkAggregate(t, child, next.ValSet)
	}
	check(fork, fork-1)
	check(rotation, rotation-300)
	if cfg == params.ZoneZeroChainConfig {
		check(44834406, 44834400)
	}
}
