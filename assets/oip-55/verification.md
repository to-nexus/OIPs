# OIP-55 Implementation Verification

These checks support [OIP-55](../../OIPs/oip-55.md) and were performed on 2026-12-17.
References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require repository access.

## Source Revisions

| Source | Behavior checked |
| --- | --- |
| [go-cross v1.5.0 installation registry](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go) and [addresses](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/const.go) | The Breakpoint entry records StakeHub revision `5cbc608` and the proxy address `0x1002`. |
| [StakeHub at 5cbc608](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol) and [v2.0.10](https://github.com/to-nexus/cross-contracts/blob/37c49824b3e990344fe8bb83b23d153e934c851c/src/StakeHub.sol) | The earlier registration and address update signatures omit `authorization`. |
| [v2.0.11](https://github.com/to-nexus/cross-contracts/blob/f5fddd0a87dd24405ccfd660df704c858a9c0604/src/StakeHub.sol) and [v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol) | Both revisions require the consensus address signature and expose `getValidatorAuthorizationDigest`. |
| [ValidatorAccount](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/utils/ValidatorAccount.sol), [DelegationPool](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/DelegationPool.sol) and [ValidatorSet](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ValidatorSet.sol) | Manager forwarding, stake credited to the operator and deactivation on rotation. |
| [Node-key command](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/cmd/geth/validatorcmd.go) and [BLS command](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/cmd/geth/blscmd.go) | Domain, signature encoding, chain selection, packed BLS digest and JSON fields. |
| [Precompile implementation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go) and [gas constants](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/protocol_params.go) | The 176-byte single-key call at `0xc0` costs 4,500 gas under Breakpoint and 154,000 under Osaka in v1.5.0. These amounts exclude the surrounding contract execution. |

## Release Tests

Run the first command in go-cross v1.5.0 and the second in cross-contracts v2.0.12 with its locked dependencies available.

```sh
go test -mod=readonly -count=1 ./cmd/geth ./core/vm \
  -run '^(TestValidator_Authorize|TestBLS_GenerateProof|TestPrecompiledBLSSignatureVerification|TestPrecompiledBLSSignatureVerificationOsaka)$'
```

```sh
forge test --offline --match-contract '^(StakeHubTest|ValidatorAccountTest)$' \
  --match-test '^test_(applyValidator|updateValidator[(_]|updateSigner|getValidatorAuthorizationDigest|initialize_withInitialValidators)'
```

All four Go tests passed with Go 1.27.1 on darwin/arm64.
They exercise [validator authorization](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/cmd/geth/validatorcmd_test.go), [BLS proof generation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/cmd/geth/blscmd_test.go) and [both precompile schedules](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts_test.go).

All 12 selected [StakeHub tests](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/StakeHub.t.sol) and two [ValidatorAccount tests](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/ValidatorAccount.t.sol) passed with Foundry 1.9.0 and Solidity 0.8.30.
These suites use a stand-in at `0xc0` that accepts every proof.
They cover contract checks and forwarding, so BLS validation was exercised separately below.

## Local EVM Integration

A temporary Go test used [go-cross EVM runtime calls](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/runtime/runtime.go) and the compiled v2.0.12 contracts.
It generated the [published vector](../../OIPs/oip-55.md#test-cases) with `geth validator authorize --json` and `geth bls pop --json` using public fixture keys.
StakeHub returned the expected EIP-712 digest and the client produced the listed authorization, public key and proof.
Independent calculations with `cast abi-encode` and `cast keccak` reproduced the EIP-712 and packed BLS digests.
The function selectors in the proposal matched `cast sig` and the four current selectors matched the compiled StakeHub ABI.

The test installed ERC-1967 proxies for StakeHub at `0x1002`, ValidatorSet at `0x1001` and DelegationPool at `0x2001` on chain ID 31337.
It whitelisted the fixture operator, initialized a synthetic validator set and used `10^24` wei of stake.
The test ran each path with both the Breakpoint and Osaka precompile maps, using the real `0xc0` verifier.

| Caller path | Stake source | Result on both maps |
| --- | --- | --- |
| Operator wallet | Value attached to `applyValidator` | Registration and both rotations passed. |
| ValidatorAccount at the fixture operator address | Staking manager called `stake` before the validator manager called `applyValidator` | Registration and both rotations passed using proofs for the account proxy. |

The following checks passed in all four runs.

- Changing the StakeHub proxy changed the authorization digest.
- Signing either proof for the wrong operator or chain caused the corresponding check to revert.
- StakeHub rejected a 64-byte authorization, a recovery byte of zero, a 47-byte BLS key and a 95-byte proof.
- An address update rejected the old authorization and accepted one from the new node key.
  The old address became inactive in ValidatorSet and failed `StakeHub.isEligibleValidator` while the replacement passed.
- A signer update 86,399 seconds later reverted with `TooFrequentUpdate`.
  At 86,400 seconds it reverted with `NotEnoughValidators` when the current validator was the only active member.
  With a second active member it succeeded at the same timestamp and deactivated the current address.
- The old and new address and signer mappings still pointed to the operator.
  Reusing either old key failed the duplicate check.

## Validator Lifecycle Checks on 2026-12-17

The [OIP-56 release tests](../oip-56/verification.md#release-tests) include `test_suspendByValidator_oldValidatorAddress` and `test_suspend_rotatedAddressHasNoPowerDuringMaintenance` in the [StakeHub suite](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/StakeHub.t.sol).
The old address could no longer request maintenance and the new address had zero election power until the operator cleared the suspension.

## Delegation Pool Checks on 2026-12-17

The [v2.0.12 registration path](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol) calls `delegationPool.deposit` for positive attached value before checking `balanceOf(operator)`.
The [OIP-57 release checks](../oip-57/verification.md#release-tests) included `test_applyValidator` in the StakeHub suite.

## Validator Suspension RPC Checks on 2026-12-17

The [OIP-58 release tests](../oip-58/verification.md#release-tests) recovered the node address from the signed suspension transaction.
In cross-contracts v2.0.12, `test_suspendByValidator_oldValidatorAddress` confirmed that StakeHub rejects the previous validator address after rotation.

## Verification Limits

The integration harness ran in a temporary source export and used synthetic state with explicit ValidatorSet updates.
It exercised contract calls without producing blocks, replaying council elections, testing peer connections or inspecting deployed proxies.
The two release test commands above run the upstream suites only.
