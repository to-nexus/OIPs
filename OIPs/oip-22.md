---
oip: 22
title: Stake-Based Validator Council Selection
description: Stake ranking, deterministic council selection, and validator epoch publication for Istanbul PoSA.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Core
created: 2026-10-29
requires: 19, 21
---

# OIP-22: Stake-Based Validator Council Selection

## Abstract

This proposal specifies how Istanbul PoSA derives its active council from StakeHub and publishes validator addresses and BLS keys at validator epochs.
It distinguishes council selection from peer eligibility.

## Motivation

Stake, registration, council membership, and the validator snapshot change at different points.
Clients need identical ranking and boundary rules to agree on which validators authorize a block.

## Specification

### Activation and State Inputs

PoSA is active only when the block number is at least `1`, London is active, Istanbul PoSA configuration exists, and the timestamp is at least `breakpointTime + 1`.
The Breakpoint installation boundary and the first PoSA block are therefore separate conditions.
Read `StakeHub.getValidators(0, 0)` and `maxCouncil()` from parent state.
Each entry supplies a validator address, BLS key, voting power and creation time.

- [OIP-55](oip-55.md) registration and rotation set the current address and key without updating the consensus snapshot.
- Inactive validators and those below minimum stake have zero power.
  [OIP-56](oip-56.md#activity-and-membership) defines inactivity in cross-contracts v2.0.12.
- Only staked balances in the [OIP-57 pool](oip-57.md#account-balances) count toward power.
  Exclude unbonding payouts and uncompounded rewards.

### Council Algorithm

Reject an empty candidate result or a zero maximum council size.
Sort candidates by descending power, then ascending creation time, then ascending validator-address bytes.
Take at most `maxCouncil` entries and discard zero-power entries.
Reject an empty selected result.
Sort the selected entries by ascending validator address, preserving each address/key pairing.
At a council-period transition with both blocks under PoSA, submit the result to `ValidatorSet.updateValidators` through [OIP-19](oip-19.md).

Earlier transactions in the update block can affect which winners serve.
Under [OIP-56](oip-56.md#council-updates-and-signing-duties), ValidatorSet skips suspended winners without backfilling seats and preserves same-block deactivations.
If no winner can serve, it keeps the current membership.

### Breakpoint Boundary

At the block where the Breakpoint predicate first holds, the validator snapshot replaces its validator set with the configured PoSA validators and BLS keys, or keeps its current list when none are configured.
The same block discards pending votes and tallies, and its header vote is not applied.
From the first PoSA block, header votes are no longer read, and the validator set changes only through epoch headers.
ValidatorSet keeps the [OIP-21](oip-21.md) initial membership until the first council update.

### Periods and Epochs

A council period changes when `parentTime != 0` and `floor(parentTime / P) != floor(blockTime / P)`.
The reference uses `86400` seconds for a zero `P`.
An epoch occurs when `blockNumber mod E == 0`, with a fallback of `E = 300` blocks.

Preparation and verification MUST derive epoch headers from the same parent state.

| Condition | Header contents |
| --- | --- |
| Non-epoch PoSA block | Empty address and signer-key lists. |
| Epoch coinciding with a council transition and a PoSA parent | Run the council algorithm on the parent's StakeHub state. |
| Other epoch | Read the parent's active ValidatorSet. Check equal address and key counts and 48-byte keys, then sort pairs by address. |

On the ValidatorSet path, missing code or an empty active list means the header MUST repeat the parent snapshot's addresses and keys unchanged.
The epoch header determines the next consensus snapshot.
Suspension or deactivation during finalization can change the installed council without changing that header.
Consensus keys follow byte-sorted addresses, and peer eligibility alone grants no vote.

## Rationale

A deterministic tie-break and stable address order keep selection and BLS bitsets consistent.
Precomputing at coincident boundaries prevents the header from publishing the council that is about to be replaced.

## Backwards Compatibility

Validator changes by header vote, specified in [OIP-6](oip-6.md), end at the Breakpoint boundary when PoSA is configured.
This Draft does not change how blocks before that boundary are validated and requires no new deployment.

## Test Cases

| Case | Expected result |
| --- | --- |
| Equal stake and different creation times | Select the older entry first. |
| Equal stake and creation time | Break the tie by ascending validator address. |
| Zero-power candidate or zero council size | Exclude zero-power entries; reject a zero size or empty selection. |
| Epoch coincides with council rollover | Prepare and verify the same recomputed council from parent state. |
| Every winner enters maintenance before the update under OIP-56 | Emit `ValidatorSetUpdateDeferred` and keep the current membership. A coincident epoch header still uses the parent-state election. |
| Non-epoch PoSA header carries a validator list | Reject under the PoSA header rules. |
| ValidatorSet returns no active validators at an epoch | Publish the parent snapshot's addresses and keys unchanged. |
| Breakpoint boundary block | Replace the snapshot with the configured PoSA validators and keys and discard pending votes. |

## Reference Implementation

References to `to-nexus/cross-contracts` are [internal verification sources](../README.md#verification-sources) and require access to the cited repositories.

The reference client is [go-cross at revision 4c0838f](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156).

- [Council computation and contract reads](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/consensus.go).
- [Epoch header preparation](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go).
- [Snapshot replacement at the boundary and at epochs](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/backend/engine.go).
- [Periods and defaults](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/config.go).
- [Existing council and coincident-boundary tests](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/consensus_test.go).
- [StakeHub source recorded by the installation registry](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol).

See the [verification record](../assets/oip-22/verification.md) for tested cases and limits.

## Implementation and Activation

The baseline network PoSA presets specify a council period of 86400 seconds and validator epochs of 300 blocks.
Contract parameters such as maximum council size and minimum stake are read from state and must not be inferred from current source defaults for historical blocks.

Deployed versions and historical activation remain unverified.

The following checks remain before advancing beyond Draft.

- Verify snapshot activation at every epoch and the first PoSA blocks with the installed contract bytecode.
- Record registration, jail, and rotation vectors, including malformed or mismatched returned arrays.

## Security Considerations

Selection from a different state height or a different tie-break changes block authority.
Address rotation, jail status, and BLS key registration must preserve the distinction between operator identity, consensus address, and signing key.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
