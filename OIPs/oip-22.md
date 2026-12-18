---
oip: 22
title: Stake-Based Validator Council Selection
description: Stake ranking, deterministic council selection, and validator epoch publication for Istanbul PoSA.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 19, 21
---

# OIP-22: Stake-Based Validator Council Selection

## Abstract

Istanbul PoSA elects a council from staked validators at time-based intervals.
Epoch headers publish the addresses and BLS keys that authorize subsequent blocks.

## Motivation

A stake change, a contract update and a change of signing authority can occur in different blocks.
Clients must agree on which state to read and which validators authorize the transition itself.

## Specification

### Activation and State Inputs

These rules describe go-cross v1.5.0.
[Backwards Compatibility](#backwards-compatibility) covers the earlier ZoneZero implementation.

PoSA requires a non-genesis block, active London and Breakpoint rules, an Istanbul PoSA configuration and a timestamp of at least `breakpointTime + 1`.
The [installation boundary](oip-21.md) and PoSA activation are separate predicates.
If the boundary block lands exactly at the configured time, PoSA starts with its child.
If it lands later, both predicates can hold in the same block.
In that case the [boundary proposer](oip-34.md#activation-conditions) already needs a BLS key in the parent snapshot.

For an election at height `H`, read `StakeHub.getValidators(0, 0)` and `maxCouncil()` at height `H - 1`.
Use the returned voting power, validator address, BLS key and creation time for each candidate.
At mainnet Breakpoint, StakeHub assigned zero power to revoked, jailed, suspended, blacklisted and under-staked validators.
For eligible candidates, only the [staked balance](oip-57.md#account-balances) counts.
[Registration or rotation](oip-55.md) alone does not change the signing snapshot.

### Council Algorithm

1. Reject a failed read, an empty candidate list, a zero council limit or a mismatch between the reported count and the address, key or power counts.
2. Normalize each key to 48 bytes by keeping the last 48 bytes or padding on the left with zeros.
   Rank by descending power, then ascending creation time, then ascending address bytes.
3. Take at most `maxCouncil` entries and discard zero-power entries.
   Reject an empty result.
4. Sort the winners by ascending address bytes, keeping each key with its address.

When both parent and child use PoSA and a council period changes, submit these pairs to `ValidatorSet.updateValidators` during finalization as a mandatory [OIP-19 system transaction](oip-19.md).
The contract version determines which winners become active.
The original Breakpoint contracts activated the distinct submitted pairs.
The [v2.0.12 rules](oip-56.md#council-updates-and-signing-duties) additionally filter suspended winners, preserve same-block deactivations and defer replacement if no winner can serve.

### Breakpoint Boundary

The parent snapshot authorizes the boundary block.
When applying that block, replace the snapshot with the configured PoSA addresses and normalized keys, retaining the current set if the configuration supplies none.
Discard pending votes and tallies and ignore the boundary header's vote.
This step takes precedence over epoch replacement when both conditions hold.

### Periods and Epochs

A period changes when `parentTime != 0` and `floor(parentTime / P) != floor(blockTime / P)`.
An epoch occurs when `H mod E == 0`.
A zero setting defaults to `P = 86400` seconds or `E = 300` blocks.

| PoSA block | Source of the header's address and key lists |
| --- | --- |
| Non-epoch block | Both lists MUST be empty, even if the council changes. |
| Epoch and period change with a PoSA parent | Compute the election from the parent's StakeHub before finalization. |
| Any other epoch | Read `ValidatorSet.getActiveValidators()` from the parent. |

On the ValidatorSet path, reject unequal list lengths, keys other than 48 bytes and call errors other than missing code.
Sort the pairs by ascending address bytes.
When code is missing or the active list is empty, the producer copies the parent snapshot's sorted pairs.
For a nonempty contract result or election, verification compares both lists exactly.
On the snapshot fallback, v1.5.0 compares addresses only during epoch verification.
Snapshot application checks that the address and key counts agree.

The outgoing snapshot authorizes the epoch block.
The epoch header's nonempty pairs replace the snapshot for the next block.
Other PoSA headers retain the current set and header votes have no effect.
Changes during finalization cannot revise an already prepared header.
[Offline reports](oip-26.md#client-target-selection) use the snapshot that authorized the parent, even when the child uses a new set.
[Peer eligibility](oip-28.md) alone grants no signing authority.

## Rationale

A stable ranking resolves ties at the last seat.
Sorting the selected pairs by address gives every client the same validator indices for [BLS commits](oip-23.md).
When both boundaries coincide, reading the parent's ValidatorSet would publish the previous council.

## Backwards Compatibility

The original ZoneZero StakeHub returned no creation times and did not apply mainnet's separate minimum-stake check in `getValidators`.
Its client ranked by power alone before sorting the selected pairs by address.
It skipped an empty candidate list and prepared epochs from ValidatorSet without a separate rule for coincident elections.
Use the historical implementation for those blocks.
Neither the later client rules nor the v2.0.12 contract behavior establish when a network adopted them.

## Test Cases

| Case | Expected result |
| --- | --- |
| Equal power at the cutoff | Prefer the earlier creation time, then the lower address. |
| Zero-power entry or empty election | Exclude the entry and reject an election with no winners. |
| Period change at an epoch | Prepare and verify the parent-state election, even if the contract later defers replacement. |
| Key rotation | Reject the previous key when the election publishes the new one. |
| Empty active list | Prepare the parent snapshot's pairs. |
| Breakpoint transition | Install configured pairs and clear pending votes. |
| Epoch replacement | Authorize the epoch with the outgoing set and its child with the published set. |

## Reference Implementation

The reference client is [go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go).
The reference for ZoneZero's first election is [revision `bbfcdb4`](https://github.com/to-nexus/go-cross/blob/bbfcdb49559801ed8a5bcefa3a312359897489aa/consensus/istanbul/engine/consensus.go).
The [verification record](../assets/oip-22/verification.md) links the contract versions, implementation reviews and reproducible tests.

## Implementation and Activation

OIP-22 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archive checks](../assets/oip-22/verification.md#archive-checks) on 2026-12-17 confirmed the first PoSA block, first epoch and first council update on each network.

| Network | First PoSA block | First PoSA epoch | First council update |
| --- | --- | --- | --- |
| ONEchain mainnet | 34,808,968 | 34,809,000 | 34,884,567 |
| ZoneZero | 29,365,582 | 29,365,800 | 29,441,180 |

The first updates retained the same members.
The [OIP-23 archive checks](../assets/oip-23/verification.md#archive-checks) verified later membership changes on both networks and the new sets' authority starting with each epoch's child.
Deployed binaries, minimum compatible releases and the activation of later revisions remain unverified.
Registration schedules no new activation.

## Security Considerations

Using the wrong state height or a different tie-break changes block authority.
The client expects a creation time for each candidate and relies on the contract for valid registered keys.
The fallback address check alone cannot establish that the published keys match the parent snapshot.
Outgoing validators remain responsible for signing until the replacement takes effect.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
