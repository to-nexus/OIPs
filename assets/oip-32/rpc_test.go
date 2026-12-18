package ethapi

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto/kzg4844"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/require"
)

type oip32Backend struct {
	*backendMock
	manager *accounts.Manager
}

// AccountManager supplies an unlocked local test signer.
func (b oip32Backend) AccountManager() *accounts.Manager { return b.manager }

func TestOIP32_SidecarVersions(t *testing.T) {
	manager, account := newTestAccountManager(t)
	defer manager.Close()
	b := oip32Backend{newBackendMock(), manager}
	b.config = params.ZoneZeroChainConfig
	b.current.ExcessBlobGas = new(uint64)
	api := NewTransactionAPI(b, nil, "")
	gas := hexutil.Uint64(params.TxGas)
	args := TransactionArgs{
		From: &account.Address, To: &common.Address{}, Gas: &gas, Nonce: new(hexutil.Uint64),
		MaxFeePerGas: (*hexutil.Big)(big.NewInt(params.GWei)), MaxPriorityFeePerGas: (*hexutil.Big)(big.NewInt(1)),
		BlobFeeCap: (*hexutil.Big)(big.NewInt(1)), Blobs: []kzg4844.Blob{{}},
	}
	for _, tc := range []struct {
		name          string
		timestamp     uint64
		signedVersion byte
	}{
		{"prague", *b.config.PragueTime, types.BlobSidecarVersion0},
		{"osaka", *b.config.OsakaTime, types.BlobSidecarVersion1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b.current.Time = tc.timestamp
			filled, err := api.FillTransaction(t.Context(), args)
			require.NoError(t, err)
			require.Equal(t, types.BlobSidecarVersion0, filled.Tx.BlobTxSidecar().Version)
			require.Len(t, filled.Tx.BlobTxSidecar().Proofs, 1)
			signed, err := api.SignTransaction(t.Context(), args)
			require.NoError(t, err)
			require.Equal(t, tc.signedVersion, signed.Tx.BlobTxSidecar().Version)
			require.Equal(t, filled.Tx.BlobHashes(), signed.Tx.BlobHashes())
			many := args
			many.Blobs = nil
			many.BlobHashes = make([]common.Hash, 7)
			_, err = api.FillTransaction(t.Context(), many)
			require.ErrorContains(t, err, "too many blobs in transaction")
		})
	}
}
