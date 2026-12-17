# OIP-56 Implementation Verification

These checks support [OIP-56](../../OIPs/oip-56.md) and were performed on 2026-12-17.
References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require repository access.

## Source Revisions

The [go-cross v1.5.0 installation registry](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go) identifies `5cbc608` for StakeHub, ValidatorSet and ValidatorSlash and `373dfdd` for RewardHub at Breakpoint.
The [earlier StakeHub](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol) deactivates the address on suspension.
The [earlier RewardHub](https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/src/RewardHub.sol) uses `validatorToActiveOperator` and the [earlier ValidatorSlash](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/ValidatorSlash.sol) propagates a failed penalty.

| Source | Behavior checked |
| --- | --- |
| [StakeHub v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol) and [ValidatorAccount](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/utils/ValidatorAccount.sol) | Operator and current-address authorization, manager forwarding, status precedence, power and last-validator checks. |
| [ValidatorSet](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ValidatorSet.sol) | Per-address suspension, deactivation block, filtering of elected pairs and deferral. |
| [ValidatorSlash](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ValidatorSlash.sol) | Operator counters, pending penalties and retry against the current address. |
| [RewardHub](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/RewardHub.sol) and [DelegationPool](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/DelegationPool.sol) | Beneficiary lookup and allocation of the commission and tip. |
| [Header preparation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go), [verification and election](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go) and [snapshot updates](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/engine.go) | Ordinary epochs read active members at the parent. Coincident council and epoch transitions use the parent-state election. |
| [Peer eligibility](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/backend.go) | Snapshot membership is checked before querying StakeHub for a PoSA nonmember. |

## Release Tests

In cross-contracts v2.0.12 with the locked dependencies installed, run the five suites below.

```sh
forge test --offline --match-contract '^(StakeHubTest|ValidatorSetTest|ValidatorSlashTest|RewardHubTest|ValidatorAccountTest)$'
```

All 157 tests passed with Foundry 1.9.0 and Solidity 0.8.30.

| Suite | Passed | Relevant checks |
| --- | ---: | --- |
| [StakeHub](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/StakeHub.t.sol) | 71 | Maintenance at an election boundary, address rotation, last-member protection, reward settlement and retry after another member returns. |
| [ValidatorSet](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/ValidatorSet.t.sol) | 23 | Retained and omitted members, same-block deactivation and deferred updates. |
| [ValidatorSlash](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/ValidatorSlash.t.sol) | 19 | Deferred penalties, threshold changes and mitigation. |
| [RewardHub](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/RewardHub.t.sol) | 35 | Pool calls and settlement outcomes. |
| [ValidatorAccount](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/ValidatorAccount.t.sol) | 9 | Manager permissions and forwarding. |

In go-cross v1.5.0 run the following tests.

```sh
go test ./consensus/istanbul/engine ./consensus/istanbul/backend -count=1 \
  -run '^Test(Backend_IsValidatorAt|GetCurrentValidators|VerifyValidators|UpdateValidatorSet|SlashValidators|SlashValidatorsRevert|Engine_MitigateSlashedValidators|DistributeRewards|SelectActiveCouncil|ComputeNextCouncil|ComputeNextCouncilMatchesUpdateValidatorSet|VerifyValidatorsBoundaryCoincidence|PrepareValidatorsBoundaryCoincidence|Engine_QueryEligibleValidator)$'
```

All 13 [engine tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus_test.go) and one [backend test](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/backend_test.go) passed with Go 1.27.1 on darwin/arm64.
These checks cover client decisions and contract call inputs separately from Solidity execution.

## Additional Transition Checks

Three temporary Foundry tests passed in a separate v2.0.12 source export.
They used the `StakeHubTest` fixture with the real ValidatorSet implementation and three operators at the minimum stake.

| Setup and actions | Observed result |
| --- | --- |
| Suspend two members until `T`. At `T` clear one through `suspendByValidator(T)` and leave the other unchanged. | Both were inactive at `T` before clearing. The first immediately returned to status `2` with a zero deadline. The other became active at `T + 1` with `T` still stored. |
| Suspend beyond the jail deadline, blacklist the operator, remove it from the blacklist, unjail exactly at the deadline, clear maintenance and revoke. | Status followed `2 → 4 → 0 → 3 → 4 → 1 → 0`. Clearing while jailed reverted. The address remained a member after unjail and clear, but its active flag was still false. |
| Rotate one member's address and another's signer, leaving three active operators and one active council member. Attempt a blacklist addition and a below-minimum withdrawal on that member. | Both reverted with `NotEnoughValidators`. The address stayed active, the operator was outside the blacklist and its pool balance was unchanged. |

With the current address, enough stake and no blacklist entry, `isEligibleValidator` returned true during suspension, during jail after blacklist removal and after revocation.

## Delegation Pool Checks on 2026-12-17

The [OIP-57 validator example](../oip-57/verification.md#additional-accounting-checks) confirmed that cancellation restored the stake threshold while jail persisted.
After revocation, the separate pool transferor still failed the validator-address check.
The operator could transfer the entire balance through StakeHub to the designated transfer account.

## Validator Suspension RPC Checks on 2026-12-17

The [OIP-58 local RPC checks](../oip-58/verification.md#local-rpc-checks) set and cleared maintenance through `admin_suspendIstanbulValidator`.
With both the embedded contracts and the v2.0.12 runtimes, `getValidatorSuspendInfo(operator)` returned `(2000000000, true)` and then `(0, false)`.
These reads checked contract state without advancing a live Istanbul council.

## Browser Transaction Checks on 2026-12-17

The [OIP-59 browser policy](../../OIPs/oip-59.md#browser-admission) uses the local OIP-28 eligibility result.
The [protocol checks](../oip-59/verification.md#in-process-protocol-checks) exercised an eligible local address with a controlled checker.
They did not combine a live suspension transaction with a browser connection.

## Verification Limits

The release commands exclude the three temporary tests.
The StakeHub fixture substitutes an accepting verifier at `0xc0` for registration.
See the [OIP-55 EVM checks](../oip-55/verification.md#local-evm-integration) for proof verification.
No live proxies, peer connections or historical blocks were inspected.
The checks did not produce an epoch block with a concurrent maintenance transaction against the v2.0.12 contracts.
