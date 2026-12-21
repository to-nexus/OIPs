// Overlay in go-cross v1.5.0 cmd/geth. All keys are public test fixtures.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/blskeystore"
	"github.com/ethereum/go-ethereum/accounts/keystore"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/bls"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
)

func TestOIP55_Registration(t *testing.T) {
	outDir := os.Getenv("OIP55_OUT")
	require.NotEmpty(t, outDir, "set OIP55_OUT to the Foundry output directory")
	password := filepath.Join(t.TempDir(), "password")
	require.NoError(t, os.WriteFile(password, []byte("fixture"), 0600))
	t.Setenv("GETH_NODEKEY", "")
	require.NoError(t, os.Unsetenv("GETH_NODEKEY"))
	addr := common.HexToAddress
	op := addr("0x1111111111111111111111111111111111111111")
	hub, vs, pool, admin := addr("1002"), addr("1001"), addr("2001"), addr("9000")
	getJSON := func(result any, args ...string) {
		t.Helper()
		app := runGeth(t, args...)
		output := app.Output()
		app.WaitExit()
		require.Zero(t, app.ExitStatus(), app.StderrText())
		require.NoError(t, json.Unmarshal(output, result))
	}
	keys := func(i int, chain string, operator common.Address) (node validatorAuthorization, signer blsProof) {
		t.Helper()
		nodekey := filepath.Join(t.TempDir(), "nodekey")
		require.NoError(t, os.WriteFile(nodekey, []byte(fmt.Sprintf("%064x", i)), 0600))
		getJSON(&node, "validator", "authorize", "--json", "--nodekey", nodekey, "--chain-id", chain, operator.Hex())
		key, err := bls.SecretKeyFromBytes(common.LeftPadBytes([]byte{byte(i)}, 32))
		require.NoError(t, err)
		keydir := t.TempDir()
		_, _, err = blskeystore.StoreKey(keydir, key, "fixture", keystore.LightScryptN, keystore.LightScryptP)
		require.NoError(t, err)
		getJSON(&signer, "bls", "pop", "--json", "--bls.keystore", keydir, "--password", password,
			"--chain-id", chain, operator.Hex(), hexutil.Encode(key.PublicKey().Marshal()))
		return
	}

	// The first pair matches the published registration vector.
	node, signer := keys(1, "31337", op)
	nextNode, nextSigner := keys(2, "31337", op)
	peerNode, peerSigner := keys(3, "31337", op)
	otherChainNode, otherChainSigner := keys(1, "31338", op)
	otherNode, otherSigner := keys(1, "31337", addr("2222"))
	require.Equal(t, hub, node.StakeHub)
	t.Log("validator", node.Validator.Hex(), "authorization", node.Authorization.String())
	t.Log("signer", signer.PublicKey.String(), "proof", signer.Proof.String())
	blsDigest := crypto.Keccak256Hash(op.Bytes(), signer.PublicKey, big.NewInt(31337).FillBytes(make([]byte, 32)))
	require.Equal(t, "0x061b47a0117b33aac3efd34c8871f785a82418696b53641d53e07a80c1ecca57", blsDigest.Hex())

	type artifact struct {
		ABI              abi.ABI
		Bytecode         struct{ Object hexutil.Bytes }
		DeployedBytecode struct{ Object hexutil.Bytes }
	}
	load := func(name string) artifact {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(outDir, name+".sol", name+".json"))
		require.NoError(t, err)
		var file artifact
		require.NoError(t, json.Unmarshal(data, &file))
		return file
	}
	proxy := load("ERC1967Proxy").DeployedBytecode.Object
	implementationSlot := common.HexToHash("0x360894a13ba1a3210667c828492db98dca3e2076cc3735a920a3ca505d382bbc")

	// Keep the same fork rules throughout each rotation sequence.
	for _, fork := range []struct {
		name    string
		ts, gas uint64
	}{
		{"Breakpoint", *params.ZoneZeroChainConfig.OsakaTime - 3*86400, 4500},
		{"Osaka", *params.ZoneZeroChainConfig.OsakaTime, 154000},
	} {
		for _, account := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/account=%v", fork.name, account), func(t *testing.T) {
				chain := *params.ZoneZeroChainConfig
				chain.ChainID = big.NewInt(31337)
				cfg := &runtime.Config{
					ChainConfig: &chain, Origin: admin, Coinbase: admin,
					BlockNumber: big.NewInt(1), Time: fork.ts, GasLimit: 15_000_000,
				}
				pre := vm.ActivePrecompiledContracts(chain.Rules(cfg.BlockNumber, true, cfg.Time))[addr("c0")]
				require.Equal(t, fork.gas, pre.RequiredGas(make([]byte, 176)))

				// Run each implementation constructor and point a test proxy at the result.
				abis := map[common.Address]abi.ABI{}
				install := func(target common.Address, name string) {
					t.Helper()
					file := load(name)
					_, impl, _, err := runtime.Create(file.Bytecode.Object, cfg)
					require.NoError(t, err, name)
					cfg.State.SetCode(target, proxy, tracing.CodeChangeUnspecified)
					cfg.State.SetState(target, implementationSlot, common.BytesToHash(impl.Bytes()))
					abis[target] = file.ABI
				}
				install(hub, "StakeHub")
				install(vs, "ValidatorSet")
				install(pool, "DelegationPool")
				alt := addr("6002")
				install(alt, "StakeHub")
				if account {
					install(op, "ValidatorAccount")
				}
				call := func(target common.Address, want, fn string, args ...any) []byte {
					t.Helper()
					data, err := abis[target].Pack(fn, args...)
					require.NoError(t, err, fn)
					out, _, err := runtime.Call(target, data, cfg)
					if want == "" {
						require.NoError(t, err, "%s %x", fn, out)
					} else {
						require.ErrorIs(t, err, vm.ErrExecutionReverted, fn)
						require.Equal(t, crypto.Keccak256([]byte(want + "()"))[:4], out, fn)
					}
					return out
				}
				checkKeys := func(validator common.Address, signer []byte) {
					t.Helper()
					data := call(hub, "", "getValidatorInfo", "node01")
					info, err := abis[hub].Unpack("getValidatorInfo", data)
					require.NoError(t, err)
					require.Equal(t, validator, info[0])
					require.Equal(t, signer, info[1])
				}
				call(hub, "", "initialize", pool, admin, []common.Address{}, []common.Address{}, [][]byte{}, []string{})
				call(vs, "", "initialize", admin, []common.Address{peerNode.Validator}, [][]byte{peerSigner.PublicKey})
				call(pool, "", "initialize", admin, hub, addr("2002"), addr("2003"), big.NewInt(100))
				call(hub, "", "setWhiteListManager", admin)
				call(hub, "", "addToWhiteList", op)
				digest := call(hub, "", "getValidatorAuthorizationDigest", op, node.Validator)
				require.NotEqual(t, digest, call(alt, "", "getValidatorAuthorizationDigest", op, node.Validator))
				require.Equal(t, "0x51ecc798ada3cf5ff895e8be00bf95a826f6cad093a8b23a5087405b29d50958", hexutil.Encode(digest))

				// A ValidatorAccount stakes before forwarding the nonpayable registration.
				source, target, manager := op, hub, op
				if account {
					source, target, manager = addr("3333"), op, addr("2222")
					call(op, "", "initialize", hub, admin, source, manager)
				}
				cfg.Origin = source
				stake := new(big.Int).Exp(big.NewInt(10), big.NewInt(24), nil)
				cfg.State.SetBalance(source, uint256.MustFromBig(stake), tracing.BalanceChangeUnspecified)
				cfg.Value = stake
				if account {
					call(op, "", "stake")
					cfg.Value = big.NewInt(0)
					cfg.Origin = manager
				}
				apply := func(want string, sig, proof []byte) {
					t.Helper()
					call(target, want, "applyValidator", node.Validator, sig, []byte(signer.PublicKey), proof, "node01")
				}
				apply("InvalidValidatorAuthorization", otherNode.Authorization, signer.Proof)
				apply("InvalidValidatorAuthorization", otherChainNode.Authorization, signer.Proof)
				apply("InvalidValidatorAuthorization", node.Authorization[:64], signer.Proof)
				wrongV := bytes.Clone(node.Authorization)
				wrongV[64] -= 27
				apply("InvalidValidatorAuthorization", wrongV, signer.Proof)
				apply("InvalidSignerProof", node.Authorization, otherSigner.Proof)
				apply("InvalidSignerProof", node.Authorization, otherChainSigner.Proof)
				apply("InvalidSignerProof", node.Authorization, signer.Proof[:95])
				call(target, "InvalidSignerAddress", "applyValidator", node.Validator,
					[]byte(node.Authorization), []byte(signer.PublicKey[:47]), []byte(signer.Proof), "node01")
				if !account {
					// A failed minimum-stake check must roll back the deposit.
					cfg.Value = new(big.Int).Sub(stake, big.NewInt(1))
					apply("NotEnoughAmount", node.Authorization, signer.Proof)
					cfg.Value = new(big.Int)
					require.Zero(t, new(big.Int).SetBytes(call(pool, "", "balanceOf", op)).Sign())
					require.Equal(t, stake, cfg.State.GetBalance(source).ToBig())
					cfg.Value = stake
				}
				apply("", node.Authorization, signer.Proof)
				cfg.Value = new(big.Int)
				require.Equal(t, stake, new(big.Int).SetBytes(call(pool, "", "balanceOf", op)))
				checkKeys(node.Validator, signer.PublicKey)

				// Rotate immediately, then exercise the shared cooldown and last-member guard.
				cfg.Origin = admin
				call(vs, "", "updateValidators", []common.Address{node.Validator, peerNode.Validator}, [][]byte{signer.PublicKey, peerSigner.PublicKey})
				cfg.Origin = manager
				require.Equal(t, op, common.BytesToAddress(call(hub, "", "validatorToOperator", node.Validator)))
				call(target, "InvalidValidatorAuthorization", "updateValidator", nextNode.Validator, []byte(node.Authorization))
				call(target, "", "updateValidator", nextNode.Validator, []byte(nextNode.Authorization))
				checkKeys(nextNode.Validator, signer.PublicKey)
				require.Equal(t, make([]byte, 32), call(vs, "", "isActiveValidator", node.Validator))
				cfg.Origin = admin
				cfg.BlockNumber = big.NewInt(2)
				call(vs, "", "updateValidators", []common.Address{nextNode.Validator}, [][]byte{signer.PublicKey})
				cfg.Origin = manager
				require.Equal(t, common.Hash{}, common.BytesToHash(call(hub, "", "isEligibleValidator", node.Validator)))
				require.Equal(t, common.HexToHash("01"), common.BytesToHash(call(hub, "", "isEligibleValidator", nextNode.Validator)))
				cfg.Time += 86_399
				call(target, "TooFrequentUpdate", "updateSigner", []byte(nextSigner.PublicKey), []byte(nextSigner.Proof))
				cfg.Time++
				call(target, "NotEnoughValidators", "updateSigner", []byte(nextSigner.PublicKey), []byte(nextSigner.Proof))
				cfg.Origin = admin
				cfg.BlockNumber = big.NewInt(3)
				call(vs, "", "updateValidators", []common.Address{nextNode.Validator, peerNode.Validator}, [][]byte{signer.PublicKey, peerSigner.PublicKey})
				cfg.Origin = manager
				call(target, "", "updateSigner", []byte(nextSigner.PublicKey), []byte(nextSigner.Proof))
				require.Equal(t, common.Hash{}, common.BytesToHash(call(vs, "", "isActiveValidator", nextNode.Validator)))
				checkKeys(nextNode.Validator, nextSigner.PublicKey)

				// Both current and retired keys remain reserved.
				for _, v := range []common.Address{node.Validator, nextNode.Validator} {
					require.Equal(t, op, common.BytesToAddress(call(hub, "", "validatorToOperator", v)))
				}
				for _, s := range [][]byte{signer.PublicKey, nextSigner.PublicKey} {
					require.Equal(t, op, common.BytesToAddress(call(hub, "", "signerToOperator", s)))
				}
				cfg.Time += 86_400
				call(target, "DuplicateValidatorAddress", "updateValidator", node.Validator, []byte(node.Authorization))
				call(target, "DuplicateSignerAddress", "updateSigner", []byte(signer.PublicKey), []byte(signer.Proof))
			})
		}
	}
}
