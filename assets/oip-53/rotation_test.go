// Overlay in the go-cross v1.5.0 Istanbul backend.
package backend

import (
	"context"
	"math/big"
	"testing"

	ethereum "github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/engine"
	"github.com/ethereum/go-ethereum/consensus/misc/eip1559"
	"github.com/ethereum/go-ethereum/contracts"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/bls"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/stretchr/testify/require"
)

type oip53Contracts struct {
	bind.ContractBackend
	chain *core.BlockChain
}

// CallContract reads the genesis ValidatorSet contract at the requested parent.
func (c *oip53Contracts) CallContract(_ context.Context, msg ethereum.CallMsg, number *big.Int) ([]byte, error) {
	h := c.chain.GetHeaderByNumber(number.Uint64())
	state, err := c.chain.StateAt(h.Root, h.Number, h.Time)
	if err != nil {
		return nil, err
	}
	evm := vm.NewEVM(core.NewEVMBlockContext(h, c.chain, &h.Coinbase), state, c.chain.Config(), vm.Config{})
	defer evm.Release()
	out, _, err := evm.StaticCall(msg.From, *msg.To, msg.Data, vm.NewGasBudget(h.GasLimit, 0))
	return out, err
}

func TestOIP53_Rotation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		bravo uint64
	}{
		{"Bravo at epoch", 2},
		{"Bravo after epoch", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testBravoRotation(t, tc.bravo)
		})
	}
}

