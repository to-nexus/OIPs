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

This proposal specifies how a registered validator enters and leaves maintenance, how StakeHub applies jail and revocation, and when ValidatorSet can restore the validator to service.
It defines the checks that protect the last active validator and explains how to interpret status, election power and consensus membership at a given block.

## Motivation

An operator needs to know when it can stop signing for maintenance and when its node must be ready again.
A suspension can take effect in both contracts while the validator still has proposer and signing duties in the current consensus snapshot.
Conversely, a validator whose suspension has expired may have lost its council seat during maintenance.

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

Evaluate the applicable checks against the state immediately before the transition.
Let `H` be `StakeHub.getActiveValidatorCount()`, which counts active operators without applying a stake threshold.
Let `L` be true when the operator's current address is active in ValidatorSet and `ValidatorSet.hasActiveValidators(2)` is false.

| Operation | Revert with `NotEnoughValidators` when |
| --- | --- |
| Start a new suspension or revoke | `H < 2` or `L` |
| Jail an unrevoked operator | `L`, or the operator is active in StakeHub and `H < 2` |
| Rotate the validator address or signer under OIP-55 | `L` |

Revocation checks `H` even for an already suspended operator.
Changing the end of a suspension still in effect or clearing it does not repeat these checks.

### Maintenance

The operator calls `suspend(uint256 endTime)`.
When a ValidatorAccount is the operator, its validator manager can forward `suspend`, `unjail` and `revokeValidator` through that account.
The current validator address may call `suspendByValidator(uint256 endTime)` for the same operator.
The [OIP-58](oip-58.md) method `admin_suspendIstanbulValidator` signs this call with the local node key.
A retained mapping from a previous address does not authorize that address to change maintenance.
Both calls require an unpaused StakeHub, a caller outside the blacklist and a registered, unrevoked operator.
A jailed operator cannot start, change or clear maintenance.

- For `endTime > t`, store the new end time as a checked `uint48`.
  Apply the last-validator checks if no suspension is in effect.
  An existing suspension can be shortened or extended.
- For `endTime <= t`, store zero to clear maintenance immediately.

StakeHub calls `ValidatorSet.suspend` for the current address with the stored value and emits `ValidatorSuspended`, including on a clear.
ValidatorSet stores the deadline even for a nonmember and leaves the active flag unchanged.
A stored nonzero deadline `T` still suspends the validator at `t == T`.
Without an explicit clear, the first block with `t > T` ends the suspension automatically.

### Jail and Release

Jail keeps the later of the existing and requested `jailUntil`, deactivates the current address in ValidatorSet and emits `ValidatorJailed`.
It preserves any maintenance deadline.
The following operations request jail.

| Trigger | Requested release time |
| --- | --- |
| `unstake` leaves a registered, unrevoked operator below `minValidatorStake` | `t` |
| A keeper adds a registered, unrevoked operator to the blacklist | `t + offlineJailDuration` |
| ValidatorSlash calls `penalizeOffline` for a mapped, unrevoked operator | `t + offlineJailDuration` |

A failed jail check reverts the withdrawal, blacklist addition or penalty call that requested it.
A `transferStake` that would leave a registered, unrevoked sender below the minimum reverts with `NotEnoughAmount`.
[OIP-57](oip-57.md#compounding-and-transfers) defines the transfer amount after compounding and the restrictions on each transfer path.

Only ValidatorSlash can call `penalizeOffline`.
StakeHub requests the pool slash before checking whether it can jail the operator.
[OIP-26](oip-26.md#offline-penalties-with-cross-contracts-v2012) explains how ValidatorSlash records a deferred penalty if that call reverts.

Jail remains in effect until the registered, unrevoked operator calls `unjail()` while StakeHub is unpaused and the operator is outside the blacklist.
Require `jailUntil != 0`, `t >= jailUntil` and a balance of at least `minValidatorStake`.
Clear only `jailUntil` and emit `ValidatorUnjailed`.
[Cancelling an unbonding request](oip-57.md#unbonding-cancellation-and-claim) can restore the required balance.
Restoring stake, removing a blacklist entry or reaching the deadline alone cannot release the validator.

### Revocation

A registered, unrevoked operator outside the blacklist may call `revokeValidator()` while StakeHub is unpaused and the operator is unjailed.
After the last-validator checks, StakeHub records `revokeTime`, emits `ValidatorRevoked` and deactivates the current address.
Revocation is permanent for that registration.
StakeHub retains the record, ID and key mappings, preventing reuse in a new registration.
An offline report against a previously mapped address can still trigger a pool slash, but jail skips a revoked record.

### Council Updates and Signing Duties

The [OIP-22 election](oip-22.md#council-algorithm) uses parent state and rejects an empty selection before calling ValidatorSet.
At execution, `ValidatorSet.updateValidators` requires nonempty arrays of equal length, nonzero addresses and 48-byte signer keys.
Sort the address/key pairs by address, skip duplicate addresses and omit winners suspended at execution.
Do not fill omitted seats from lower-ranked candidates.

Deactivation clears the active flag and records the block number even for a nonmember.
Keep a winner deactivated in the update block inactive.
If no winner can become active, emit `ValidatorSetUpdateDeferred` and preserve the existing membership and any earlier state changes.
Otherwise install the remaining pairs, activate those without a same-block deactivation and emit `ValidatorsUpdated`.

When maintenance ends, ValidatorSet immediately restores a retained member whose active flag and signer key are still valid.
An omitted member or a deactivated address needs a subsequent election and successful activation.
At a coincident epoch and council transition, the header uses the parent-state election even if a transaction in the block changes the installed result.
Operators MUST keep signing while their address and key remain in the consensus snapshot.

### Rewards and Peer Eligibility

In the [OIP-25 reward path](oip-25.md) using `validatorToRewardOperator`, suspension alone preserves eligibility for commission and tip.
The lookup returns zero for an unknown, revoked, jailed or blacklisted operator.
The separate `validatorToActiveOperator` lookup also returns zero during suspension.

For a nonmember of the snapshot, the [OIP-28 peer check](oip-28.md#identity-and-eligibility) tests the current address, operator blacklist and minimum stake.
Suspension, jail and revocation alone do not exclude that address from the contract check.
A node that still qualifies under OIP-28 continues to reject [anonymous browser submissions](oip-59.md#browser-admission) during maintenance.

## Rationale

Preserving the active flag lets a short maintenance window end without a new election if the validator kept its seat.
Jail requires an explicit release and a later council update.
Checking both active counts protects a sole serving council member even when several other registered operators have election power.

## Backwards Compatibility

The [Breakpoint installation](oip-21.md) records earlier contract revisions.
At Breakpoint, `suspend` deactivates the address and clearing the deadline alone cannot restore the active flag.
RewardHub uses `validatorToActiveOperator` and ValidatorSlash propagates a failed penalty.
The synchronized maintenance deadlines and deferred penalties described here depend on the later contract implementations.
Use the implementations active at the block being evaluated.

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

This Draft describes cross-contracts v2.0.12 and the consensus rules in go-cross v1.5.0.
The client release does not establish activation of those contract revisions on any network.
This proposal schedules no upgrade.

## Security Considerations

A node that stops signing immediately after a maintenance transaction can still miss proposer duties and incur offline penalties.
Check the consensus snapshot before taking a node offline and have it ready before its earliest possible return.
The last-validator checks protect contract state but cannot establish that enough signing nodes are online for consensus.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
