---
oip: 26
title: Offline Validator Penalties and Mitigation
description: Offline proposer selection, penalty calls, jail integration, and periodic counter mitigation.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 19, 22, 23
---

# OIP-26: Offline Validator Penalties and Mitigation

## Abstract

Istanbul PoSA reports missed proposer rounds during finalization.
ValidatorSlash counts reports and asks StakeHub to slash and jail an operator at the threshold.
Council period changes reduce outstanding counts.

## Motivation

A missed round can lead to a loss of stake.
Clients must agree on the addresses to report, and historical replay must use the penalty rules installed at the execution block.

## Specification

### Client Target Selection

For a PoSA block `C`, let `P` be its parent and `G` its grandparent.
Use the [OIP-22 snapshot](oip-22.md#periods-and-epochs) at `G` that authorized `P`, even when `P` announced a new set.
Select the round using the fork rules at `C`.

| Block | Source of the parent round |
| --- | --- |
| Before BreakpointBravo | The round stored in the [OIP-23 header](oip-23.md) of `P`. |
| From BreakpointBravo | The [parent certificate](oip-53.md) in `C`. No certificate means no targets. Header verification rejects a missing required certificate. |

The selector returns no candidates for a zero round, missing `P` or `G`, genesis `G`, an empty initial set or a policy other than round robin at `P`.
These checks do not relax header validation.

Sort the `N` validator addresses by ascending bytes.
For each round `r` before the parent round, select index `(i + 1 + r) mod N`, where `i` is the zero-based index of the author of `G`.
For a nonzero author absent from the set, use `i = 0`.
For a zero author, select `r mod N`.

From [BreakpointBravo](oip-37.md#activation-and-included-rules), exclude recent signers.

1. Scan at most `2N` consecutive headers backwards, starting with `C`.
   Keep the original window length across rotations.
2. Stop at the first header without a parent certificate or when no candidates remain.
3. For each certificate, resolve signer bits against the snapshot immediately preceding the certified block.
   Remove all occurrences of each signing address, even if its index changed.

A missing ancestor or empty historical snapshot during the scan causes the client to skip the slash step.
Header and system transaction validation still apply.
Deduplicate the remaining addresses and sort them by ascending bytes.
For a nonempty result, issue the [OIP-19 system transaction](oip-19.md) `slashOffline(address[])` (`0xcec26e14`) to ValidatorSlash at `0x1004` before reward distribution.

### Counting Reports

Skip unmapped addresses and resolve the counter key using the installed [contract revision](../assets/oip-26/verification.md#contract-versions).

| ValidatorSlash | Counter key | Rotated address | Duplicate in the same block |
| --- | --- | --- | --- |
| Original ZoneZero (`c6d634a`) | Reported address | Follow the retained mapping. | Revert with `OncePerBlock()`. |
| Mainnet installation (`5cbc608`) | Reported address | Skip unless it is the operator's current address. | Skip. |
| v2.0.8, v2.0.10, `2b51dea` and v2.0.12 | Operator | Deactivate the old address if active before checking the penalized flag. Follow the retained mapping. | Skip. |

After handling address rotation, check the penalized flag before checking for a duplicate.
If the flag is set, skip the report while the reported address is inactive in ValidatorSet and clear the flag when it is active again.
For each accepted report, record the height, increment the count unless a penalty is pending and emit `ValidatorSlashed`.
The event records a report even when no funds move.
At or above `offlineSlashThreshold`, call `StakeHub.penalizeOffline` with the reported address.
A successful call resets the count and sets the penalized flag.
The record stays in the tracked list until mitigation removes it.

### Penalties and Recovery

StakeHub accepts the call only from ValidatorSlash.
It returns early for an unknown operator.
At `5cbc608` it also skips revoked operators and stale addresses.
Otherwise it requests `offlineSlashAmount` from the [delegation pool](oip-57.md#slashing).
Take stake first, then unclaimed payouts in queue order regardless of maturity, up to the available amount.
Send positive recoveries to ProtocolReserve.

Jail deactivates the current validator address and extends the deadline to at least the block timestamp plus `offlineJailDuration`.
In the operator-based versions, revocation prevents jail but still permits a slash.
StakeHub protects its last active validator.
The v2.0.10, `2b51dea` and v2.0.12 checks also protect the last active address in ValidatorSet.
A jail failure rolls back the pool transfer.

| ValidatorSlash | If `penalizeOffline` reverts |
| --- | --- |
| `c6d634a` and `5cbc608` | Revert the entire batch, including earlier reports. |
| v2.0.8 and v2.0.10 | Keep the count at the threshold and continue the batch. Later mitigation may reduce it. |
| `2b51dea` and v2.0.12 | Keep the count, mark a pending penalty, emit `OfflinePenaltyDeferred` and continue the batch. |

At or after the deadline, the operator must satisfy the minimum stake and call [`unjail()`](oip-56.md#jail-and-release) while unpaused and outside the blacklist.
Release alone does not restore council membership.

### Pending Penalties

A later counted report retries a pending penalty without incrementing the count, even if the threshold has changed.
Anyone may call `retryOfflinePenalty(operator)` while the penalty is pending.
This path resolves the current validator address and preserves the last report height.
Both paths clear the pending flag before the external call.
A failed explicit retry reverts, leaving the penalty pending.
A successful retry applies the normal reset and cannot be repeated for that penalty.

### Mitigation and Failure

At a [council period change](oip-22.md#periods-and-epochs) with both blocks under PoSA, query `getSlashedValidators()` at the parent height.
Only a successful, nonempty result triggers `mitigate()` (`0x8d02d4be`) after rewards and before the council update.
The call processes the list in the current execution state.

Subtract `floor(offlineSlashThreshold / mitigateRate)` from each eligible count.
Delete records at or below the reduction and emit `ValidatorMitigated` with the resulting count.
The two installation versions include current-block reports.
Operator-based versions skip them and also skip pending penalties where supported.
Mitigation leaves the penalized flag, jail and council membership unchanged.

Both calls follow [OIP-19](oip-19.md).
From Bravo, [OIP-36](oip-36.md) permits omission only if the expected call would fail.
Catching a penalty failure inside a successful batch still requires the transaction.

## Rationale

A parent's local round can differ between nodes because it is excluded from the block hash.
The child commits to the certificate used for target selection.
Looking up signers by address preserves participation across changes in bit positions.

## Backwards Compatibility

The child's fork selects the round source and signer filter.
The contract code and parameters at execution determine the counter key, threshold and failure behavior.
The initial settings were 50 reports, divisor 4, a requested slash of `10000 * 10^18` wei and two days of jail.
Later blocks can use different settings.

## Test Cases

| Case | Expected result |
| --- | --- |
| Same proposer misses several rounds | Include the address once in the sorted call. |
| Local round zero and certified round one after Bravo | Consider the round-zero proposer. |
| Three validators | A signature on the sixth certificate excludes the address. One only on the seventh does not. |
| All missed proposers signed recently | No slash call or omission trial. |
| 50th report with the initial settings | Request the slash and jail the operator, subject to the failure rules above. |
| Eligible counts of 20 and 12 at the initial settings | Reduce 20 to 8 and remove the record at 12. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go#L440-L669) derives the targets and constructs both transactions.
The [verification record](../assets/oip-26/verification.md) pins the contract versions and provides replay, signed rotation and penalty tests.

## Implementation and Activation

OIP-26 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
The [Breakpoint installations](oip-21.md) preceded the first PoSA blocks at 34,808,968 on mainnet and 29,365,582 on ZoneZero.

[Historical replay](../assets/oip-26/verification.md#historical-replay) confirmed reports and mitigation on both networks and the ZoneZero certificate transition at block 44,834,406.
Mainnet Bravo activation, deployed client binaries and the complete contract upgrade history remain unverified.
Registration schedules no activation.

## Security Considerations

A missed turn alone cannot establish misconduct.
A certificate proves participation by the listed signers, while other validators may have signed without being included.
An incorrect snapshot can assign a missed turn or a signature to the wrong operator.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
