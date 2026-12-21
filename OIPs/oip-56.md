---
oip: 56
title: Validator Lifecycle and Maintenance
description: How suspension, jail and revocation affect validator activity, council membership and signing duties.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-12-17
requires: 22, 25, 26, 28, 55
---

# OIP-56: Validator Lifecycle and Maintenance

## Abstract

StakeHub determines election power, ValidatorSet tracks council membership and the consensus snapshot assigns signing duties.
Suspension, jail and revocation can change these at different times.

## Motivation

Starting maintenance removes election power immediately.
Operators need to know when they can stop signing and whether their node will return automatically.

## Specification

These rules describe the [ZoneZero contracts](../assets/oip-56/verification.md#deployed-contracts) at block 48,373,287.
[Backwards Compatibility](#backwards-compatibility) covers other versions.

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

Check both contracts immediately before the transition.

- `H = StakeHub.getActiveValidatorCount()` counts active operators regardless of stake.
- `L` is true if the current address is active in ValidatorSet and `ValidatorSet.hasActiveValidators(2)` is false.

| Operation | Revert with `NotEnoughValidators` when |
| --- | --- |
| Start a new suspension or revoke | `H < 2` or `L` |
| Jail an unrevoked operator | `L`, or the operator is active in StakeHub and `H < 2` |
| Rotate the validator address or signer under OIP-55 | `L` |

Revocation checks `H` even for an already suspended operator.
Changing an effective deadline or clearing maintenance skips both checks.
Setting a future deadline after expiry starts a new suspension.

### Maintenance

Both entry points require an unpaused StakeHub, a caller outside the blacklist and a registered, unrevoked, unjailed operator.

| Caller | Entry point |
| --- | --- |
| Operator | `suspend(uint256 endTime)`. A validator manager can forward this call, `unjail` and `revokeValidator` through the operator's ValidatorAccount. |
| Current validator address | `suspendByValidator(uint256 endTime)`. A previous address loses this authority on rotation. |

If `endTime > t`, store the new deadline as a checked `uint48`.
For `endTime <= t`, store zero to clear maintenance immediately.

For every change, including a clear, StakeHub calls `ValidatorSet.suspend` with the current address and stored deadline and emits `ValidatorSuspended`.
ValidatorSet records the deadline even for nonmembers and preserves the active flag.
A nonzero deadline `T` remains effective at `t == T` and expires automatically at `t > T`.
Expiry leaves the stored timestamp intact.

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
An otherwise valid `transferStake` that would leave an unrevoked validator below the minimum reverts with `NotEnoughAmount` without requesting jail.

Only ValidatorSlash can call `penalizeOffline`.
StakeHub slashes the pool before checking jail eligibility.
If the call reverts, ValidatorSlash can [defer the penalty under OIP-26](oip-26.md#pending-penalties).

Jail persists until the registered, unrevoked operator calls `unjail()`.
StakeHub must be unpaused and the operator outside the blacklist.
Require `jailUntil != 0`, `t >= jailUntil` and at least `minValidatorStake`.
Clear only `jailUntil` and emit `ValidatorUnjailed`.
Restoring stake alone leaves the operator jailed.

### Revocation

A registered, unrevoked operator outside the blacklist may call `revokeValidator()` while StakeHub is unpaused and the operator is unjailed.
After the last-validator checks, StakeHub records `revokeTime`, emits `ValidatorRevoked` and deactivates the current address.
Revocation permanently reserves the record, ID and key mappings.
An offline report against a previously mapped address can still trigger a pool slash, but jail skips a revoked record.

### Council Updates and Signing Duties

The [OIP-22 election](oip-22.md#council-algorithm) selects winners from the parent state.
At a coincident epoch and council transition, the header publishes those winners even if execution changes the installed council.

Deactivation clears the address's active flag and records the block number even for nonmembers.
The system call to `ValidatorSet.updateValidators` applies the following rules.

1. Require nonempty arrays of equal length, nonzero addresses and 48-byte keys.
   Sort pairs by ascending address, skip duplicates and omit suspended winners without backfilling seats.
2. If every winner is suspended or was deactivated in this block, emit `ValidatorSetUpdateDeferred`.
   Preserve the existing membership and earlier state changes.
3. Otherwise replace the council with the remaining pairs.
   Activate each member unless it was deactivated in this block, then emit `ValidatorsUpdated`.

When maintenance ends, a retained member with its active flag set and a valid signer key immediately reappears in `getActiveValidators()`.
An omitted or deactivated member needs reelection and activation.
The outgoing snapshot authorizes the epoch block, and the new snapshot applies to its child.
Operators MUST keep signing while their address and key remain in the consensus snapshot.

### Rewards and Peer Eligibility

Under [OIP-25](oip-25.md#producer-eligibility-during-maintenance), RewardHub calls `validatorToActiveOperator` for the producer address.
It receives zero for an unknown address or a suspended, jailed, revoked or blacklisted operator.
On successful pool settlement, the commission and tip then go to ProtocolReserve as unpaid rewards.

The [v2.0.12 release](oip-25.md#pool-settlement-in-v2012) changes this lookup to `validatorToRewardOperator`.
Suspension alone preserves commission and tip in that release.
Jail, revocation and blacklisting still prevent payment.

For [OIP-28 peer admission](oip-28.md#identity-and-eligibility) outside the snapshot, StakeHub checks the current address, blacklist and minimum stake.
Suspension, jail or revocation alone does not disqualify the address.

## Rationale

Keeping the active flag allows short maintenance without reelection.
Jail requires explicit release and a later council update.
Checking both active counts protects the sole serving member even when other operators have election power.

## Backwards Compatibility

| Contract version | Behavior |
| --- | --- |
| Breakpoint and v2.0.8 | `suspend` deactivates the address. Clearing the deadline cannot restore it. The validator address cannot call `suspendByValidator`. |
| v2.0.10 | Both entry points synchronize deadlines. A council update retains suspended incumbents whose active flag is set, even when omitted from the election. |
| v2.0.11 | Council replacement filters suspended winners and defers an update with no usable winner. ValidatorSlash supports [pending penalties](oip-26.md#pending-penalties). |

StakeHub and ValidatorSet upgrade independently.
A StakeHub that forwards deadlines requires a ValidatorSet that supports `suspend(address,uint48)`.

## Test Cases

| Case | Expected result |
| --- | --- |
| Stored deadline `T`, retained active member | Suspended at `T`, active at `T + 1`. Calling `suspend(T)` at `T` clears immediately. |
| Address rotates during maintenance | The old address loses maintenance authority and the replacement has zero election power until maintenance ends. |
| Three active operators, one active council member | Suspending, jailing, revoking or rotating the sole active member reverts. |
| Suspended operator is blacklisted, then removed from the blacklist | Status changes from `4` to `0` to `3`. Unjailing during maintenance restores `4`. |
| A council update omits a suspended winner | Expiry restores candidate power if sufficiently staked. The omitted address still needs election. |
| Every winner is suspended or deactivated in the update block | Defer replacement and retain earlier changes. |
| A suspended validator produces a block before the next epoch | The reward beneficiary is zero even though the snapshot still authorizes the producer. |

## Reference Implementation

The [reference implementations](../assets/oip-56/verification.md#source-revisions) are the ZoneZero system contracts and go-cross v1.5.0.
The [fork tests](../assets/oip-56/verification.md#additional-transition-checks) exercise the deployed proxies across upgrades.

## Implementation and Activation

OIP-56 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
On ZoneZero, [both maintenance calls](../assets/oip-56/verification.md#upgrade-boundaries) succeeded in simulations at block 44,747,899 after the ValidatorSet upgrade.
The ValidatorSet upgrade at block 46,914,698 changed how council updates handle suspended members.
[Archived transactions](../assets/oip-56/verification.md#maintenance-on-zonezero) show both operator and validator requests and a suspended producer still signing.

Mainnet block 52,350,400 still used the v2.0.8 rules.
Mainnet activation of synchronized maintenance and deployment of the v2.0.12 reward change remain unverified.
This registration schedules no upgrade.

## Security Considerations

A node that stops signing immediately after a maintenance transaction can still miss proposer duties and incur offline penalties.
Check the consensus snapshot before taking a node offline and have it ready before its earliest possible return.
The last-validator checks protect contract state but cannot establish that enough signing nodes are online for consensus.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
