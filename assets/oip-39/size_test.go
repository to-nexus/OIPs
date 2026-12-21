// Overlay in go-cross v1.5.0 core.
package core_test

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/istanbul/backend"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/ethereum/go-ethereum/trie"
	"github.com/stretchr/testify/require"
)

func TestOIP39_BlockSize(t *testing.T) {
	const limit = 8_388_608
	for _, genesis := range []*core.Genesis{core.DefaultZoneZeroGenesisBlock(), core.DefaultCrossGenesisBlock()} {
		t.Run(genesis.Config.ChainID.String(), func(t *testing.T) {
			key, err := crypto.GenerateKey()
			require.NoError(t, err)
			db := rawdb.NewMemoryDatabase()
			defer db.Close()
			engine := backend.New(genesis.Config, key, nil, db, nil)
			chain, err := core.NewBlockChain(db, genesis, engine, nil)
			require.NoError(t, err)
			defer chain.Stop()
			validator := core.NewBlockValidator(genesis.Config, chain)
			at := *genesis.Config.OsakaTime
			// Size the whole encoding with a single padding transaction. Only the body is validated.
			block := func(n int, ts uint64) *types.Block {
				h := &types.Header{Number: big.NewInt(1), ParentHash: chain.Genesis().Hash(), Time: ts}
				tx := types.NewTransaction(0, common.Address{}, new(big.Int), 0, new(big.Int), make([]byte, n))
				body := &types.Body{Transactions: types.Transactions{tx}, Withdrawals: types.Withdrawals{}}
				return types.NewBlock(h, body, nil, trie.NewStackTrie(nil))
			}
			overhead := int(block(limit, at).Size()) - limit
			for _, ts := range []uint64{at - 1, at} {
				for _, size := range []int{limit - 1, limit, limit + 1} {
					b := block(size-overhead, ts)
					raw, err := rlp.EncodeToBytes(b)
					require.NoError(t, err)
					require.Len(t, raw, size)
					if ts == at && size > limit {
						require.ErrorIs(t, validator.ValidateBody(b), core.ErrBlockOversized)
					} else {
						require.NoError(t, validator.ValidateBody(b))
					}
				}
			}
		})
	}
}
