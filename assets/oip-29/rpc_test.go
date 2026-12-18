// Run in go-cross v1.5.0 with the overlay in verification.md.
package ethapi

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
)

func TestOIP29_RPC(t *testing.T) {
	cfg := *params.MergedTestChainConfig
	cfg.ChainID = params.CrossChainConfig.ChainID
	cfg.OsakaTime = nil
	target := common.HexToAddress("0x29029")
	// Return ADDRESS, EXTCODESIZE(ADDRESS) and CODESIZE.
	code := common.FromHex("0x305f52303b6020523860405260605ff3")
	genesis := &core.Genesis{
		Config: &cfg, Difficulty: common.Big0,
		Alloc: types.GenesisAlloc{target: {Code: code}},
	}
	before := cfg
	before.PragueTime = nil
	pre := newTestBackend(t, 0, &core.Genesis{Config: &before, Difficulty: common.Big0}, beacon.New(ethash.NewFaker()), nil)
	b := newTestBackend(t, 0, genesis, beacon.New(ethash.NewFaker()), nil)
	chain := NewBlockChainAPI(b)
	wallet := NewTransactionAPI(b, nil, "")
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	authority := crypto.PubkeyToAddress(key.PublicKey)
	auth, err := types.SignSetCode(key, types.SetCodeAuthorization{
		ChainID: *uint256.MustFromBig(cfg.ChainID), Address: target,
	})
	require.NoError(t, err)
	args := TransactionArgs{
		From: &b.acc.Address, To: &authority, Nonce: new(hexutil.Uint64),
		MaxFeePerGas: (*hexutil.Big)(big.NewInt(2 * params.GWei)), MaxPriorityFeePerGas: (*hexutil.Big)(big.NewInt(1)),
		AuthorizationList: []types.SetCodeAuthorization{auth},
	}
	_, err = NewBlockChainAPI(pre).Call(t.Context(), args, nil, nil, nil)
	require.ErrorIs(t, err, core.ErrTxTypeNotSupported)
	out, err := chain.Call(t.Context(), args, nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, out, 96)
	require.Equal(t, authority, common.BytesToAddress(out[:32]))
	require.Equal(t, int64(23), new(big.Int).SetBytes(out[32:64]).Int64())
	require.Equal(t, int64(len(code)), new(big.Int).SetBytes(out[64:]).Int64())

	gas, err := chain.EstimateGas(t.Context(), args, nil, nil, nil)
	require.NoError(t, err)
	require.GreaterOrEqual(t, uint64(gas), uint64(46137))
	filled, err := wallet.FillTransaction(t.Context(), args)
	require.NoError(t, err)
	require.Equal(t, uint64(gas), filled.Tx.Gas())
	require.Equal(t, byte(types.SetCodeTxType), filled.Raw[0])
	args.Gas = &gas
	signed, err := wallet.SignTransaction(t.Context(), args)
	require.NoError(t, err)
	var decoded types.Transaction
	require.NoError(t, decoded.UnmarshalBinary(signed.Raw))
	require.Equal(t, byte(types.SetCodeTxType), decoded.Type())
	require.Equal(t, args.AuthorizationList, decoded.SetCodeAuthorizations())
	require.Nil(t, decoded.FeePayer())
	sender, err := types.Sender(types.NewPragueSigner(cfg.ChainID), &decoded)
	require.NoError(t, err)
	require.Equal(t, b.acc.Address, sender)
	require.Equal(t, []common.Address{authority}, decoded.SetCodeAuthorities())

	invalid := args
	invalid.AuthorizationList = []types.SetCodeAuthorization{}
	_, err = chain.Call(t.Context(), invalid, nil, nil, nil)
	require.ErrorIs(t, err, core.ErrEmptyAuthList)
	// Supplying gas bypasses estimation during construction.
	filled, err = wallet.FillTransaction(t.Context(), invalid)
	require.NoError(t, err)
	require.Equal(t, byte(types.SetCodeTxType), filled.Tx.Type())
	require.Empty(t, filled.Tx.SetCodeAuthorizations())
	invalid = args
	invalid.To = nil
	invalid.Input = &hexutil.Bytes{0}
	_, err = wallet.FillTransaction(t.Context(), invalid)
	require.ErrorContains(t, err, "authorizationList provided for contract creation")
	invalid = args
	auth.V = 27
	invalid.AuthorizationList = []types.SetCodeAuthorization{auth}
	_, err = wallet.FillTransaction(t.Context(), invalid)
	require.ErrorIs(t, err, types.ErrInvalidYParity)
}
