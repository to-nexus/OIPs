// Run as a go-cross v1.5.0 overlay as described in verification.md.
package contracts

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/contracts/predeploy"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/stretchr/testify/require"
)

func TestOIP21_Registry(t *testing.T) {
	cfg := *params.CrossChainConfig
	at := *cfg.BreakpointTime
	db, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	require.NoError(t, err)
	h := &types.Header{Number: big.NewInt(34808967), Time: at - 1}
	require.False(t, TryUpdateSystemContract(&cfg, h, at-2, db, false))
	require.Empty(t, InitSystemContract(&cfg, h, at-2))

	h.Time = at
	for _, ist := range []*params.IstanbulConfig{nil, {}} {
		disabled := cfg
		disabled.Istanbul = ist
		s := db.Copy()
		require.True(t, TryUpdateSystemContract(&disabled, h, at-1, s, false))
		require.Equal(t, params.HistoryStorageCode, s.GetCode(params.HistoryStorageAddress))
		require.False(t, s.Exist(CrossExAddr))
		require.False(t, s.Exist(StakeHubAddr))
		require.Empty(t, InitSystemContract(&disabled, h, at-1))
	}
	slot, value := common.HexToHash("0x1234"), common.HexToHash("0x99")
	db.SetState(StakeHubAddr, slot, value)
	db.SetState(StakeHubAddr, ProxyImplSlot, value)
	require.True(t, TryUpdateSystemContract(&cfg, h, at-1, db, false))
	require.Len(t, InitSystemContract(&cfg, h, at-1), 4)
	require.Equal(t, value, db.GetState(StakeHubAddr, slot))
	require.Equal(t, common.BytesToHash(StakeHubImplAddr.Bytes()), db.GetState(StakeHubAddr, ProxyImplSlot))
	h.Time++
	require.False(t, TryUpdateSystemContract(&cfg, h, at, db, false))
	require.Empty(t, InitSystemContract(&cfg, h, at))

	first := &types.Header{Number: big.NewInt(1), Time: 1}
	require.False(t, TryUpdateSystemContract(params.CrossTestChainConfig, first, 0, db, false))
	require.Empty(t, InitSystemContract(params.CrossTestChainConfig, first, 0))
}

func TestOIP21_ZoneZeroAlpha(t *testing.T) {
	cfg := params.ZoneZeroChainConfig
	h := &types.Header{Number: big.NewInt(31791033), Time: 1781240400}
	db, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	require.NoError(t, err)
	admin := common.HexToHash("0x1b1154b25435bb1de06c6fc8ca8df79050ca33c1")
	adminSlot := common.HexToHash("0x86f0e39a3c4d21deb4b9249c3b1ec8d10355c59608a22092a826f5aa57331300")
	stakeImpl := common.HexToHash("0xca57ede3fe182a2706ed963e377f6daa7000a002")
	db.SetState(StakeHubAddr, ProxyImplSlot, stakeImpl)
	db.SetState(ValidatorSlashAddr, common.HexToHash("0x4"), common.HexToHash("0x32"))
	require.True(t, TryUpdateSystemContract(cfg, h, h.Time-1, db, false))
	require.Empty(t, InitSystemContract(cfg, h, h.Time-1))
	for proxy, impl := range map[common.Address]common.Address{
		ValidatorSetAddr: ValidatorSetImplAddr, ValidatorSlashAddr: ValidatorSlashImplAddr,
	} {
		require.Equal(t, common.FromHex(predeploy.ERC1967ProxyCode), db.GetCode(proxy))
		require.Equal(t, common.BytesToHash(impl.Bytes()), db.GetState(proxy, ProxyImplSlot))
		require.Equal(t, InitializersDisabled, db.GetState(impl, InitializableSlot))
		require.Equal(t, admin, db.GetState(proxy, adminSlot))
	}
	require.Equal(t, common.HexToHash("0x4"), db.GetState(ValidatorSlashAddr, common.HexToHash("0x4")))
	require.Equal(t, common.HexToHash("0x32"), db.GetState(ValidatorSlashAddr, common.HexToHash("0x5")))
	require.Equal(t, stakeImpl, db.GetState(StakeHubAddr, ProxyImplSlot))
}