func testBravoRotation(t *testing.T, bravo uint64) {
	key, err := crypto.ToECDSA(common.BigToHash(common.Big1).Bytes())
	require.NoError(t, err)
	author := crypto.PubkeyToAddress(key.PublicKey)
	departing := common.HexToAddress("0x2222")
	var keys [3]bls.SecretKey
	for i := range keys {
		keys[i], err = bls.SecretKeyFromBytes(common.LeftPadBytes([]byte{byte(i + 1)}, 32))
		require.NoError(t, err)
	}
	posa := &params.PoSAConfig{
		Admin: author, CouncilPeriod: 86400, ValidatorEpochLength: 2,
		Validators: []params.PoSAValidator{{
			ID: "author", Operator: common.HexToAddress("0x1111"), Validator: author, Signer: keys[2].PublicKey().Marshal(),
		}},
	}
	cfg := *params.CrossTestChainConfig
	cfg.Istanbul = &params.IstanbulConfig{EpochLength: 30000, BlockPeriodSeconds: 1, PoSA: posa}
	encode := func(x *types.IstanbulExtra) []byte {
		t.Helper()
		raw, err := rlp.EncodeToBytes(x)
		require.NoError(t, err)
		return raw
	}
	genesis := &core.Genesis{
		Config: &cfg, Mixhash: types.IstanbulDigest, Difficulty: big.NewInt(1),
		GasLimit: 10_000_000, BaseFee: big.NewInt(params.InitialBaseFee),
		ExtraData: encode(&types.IstanbulExtra{VanityData: make([]byte, 32), Validators: []common.Address{departing, author}}),
	}
	// Seed the contract with the incoming key and the initial snapshot with the outgoing pair.
	require.NoError(t, core.MakeGenesis(genesis, core.GenesisContracts{Breakpoint: true}))
	cfg.BreakpointBravoTime, cfg.OsakaTime = &bravo, nil
	posa.Validators[0].Signer = keys[0].PublicKey().Marshal()
	posa.Validators = append(posa.Validators, params.PoSAValidator{
		ID: "departing", Operator: common.HexToAddress("0x3333"), Validator: departing, Signer: keys[1].PublicKey().Marshal(),
	})
	db := rawdb.NewMemoryDatabase()
	defer db.Close()
	reader := new(oip53Contracts)
	sb := New(&cfg, key, nil, db, reader)
	wrapper := beacon.New(sb)
	chain, err := core.NewBlockChain(db, genesis, wrapper, nil)
	require.NoError(t, err)
	defer chain.Stop()
	sb.chain, reader.chain = chain, chain

	seal := func(h *types.Header, round uint32, outgoing bool) *types.ParentCommit {
		t.Helper()
		msg := engine.PrepareCommittedSeal(h, round)
		if !outgoing {
			return &types.ParentCommit{Round: round, SignersBitset: []uint64{1}, CommittedSeal: keys[2].Sign(msg).Marshal()}
		}
		sig, err := bls.AggregateCompressedSignatures([][]byte{keys[0].Sign(msg).Marshal(), keys[1].Sign(msg).Marshal()})
		require.NoError(t, err)
		return &types.ParentCommit{Round: round, SignersBitset: []uint64{3}, CommittedSeal: sig.Marshal()}
	}
	parent := chain.Genesis().Header()
	for n := uint64(1); n <= 3; n++ {
		h := &types.Header{
			Number: new(big.Int).SetUint64(n), Time: n, ParentHash: parent.Hash(), Coinbase: author,
			GasLimit: parent.GasLimit, BaseFee: eip1559.CalcBaseFee(&cfg, parent), Difficulty: big.NewInt(1),
			BlobGasUsed: new(uint64), ExcessBlobGas: new(uint64), WithdrawalsHash: &types.EmptyWithdrawalsHash,
			ParentBeaconRoot: new(common.Hash), RequestsHash: &types.EmptyRequestsHash,
		}
		signer := keys[0]
		x := &types.IstanbulExtra{VanityData: make([]byte, 32)}
		if n == 2 {
			x.Validators = []common.Address{author}
			x.Signers = []types.BLSPublicKey{types.BytesToBLSPublicKey(keys[2].PublicKey().Marshal())}
		}
		if n == 3 {
			signer = keys[2]
		}
		if n >= bravo {
			// Round one forces verification even though the local parent was committed in round zero.
			x.ParentCommit = seal(parent, 1, true)
		}
		x.RandomReveal = signer.Sign(append(h.Number.Bytes(), cfg.ChainID.Bytes()...)).Marshal()
		seed := crypto.Keccak256Hash(x.RandomReveal)
		for j := range 16 {
			seed[j] ^= parent.MixDigest[16+j]
		}
		h.MixDigest = types.MakeIstanbulDigest(seed, n >= bravo)
		h.Extra = encode(x)
		state, err := chain.State()
		require.NoError(t, err)
		evm := vm.NewEVM(core.NewEVMBlockContext(h, chain, &author), state, &cfg, vm.Config{})
		core.PreExecution(t.Context(), h.ParentBeaconRoot, parent, &cfg, evm, h.Number, h.Time)
		evm.Release()
		block, _, err := wrapper.FinalizeAndAssemble(chain, h, state, &types.Body{Withdrawals: types.Withdrawals{}}, nil, nil)
		require.NoError(t, err)
		require.Len(t, block.Transactions(), 1)
		require.Equal(t, contracts.RewardHubAddr, *block.Transactions()[0].To())
		_, err = sb.Verify(block)
		require.NoError(t, err)
		commit := func(proposal *types.Block) *types.Block {
			t.Helper()
			header := proposal.Header()
			s := seal(header, 0, n <= 2)
			extra, err := types.ExtractIstanbulExtra(header)
			require.NoError(t, err)
			extra.SignersBitset, extra.CommittedSeal = s.SignersBitset, [][]byte{s.CommittedSeal}
			header.Extra = encode(extra)
			return proposal.WithSeal(header)
		}
		if n == 3 {
			wrongRound := *x.ParentCommit
			wrongRound.Round++
			for _, tc := range []struct {
				name string
				cert *types.ParentCommit
			}{
				{"missing", nil},
				{"incoming signer", seal(parent, 1, false)},
				{"wrong round", &wrongRound},
			} {
				changed := block.Header()
				extra := *x
				extra.ParentCommit = tc.cert
				changed.Extra = encode(&extra)
				proposal := block.WithSeal(changed)
				_, err := sb.Verify(proposal)
				require.ErrorIs(t, err, istanbul.ErrInvalidParentCommit, tc.name)
				// Re-sign the child so a stale child signature cannot mask the certificate error.
				require.ErrorIs(t, sb.VerifyHeader(chain, commit(proposal).Header()), istanbul.ErrInvalidParentCommit, tc.name)
			}
		}
		block = commit(block)
		_, err = chain.InsertChain(types.Blocks{block})
		require.NoError(t, err)
		require.Equal(t, block.Hash(), chain.CurrentBlock().Hash())
		receipts := chain.GetReceiptsByHash(block.Hash())
		require.Len(t, receipts, 1)
		require.Equal(t, types.ReceiptStatusSuccessful, receipts[0].Status)
		parent = block.Header()
	}
}
