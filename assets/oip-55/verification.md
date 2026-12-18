# OIP-55 Implementation Verification

Checks for [OIP-55](../../OIPs/oip-55.md) ran on 2026-12-17.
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
These suites check contract logic and forwarding with an always-accepting verifier at `0xc0`.
The EVM tests below verify the BLS proofs.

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

## Related Checks

The [OIP-24 archive checks](../oip-24/verification.md#signer-registration) confirmed BLS proofs in mined `applyValidator` registrations and simulated `updateSigner` calls.
Those implementations predate the ECDSA authorization in v2.0.11.

| Check | Observed result |
| --- | --- |
| [Registration deposit](../oip-57/verification.md#release-tests) | The [v2.0.12 path](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol) calls `delegationPool.deposit` for attached value before checking `balanceOf(operator)`. The suite included `test_applyValidator`. |
| [Rotation during maintenance](../oip-56/verification.md#release-tests) | In the [StakeHub suite](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/StakeHub.t.sol), `test_suspendByValidator_oldValidatorAddress` rejected the previous address. `test_suspend_rotatedAddressHasNoPowerDuringMaintenance` confirmed zero power for the replacement until the operator cleared maintenance. |
| [Peer eligibility after rotation](../oip-28/verification.md#address-rotation) | The previous address passed the direct StakeHub query in v2.0.8 and failed it in v2.0.10 and `2b51dea`. |
| [Suspension RPC](../oip-58/verification.md#release-tests) | The node address matched the sender recovered from the signed suspension transaction. |

## Verification Limits

The release commands exclude the temporary integration harness.
It used synthetic state and explicit ValidatorSet updates without block production, elections, peer connections or live proxies.
