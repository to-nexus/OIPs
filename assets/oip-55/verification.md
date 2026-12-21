# OIP-55 Implementation Verification

Checks on 2026-12-17 and 2026-12-21 compared [OIP-55](../../OIPs/oip-55.md) with StakeHub deployments, the offline CLI and local EVM execution.
References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require repository access.

## Source Revisions

| Source | Behavior checked |
| --- | --- |
| [go-cross v1.5.0 installation registry](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go) and [addresses](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/const.go) | The Breakpoint entry records StakeHub revision `5cbc608` and the proxy address `0x1002`. |
| [StakeHub at 5cbc608](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol) and [v2.0.10](https://github.com/to-nexus/cross-contracts/blob/37c49824b3e990344fe8bb83b23d153e934c851c/src/StakeHub.sol) | The earlier registration and address update signatures omit `authorization`. |
| [v2.0.11](https://github.com/to-nexus/cross-contracts/blob/f5fddd0a87dd24405ccfd660df704c858a9c0604/src/StakeHub.sol#L299-L386), [2b51dea](https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/StakeHub.sol#L299-L386) and [v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol#L299-L386) | All three revisions require consensus address authorization and expose `getValidatorAuthorizationDigest`. |
| [ValidatorAccount](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/utils/ValidatorAccount.sol), [DelegationPool](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/DelegationPool.sol) and [ValidatorSet](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ValidatorSet.sol) | Manager forwarding, stake credited to the operator and deactivation on rotation. |
| [Node-key command](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/cmd/geth/validatorcmd.go) and [BLS command](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/cmd/geth/blscmd.go) | Domain, signature encoding, chain selection, packed BLS digest and JSON fields. |
| [Precompile implementation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go) and [gas constants](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/protocol_params.go) | The 176-byte single-key call at `0xc0` costs 4,500 gas under Breakpoint and 154,000 under Osaka in v1.5.0. These amounts exclude the surrounding contract execution. |

## Archive Checks

The [archive endpoints](../oip-32/verification.md#archive-checks) returned chain IDs 612044 for ZoneZero and 612055 for mainnet.
At the heights below, read the ERC-1967 implementation slot of StakeHub at `0x1002` with `eth_getStorageAt` and fetch the implementation with `eth_getCode`.
The complete runtime matched the listed build after inserting the implementation address at the [UUPS immutable offsets](../oip-21/verification.md#runtime-builds).
The builds used Solidity 0.8.30, Prague, via IR and 200 optimizer runs.

| Network and sampled blocks | Implementation | Matching build |
| --- | --- | --- |
| ZoneZero 46,914,853 | `0x218737dca81fa3ab597153cd5c928ded6000a002` | v2.0.10 |
| ZoneZero 46,914,854 and 47,500,569 | `0xc321b0e3e419e9cfbdbdc169e9fb91cbb000a002` | v2.0.11 |
| ZoneZero 47,500,570 and 48,373,287 | `0x9a9c3f2bf45c4d8630795c8ac10e4de1e000a002` | `2b51dea` |
| Mainnet 52,350,400 | `0xb0029813993e796474c03e2500bd77483000a002` | [v2.0.8](https://github.com/to-nexus/cross-contracts/blob/b93e2c5102dc793bdc1bced34554e98e66cb9ed7/src/StakeHub.sol) |

Each ZoneZero `Upgraded(address)` log identified the new implementation in the proxy slot.
The transaction hash matched the entry at the reported index in `eth_getBlockByNumber`.

| Block | Transaction hash |
| ---: | --- |
| 46,914,854 | `0xa8f8bf36f016dc1b25ff60ff564bd90703d27837d323faa2188e2bb99478cd60` |
| 47,500,570 | `0x1aef57421b29f1e9a933e003f06aee76e0f259628770fdd6db567de4c4e5f626` |

The following `eth_call` probes used the [test vector](../../OIPs/oip-55.md#test-cases) operator and proposed validator unless otherwise specified.
Both sides of each upgrade were checked at explicit block numbers without state overrides.

| Probe | v2.0.8 and v2.0.10 | v2.0.11 and `2b51dea` |
| --- | --- | --- |
| `getValidatorAuthorizationDigest(operator, validator)` | Empty revert data | Matched the ZoneZero digest below. |
| Both `applyValidator` selectors with ID `node01`, empty byte arguments and no value | Only the old selector reached `NotInWhiteList`. | Only the new selector reached `NotInWhiteList`. |
| `updateValidator(address)` from a registered operator | Success | Empty revert data |
| `updateValidator(address,bytes)` with an empty signature or 65 zero bytes | Empty revert data | `InvalidValidatorAuthorization` |
| `updateSigner(bytes,bytes)` with a 48-byte zero key and empty proof | `InvalidSignerProof` | `InvalidSignerProof` |

For rotation, use the first operator from `getValidatorDescriptions(0,1)` on ZoneZero (`0x83dd61e67ebfb60bb4bc3f814d8095cb50217aaa`) and the [registered mainnet operator](../oip-24/vectors.json) (`0x860bb2a167f9e15ad2d7e2a06598968166a54474`).
Recomputing the typed digest with `cast abi-encode` and `cast keccak` for chain ID 612044 and the test vector addresses gave `0xe0c44c8cfd214e62820707297b6934ec1f959ab06e021cbb0bd7d36b97ce28d1`.

## Release Tests

Run the first command in go-cross v1.5.0.
Run the second in cross-contracts v2.0.11, `2b51dea` and v2.0.12 with each revision's locked dependencies installed.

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

All 12 selected [StakeHub tests](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/StakeHub.t.sol) and two [ValidatorAccount tests](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/ValidatorAccount.t.sol) passed on each revision with Foundry 1.9.0 and Solidity 0.8.30.
These suites check contract logic and forwarding with an always-accepting verifier at `0xc0`.
The EVM tests below verify the BLS proofs.

## Local EVM Integration

The [registration test](registration_test.go) used [go-cross EVM runtime calls](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/runtime/runtime.go) with the compiled v2.0.11, `2b51dea` and v2.0.12 contracts.
It generated the [published vector](../../OIPs/oip-55.md#test-cases) with `geth validator authorize --json` and `geth bls pop --json` using public fixture keys.
StakeHub returned the expected EIP-712 digest and the client produced the listed authorization, public key and proof.
Independent calculations with `cast abi-encode` and `cast keccak` reproduced the EIP-712 and packed BLS digests.
The function selectors in the proposal matched `cast sig` and the four current selectors matched the compiled StakeHub ABI.

After running the Foundry tests, set `CROSS_CONTRACTS` and `GO_CROSS` to the absolute paths of the tested trees.
Run from the OIPs root for each contract build.

```sh
(
  set -eu
  base="$PWD/assets/oip-55"
  export OIP55_OUT="$CROSS_CONTRACTS/out"
  cd "$GO_CROSS"
  overlay=$(mktemp)
  printf '{"Replace":{"%s/cmd/geth/oip55_test.go":"%s/registration_test.go"}}\n' \
    "$PWD" "$base" > "$overlay"
  go test -mod=readonly -count=1 -v -overlay="$overlay" ./cmd/geth -run '^TestOIP55_Registration$'
)
```

The test installed ERC-1967 proxies for StakeHub at `0x1002`, ValidatorSet at `0x1001` and DelegationPool at `0x2001` on chain ID 31337.
It whitelisted the fixture operator, initialized a synthetic validator set and used `10^24` wei of stake.
The test ran each path with both the Breakpoint and Osaka precompile maps, using the real `0xc0` verifier.

| Caller path | Stake source | Result on both maps |
| --- | --- | --- |
| Operator wallet | Value attached to `applyValidator` | Registration and both rotations passed. |
| ValidatorAccount at the fixture operator address | Staking manager called `stake` before the validator manager called `applyValidator` | Registration and both rotations passed using proofs for the account proxy. |

In the direct wallet cases, attaching one wei less than the minimum reverted with `NotEnoughAmount`.
The operator retained the full wallet balance and the pool credited no stake.
The following checks passed in all 12 runs.

- Changing the StakeHub proxy changed the authorization digest.
- Signing either proof for the wrong operator or chain caused the corresponding check to revert.
- StakeHub rejected a 64-byte authorization, a recovery byte of zero, a 47-byte BLS key and a 95-byte proof.
- An address update rejected the old authorization and accepted one from the new node key.
  The old address became inactive in ValidatorSet and failed `StakeHub.isEligibleValidator` while the replacement passed.
- A signer update 86,399 seconds later reverted with `TooFrequentUpdate`.
  At 86,400 seconds it reverted with `NotEnoughValidators` when the current validator was the only active member.
  With a second active member it succeeded at the same timestamp and deactivated the current address.
- Looking up `node01` returned the current pair after registration and each rotation.
  The old and new address and signer mappings still pointed to the operator.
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

For ZoneZero blocks 46,914,854 through 48,373,287, `eth_getLogs` at StakeHub returned no `ValidatorApplied`, `ValidatorUpdated` or `SignerUpdated` events.
The archive calls were simulations and no transaction was submitted.
The local test used synthetic state and explicit ValidatorSet updates without block production, elections or peer connections.
Mainnet activation of the new ABI, deployed ValidatorAccount versions and use of the signing CLI by operators remain unverified.

## Registration Review

The deployed runtime matches, selector changes and local proof checks support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).
The transition pull request must identify that path, summarize the evidence and limits, and record review by affected implementation maintainers.
The author and editor must confirm accuracy before merge.
