---
oip: 26
title: Offline Validator Penalties and Mitigation
description: Offline proposer selection, penalty calls, jail integration, and periodic counter mitigation.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Core
created: 2026-10-29
requires: 19, 22, 23
---

# OIP-26: Offline Validator Penalties and Mitigation

## Abstract

Istanbul PoSA identifies missed proposers during finalization.
BreakpointBravo uses a certified round and excludes recent signers.
ValidatorSlash and StakeHub apply the penalty rules in force at execution.

## Motivation

Every client must derive the same slash call from a missed round.
The report records a missed proposal, which alone cannot establish why a validator missed its turn.

## Specification

### Client Target Selection

For a PoSA child `C` with parent `P` and grandparent `G`, derive [OIP-19](oip-19.md) slash targets from the [OIP-22](oip-22.md) snapshot at `G` and the [OIP-23](oip-23.md) commit data.

| Fork at `C` | Source of `parentRound` |
| --- | --- |
| Before BreakpointBravo | The round stored in `P`. |
| From BreakpointBravo | The [OIP-53](oip-53.md) certificate in `C`. If no certificate applies, there are no targets. A missing required certificate invalidates the header. |

Target selection returns no candidates for an unsupported proposer policy, missing `P` or `G`, genesis `G`, an empty initial set or a zero round.
Header validation still applies.

Using the round-robin policy at `P`, the address-sorted snapshot at `G` and the author of `G` as last proposer, list the proposers for rounds `0` through `parentRound - 1`.
From BreakpointBravo, filter this list before constructing the call.

1. Fix `N` to the number of validators authorized to seal `P`.
2. Scan up to `2N` consecutive headers backwards from `C`.
   Stop at the first missing certificate or when no candidates remain.
3. Resolve each certificate's bits against the snapshot immediately preceding the certified block.
   Remove all occurrences of each signer by address, even if indices change at an epoch boundary.

Fail the scan if a required ancestor or nonempty historical set is unavailable.
On either side of the fork, deduplicate the remaining addresses and sort by ascending bytes for `slashOffline(address[])`.
Skip the call for an empty result.

### Contract Counters and Penalties at Breakpoint Installation

The registry pins ValidatorSlash and StakeHub to `5cbc608bd77ef186120308ec8219a016197efba2`.
ValidatorSlash skips unregistered and rotated-away addresses and counts each validator at most once per block.
After a penalty, it skips inactive validators and clears the penalized flag on renewed activity.

At the threshold, reset the count, call `StakeHub.penalizeOffline` and mark the validator penalized.
A revert, including refusal to jail the last active validator, rolls back the entire `slashOffline` batch.

StakeHub checks the caller and current validator identity and skips revoked or unregistered operators.
It requests a pool slash, deactivates the validator in ValidatorSet and imposes jail.
After the jail duration elapses, the operator must meet minimum stake and call `unjail()`.

Initial values are 50 reports, a requested slash of `10000 * 10^18` wei and two days in jail.
These parameters can change, and the pool may recover less than requested.

### Offline Penalties with cross-contracts v2.0.12

ValidatorSlash counts each operator at most once per block.
Skip unmapped addresses.
For a rotated address, follow the retained mapping and deactivate the old address if still active.
For a penalized operator, skip inactive addresses and clear the flag when the reported address is active again.

At the threshold, `StakeHub.penalizeOffline` requests an [OIP-57 slash](oip-57.md#slashing) before the [OIP-56 jail checks](oip-56.md#jail-and-release).
The pool takes stake first, then unclaimed payouts in queue order regardless of maturity, up to the available amount.
Revocation prevents jail but still permits a slash.

| Outcome | Effect |
| --- | --- |
| `penalizeOffline` reverts, including last-validator protection | Roll back the pool slash, preserve the count, mark the penalty pending, emit `OfflinePenaltyDeferred` and continue the batch. |
| Another counted report arrives while pending | Retry without incrementing the count. |
| Anyone calls `retryOfflinePenalty(operator)` | Use the current validator address. Failure reverts the retry and leaves the penalty pending. |
| Penalty succeeds | Clear the pending flag, reset the count and mark the operator penalized. |

### Mitigation and Failure

At a council transition with both blocks under PoSA, query the parent's slashed list after reward distribution and before the council update.
Call `mitigate()` only if the query succeeds with a nonempty list.

Version 2.0.12 skips operators reported in the current block and those with pending penalties.
Reduce each eligible counter by `floor(offlineSlashThreshold / mitigateRate)`, saturating at zero and removing cleared records.
The initial threshold of `50` and divisor of `4` give a reduction of `12`.
Mitigation leaves jail and council membership unchanged.

Both calls follow OIP-19.
From BreakpointBravo, [OIP-36](oip-36.md) permits omission only on failure.
A successful `slashOffline` that defers a penalty still requires a transaction.

## Rationale

Reconstructing proposers fixes the contract input independently of mutable penalty parameters.
Deferral lets the batch retain other reports when one operator cannot be penalized.

## Backwards Compatibility

The child's fork selects the round source and signer filter.
Proxy implementations at execution determine counters, mitigation and jail.
Changes to either set of rules can alter historical state and require separate activation analysis.

## Test Cases

| Case | Expected result |
| --- | --- |
| Parent round zero | No offline target call. |
| One address appears in several missed rounds | Include it once in the sorted target array. |
| Local parent round differs from the verified certificate | From Bravo, use the round in the child. |
| Three validators, missed proposer signed only the sixth certificate counting backwards from the child | Exclude that proposer. A signature only on the seventh does not qualify. |
| Epoch change inside the window | Match signers by address using the snapshot for each certified block. |
| Every missed proposer signed in the window | Expect no slash transaction. |
| Counter 49 with threshold 50 | The next counted event invokes the configured penalty and resets the count, unless the penalty call reverts. |
| Penalty would jail the last active validator at `5cbc608` | The slash call reverts and no counter changes in that block. |
| Same penalty with v2.0.12 | Keep the report pending. After another validator returns, a successful retry applies the penalty once. |
| Counter 20 with threshold 50 and divisor 4 | Mitigation leaves 8. |
| Counter 12 with the same settings | Mitigation removes the cleared counter record. |
| Rotated-away validator address | Skip it at `5cbc608`. At v2.0.12 resolve the retained operator mapping. |

## Reference Implementation

References to `to-nexus/cross-contracts` are [internal verification sources](../README.md#verification-sources) and require access to the cited repositories.

The reference client is [go-cross v1.5.0 at 496548228](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).

- [Target selection, calls, and mitigation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go).
- [Optional-call finalization](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go).
- [Existing penalty tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus_test.go).
- [Referenced ValidatorSlash](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/ValidatorSlash.sol).
- [Referenced StakeHub](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol).

See the [verification record](../assets/oip-26/verification.md) for tested cases and limits.

## Implementation and Activation

PoSA finalization uses the [OIP-37](oip-37.md) BreakpointBravo settings for target selection.

This Draft schedules no activation.
Deployed versions and activation history remain unverified.

The following checks remain before advancing beyond Draft.

- Verify historical round authority and target computation against actual committed certificates and validator rotations.
- Pin the pool version and test slash amounts, jail/recovery behavior, mitigation, and reverted calls end to end.

## Security Considerations

A wrong parent round, snapshot, or proposer order can punish the wrong operator.
A missed round is an operational inference, not a cryptographic proof of misconduct.
Pool slash outcomes and jail recovery need separate verification from peer admission.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
