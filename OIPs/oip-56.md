---
oip: 56
title: Validator Lifecycle and Maintenance
description: How suspension, jail and revocation affect validator activity, council membership and signing duties.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Core
created: 2026-12-17
requires: 22, 25, 26, 28, 55
---

# OIP-56: Validator Lifecycle and Maintenance

## Abstract

StakeHub and ValidatorSet enforce different checks on suspension, jail and revocation.
This proposal defines how each transition affects election power, council membership and signing duties.

## Motivation

A suspended validator may still have to sign, while one returning from maintenance may need reelection.
Operators need to know when they can stop signing and when to resume.

## Specification

### Activity and Membership

Use the operator and current validator address defined in [OIP-55](oip-55.md).
Evaluate each view at the block being queried, using its timestamp `t`.

| View | Rule |
| --- | --- |
| `StakeHub.isValidator(operator)` | The operator has a registration record and `revokeTime == 0`. |
| `StakeHub.isActiveValidator(operator)` | The operator is registered, unrevoked, outside the blacklist, unjailed and unsuspended. |
| `StakeHub.getValidators` | Election power equals the operator's pool balance if active and at or above `minValidatorStake`. Otherwise it is zero. |
| `ValidatorSet.isValidator(address)` | The address belongs to the installed council, including inactive members. |
| `ValidatorSet.isActiveValidator(address)` | The address is a member, its active flag is set, its signer key is 48 bytes and its suspension is not in effect. |
| Consensus snapshot | The validator addresses and keys responsible for signing follow the epoch rules in [OIP-22](oip-22.md). |

`StakeHub.getValidatorDescriptions(offset, limit)` includes revoked records and reports actual pool balances even when election power is zero.
Determine each status by the first matching row.

| Condition | Status |
| --- | --- |
| Revoked or blacklisted | `0` inactive |
| `jailUntil != 0` | `3` jailed |
| `suspendUntil != 0` and `t <= suspendUntil` | `4` suspended |
| Current address active in ValidatorSet | `2` active council member |
| Otherwise | `1` active candidate |

Use `getValidatorJailInfo`, `getValidatorSuspendInfo` and `getValidatorRevokeInfo` to read the underlying timestamps and flags when conditions overlap.

### Last Active Validator

Use the state immediately before the transition.

- `H = StakeHub.getActiveValidatorCount()` counts active operators regardless of stake.
- `L` is true if the current address is active in ValidatorSet and `ValidatorSet.hasActiveValidators(2)` is false.

| Operation | Revert with `NotEnoughValidators` when |
| --- | --- |
| Start a new suspension or revoke | `H < 2` or `L` |
| Jail an unrevoked operator | `L`, or the operator is active in StakeHub and `H < 2` |
| Rotate the validator address or signer under OIP-55 | `L` |

Revocation checks `H` even for an already suspended operator.
Shortening, extending or clearing an existing suspension skips both checks.

### Maintenance

Both entry points require an unpaused StakeHub, a caller outside the blacklist and a registered, unrevoked, unjailed operator.

| Caller | Entry point |
| --- | --- |
| Operator | `suspend(uint256 endTime)`. A validator manager can forward this call, `unjail` and `revokeValidator` through the operator's ValidatorAccount. |
| Current validator address | `suspendByValidator(uint256 endTime)`, including via [OIP-58](oip-58.md) `admin_suspendIstanbulValidator` signed by the node key. Old address mappings grant no authority. |

If `endTime > t`, store the new deadline as a checked `uint48`.
For `endTime <= t`, store zero to clear maintenance immediately.

For every change, including a clear, StakeHub calls `ValidatorSet.suspend` with the current address and stored deadline and emits `ValidatorSuspended`.
ValidatorSet records the deadline even for nonmembers and preserves the active flag.
A nonzero deadline `T` remains effective at `t == T` and expires automatically at `t > T`.

### Jail and Release

Jail keeps the later of the existing and requested `jailUntil`, deactivates the current address in ValidatorSet and emits `ValidatorJailed`.
It preserves any maintenance deadline.
The following operations request jail.

| Trigger | Requested release time |
| --- | --- |
| `unstake` leaves a registered, unrevoked operator below `minValidatorStake` | `t` |
| A keeper adds a registered, unrevoked operator to the blacklist | `t + offlineJailDuration` |
| ValidatorSlash calls `penalizeOffline` for a mapped, unrevoked operator | `t + offlineJailDuration` |

