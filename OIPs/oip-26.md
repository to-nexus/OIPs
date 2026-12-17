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

This proposal records how the reference PoSA client derives offline proposer targets and invokes ValidatorSlash and StakeHub.
It covers both the original round source and the certified round and signer filter introduced at BreakpointBravo.

## Motivation

Penalty targets must be deterministic, and a failed proposal round must not be confused with proof that a validator was disconnected.
Penalty counters, monetary slashing, jail, and peer eligibility have separate effects.

## Specification

### Client Target Selection

Use the system transactions of [OIP-19](oip-19.md), council rules of [OIP-22](oip-22.md), and BLS header profile of [OIP-23](oip-23.md).
When finalizing a PoSA child `C`, let `P` be its parent and `G` its grandparent.
Use the round-robin proposer policy at `P` and the address-sorted validator snapshot at `G`.
The reference produces no targets for an unsupported policy, a missing parent or grandparent, a genesis grandparent, an empty initial set or a zero committed round.
Header validation still applies independently.

Before BreakpointBravo, read the round from `P` itself.
From BreakpointBravo, use the round in the parent certificate carried by `C` under [OIP-53](oip-53.md).
A child for which no certificate applies has no targets under this rule.
A missing required certificate invalidates the header.

Compute the missed proposers for rounds `0` through `parentRound - 1` using the author of `G` as the last proposer.
From BreakpointBravo, apply the following filter before constructing the system transaction.

1. Fix `N` to the number of validators that were authorized to seal `P`.
2. Starting with `C`, scan at most `2N` consecutive headers backwards.
   Stop at the first header without a parent certificate or once every candidate has been excluded.
3. For each certificate, resolve its signer bits against the snapshot immediately before the certified block.
   Remove every occurrence of those signer addresses from the candidates.
   At epoch boundaries the index-to-address mapping can change, but the window length stays fixed.

If the scan cannot retrieve a required ancestor or a nonempty historical validator set, it returns an error before constructing a slash call.
For either fork version, deduplicate remaining addresses and sort them by ascending address bytes before encoding `slashOffline(address[])`.
An empty result requires no slash transaction.

### Contract Counters and Penalties at Breakpoint Installation

The installation registry references ValidatorSlash and StakeHub at `5cbc608bd77ef186120308ec8219a016197efba2`.
ValidatorSlash skips an unregistered or rotated-away validator address.
An already penalized validator is skipped while inactive; when active again its penalized flag is cleared before further counting.
A validator is counted at most once per current block.
At the configured threshold, reset its offline count, invoke `StakeHub.penalizeOffline`, and set the penalized flag.
`slashOffline` does not catch a revert from `penalizeOffline`; such a revert, including StakeHub's refusal to jail its last active validator, reverts the whole call, so no target's counter changes in that block.
The initial threshold is `50`.

StakeHub checks the calling contract and current validator identity, requests a pool slash, deactivates the validator in ValidatorSet, and jails it with a release time set by the configured jail duration.
At or after the release time, the operator must call `unjail()` while meeting the minimum stake.
StakeHub returns without effect for a revoked or unregistered operator.
The referenced initialization values are `10000 * 10^18` wei for the requested slash and two days for jail duration.
These are mutable contract parameters, not claims about current deployed settings or guaranteed amounts recovered from a pool.

### Offline Penalties with cross-contracts v2.0.12

ValidatorSlash tracks reports by operator, counting at most one per block.
Skip unmapped addresses.
For a rotated address, use the retained operator mapping and deactivate the old address if it is still active.
If the operator is already marked penalized, skip an inactive reported address and clear the flag when the reported address is active again.
At the threshold, call `StakeHub.penalizeOffline`.
StakeHub requests the pool slash before applying the [OIP-56 jail checks](oip-56.md#jail-and-release).
A revoked record skips jail but can still incur a slash.
Under [OIP-57](oip-57.md#slashing), the pool consumes staked funds first and then unclaimed payouts in queue order, even after maturity.
The amount recovered can be less than the requested penalty.

If `penalizeOffline` reverts, including when the last active validator is protected, `slashOffline` catches the failure.
The failed call rolls back the pool slash.
ValidatorSlash preserves the count, marks the operator's penalty pending, emits `OfflinePenaltyDeferred` and continues the batch.
A subsequent counted report retries the penalty without incrementing the count.
Anyone may also call `retryOfflinePenalty(operator)`, which uses the current validator address.
A failed explicit retry reverts and leaves the penalty pending.
Success clears the pending flag, resets the count and marks the operator penalized.

### Mitigation and Failure

At a council-period transition where both the parent and the block are PoSA blocks, after reward distribution and before council update, the client queries the slashed list at the parent state.
An empty result or a failed list query causes no mitigation call in the reference path.
Otherwise call `mitigate()`.
With v2.0.12, skip operators reported in the current block and operators with pending penalties.
For each eligible counter subtract `floor(offlineSlashThreshold / mitigateRate)`, saturating at zero and removing cleared records.
The initial mitigation divisor is `4`, giving a reduction of `12` with threshold `50`.

Slash and mitigation use OIP-19's optional-call semantics.
From BreakpointBravo, [OIP-36](oip-36.md) limits omission of these calls to calls that would fail.
A successful `slashOffline` call that records a deferred penalty still counts as a successful call under OIP-36.
Mitigation leaves jail and council membership unchanged.

## Rationale

Deterministic proposer reconstruction gives all clients the same contract input.
Separating counting from contract penalties preserves the historical behavior while making mutable policy and recovery conditions visible.

## Backwards Compatibility

Apply the certificate and signer filter only when BreakpointBravo is active on the child.
The client change leaves the installed contract's counter and jail rules intact.
The v2.0.12 behavior depends on the proxy implementations at the execution block.
Changing target selection, skipped calls, thresholds, or mitigation arithmetic can alter historical state and requires separate activation analysis.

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

These cases define verification work; they are not a report of passing runtime tests.

## Reference Implementation

References to `to-nexus/cross-contracts` are [internal verification sources](../README.md#verification-sources) and require access to the cited repositories.

Reference client: [go-cross v1.5.0 at 496548228](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).

- [Target selection, calls, and mitigation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go).
- [Optional-call finalization](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go).
- [Existing penalty tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus_test.go).
- [Referenced ValidatorSlash](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/ValidatorSlash.sol).
- [Referenced StakeHub](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol).

Implementation checks and their scope are recorded in the separate [verification record](../assets/oip-26/verification.md).

## Implementation and Activation

Target calculation runs in the PoSA finalization path.
[OIP-37](oip-37.md) records the reference BreakpointBravo settings.
Historical contract state determines penalty policy.

This Draft schedules no new activation.
Source settings and implementation presence do not establish historical deployment or the binaries running on a network.

Before advancing beyond Draft:

- Verify historical round authority and target computation against actual committed certificates and validator rotations.
- Pin the pool version and test slash amounts, jail/recovery behavior, mitigation, and reverted calls end to end.

## Security Considerations

A wrong parent round, snapshot, or proposer order can punish the wrong operator.
A missed round is an operational inference, not a cryptographic proof of misconduct.
Pool slash outcomes and jail recovery need separate verification from peer admission.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