A failed jail check reverts the triggering withdrawal, blacklist addition or penalty call.
A [stake transfer under OIP-57](oip-57.md#compounding-and-transfers) that would leave a registered, unrevoked sender below the minimum instead reverts with `NotEnoughAmount`.

Only ValidatorSlash can call `penalizeOffline`.
StakeHub slashes the pool before checking jail eligibility.
If the call reverts, ValidatorSlash can [defer the penalty under OIP-26](oip-26.md#pending-penalties).

Jail persists until the registered, unrevoked operator calls `unjail()`.
StakeHub must be unpaused and the operator outside the blacklist.
Require `jailUntil != 0`, `t >= jailUntil` and at least `minValidatorStake`.
Clear only `jailUntil` and emit `ValidatorUnjailed`.
[OIP-57 cancellation](oip-57.md#unbonding-cancellation-and-claim) can restore stake but cannot release the operator.

### Revocation

A registered, unrevoked operator outside the blacklist may call `revokeValidator()` while StakeHub is unpaused and the operator is unjailed.
After the last-validator checks, StakeHub records `revokeTime`, emits `ValidatorRevoked` and deactivates the current address.
Revocation permanently reserves the record, ID and key mappings.
An offline report against a previously mapped address can still trigger a pool slash, but jail skips a revoked record.

### Council Updates and Signing Duties

The [OIP-22 election](oip-22.md#council-algorithm) rejects an empty selection.
At a coincident epoch and council transition, the header reflects this parent-state election even if the installed result changes during execution.

1. `ValidatorSet.updateValidators` requires nonempty arrays of equal length, nonzero addresses and 48-byte keys.
   Sort pairs by address, skip duplicates and omit suspended winners without backfilling seats.
2. Deactivation clears the active flag and records the block number even for nonmembers.
   Keep winners deactivated in this block inactive.
3. If no winner can serve, emit `ValidatorSetUpdateDeferred` and preserve membership and all earlier state changes.
   Otherwise install the remaining pairs, activate those without same-block deactivation and emit `ValidatorsUpdated`.

When maintenance ends, a retained member with a valid active flag and signer key resumes immediately.
An omitted or deactivated member needs reelection and successful activation.
Operators MUST keep signing while their address and key remain in the consensus snapshot.

### Rewards and Peer Eligibility

| Check | Effect of suspension |
| --- | --- |
| [OIP-25 rewards](oip-25.md) | `validatorToRewardOperator` preserves commission and tip. It returns zero for unknown, revoked, jailed or blacklisted operators. `validatorToActiveOperator` also excludes suspended operators. |
| [OIP-28 peers](oip-28.md#identity-and-eligibility) | For snapshot nonmembers, StakeHub v2.0.12 checks the current address, blacklist and minimum stake. Suspension, jail or revocation alone does not disqualify the address. |
| [OIP-59 browser submissions](oip-59.md#browser-admission) | An eligible node continues to refuse anonymous submissions during maintenance. |

## Rationale

Keeping the active flag allows short maintenance without reelection.
Jail requires explicit release and a later council update.
Checking both active counts protects the sole serving member even when other operators have election power.

## Backwards Compatibility

At the [OIP-21 Breakpoint installation](oip-21.md), `suspend` deactivates the address and clearing the deadline cannot restore it.
RewardHub uses `validatorToActiveOperator` and ValidatorSlash propagates penalty failures.
The [v2.0.8 and v2.0.10 checks](oip-26.md#penalties-and-recovery) show an intermediate rule that keeps the count at the threshold after a failed penalty.
Apply synchronized deadlines and deferred penalties only where the installed contracts support them.

## Test Cases

| Case | Expected result |
| --- | --- |
| Stored deadline `T`, retained active member | Suspended at `T`, active at `T + 1`. Calling `suspend(T)` at `T` clears immediately. |
| Address rotates during maintenance | The old address loses maintenance authority and the replacement has zero election power until maintenance ends. |
| Three active operators, one active council member | Suspending, jailing, revoking or rotating the sole active member reverts. |
| Suspended operator is blacklisted, then removed from the blacklist | Status changes from `4` to `0` to `3`. Unjailing during maintenance restores `4`. |
| A council update omits a suspended winner | Expiry restores candidate power if sufficiently staked. The omitted address still needs election. |
| Every winner is suspended or deactivated in the update block | Defer replacement and retain earlier changes. |
| A suspended producer becomes jailed | The reward lookup changes from its operator to zero. |

## Reference Implementation

References to `to-nexus/cross-contracts` are [internal verification sources](../README.md#verification-sources) and require repository access.

- [StakeHub lifecycle and status views](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol) and [ValidatorAccount forwarding](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/utils/ValidatorAccount.sol)
- [ValidatorSet membership and updates](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ValidatorSet.sol)
- [Offline penalties](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ValidatorSlash.sol) and [reward distribution](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/RewardHub.sol)
- [Council selection and header verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go) and [snapshot updates](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/engine.go)

The [verification record](../assets/oip-56/verification.md) includes the release tests and additional transition checks.

## Implementation and Activation

This Draft covers cross-contracts v2.0.12 and go-cross v1.5.0.
At ZoneZero block 48,127,083, [ValidatorSet and ValidatorSlash](../assets/oip-26/verification.md#contract-versions) matched v2.0.12, while StakeHub matched `2b51dea`.
Deployment of the full v2.0.12 profile remains unverified and no upgrade is scheduled.

## Security Considerations

A node that stops signing immediately after a maintenance transaction can still miss proposer duties and incur offline penalties.
Check the consensus snapshot before taking a node offline and have it ready before its earliest possible return.
The last-validator checks protect contract state but cannot establish that enough signing nodes are online for consensus.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
