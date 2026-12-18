---
oip: 33
title: Beacon Interface Adaptations for Istanbul
description: Withdrawals, parent beacon roots, and execution-request commitments without an Ethereum consensus layer.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 4, 5
---

# OIP-33: Beacon Interface Adaptations for Istanbul

## Abstract

Istanbul blocks carry an empty withdrawals list and a zero parent beacon root from Cancun.
Prague adds a commitment to an empty sequence of execution requests.
These fields preserve block encoding compatibility without enabling Beacon validator operations.

## Motivation

The absence of a list and the presence of an empty list have different block encodings.
Clients also need to distinguish a required header field from a system call that would normally supply or consume its value.

## Specification

### Header and Body Profile

[OIP-4](oip-4.md) and [OIP-5](oip-5.md) govern Istanbul header verification and finalization.
For non-genesis blocks, clients MUST enforce the following fields at the block's timestamp.

| Active forks | `withdrawalsRoot` | Body `withdrawals` | `parentBeaconBlockRoot` | `requestsHash` |
| --- | --- | --- | --- | --- |
| Before Cancun | Absent | Absent | Absent | Absent |
| Cancun before Prague | Empty trie root | Empty list | 32 zero bytes | Absent |
| Prague | Empty trie root | Empty list | 32 zero bytes | Empty requests hash |

An Istanbul schedule with Prague MUST activate Cancun no later than Prague.
When the timestamps coincide, the first Cancun block uses the Prague row.

The empty withdrawals root is the [EIP-4895](https://eips.ethereum.org/EIPS/eip-4895) trie root for zero withdrawals.
The body MUST encode the empty list as RLP `0xc0` when the root is present.
When the root is absent, the body MUST omit the list entirely.

If Shanghai is active at genesis, the genesis block includes the empty withdrawals root and list even before Cancun, as described in [OIP-17](oip-17.md) and [OIP-18](oip-18.md).
The parent beacon root and requests hash follow their respective fork times at genesis.

### Processing Adaptations

Istanbul execution MUST NOT credit Beacon withdrawals or produce validator requests from [deposits](https://eips.ethereum.org/EIPS/eip-6110), [withdrawal requests](https://eips.ethereum.org/EIPS/eip-7002) or [consolidations](https://eips.ethereum.org/EIPS/eip-7251).
From Prague, full validation MUST compare `requestsHash` with the [EIP-7685](https://eips.ethereum.org/EIPS/eip-7685) hash of the empty request sequence, SHA-256 of the empty byte string.

The zero [EIP-4788](https://eips.ethereum.org/EIPS/eip-4788) field supplies no Beacon history.
The reference client skips the automatic BeaconRoots call for this value.
Prague still records the parent execution block hash under [OIP-31](oip-31.md).
These rules govern automatic processing and place no restriction on ordinary calls to the same addresses.

## Rationale

The fixed commitments let clients verify a block without consulting an external validator set or a Beacon chain.

## Backwards Compatibility

Decoders must distinguish the Shanghai genesis exception from ordinary pre-Cancun blocks.
The public networks activate Cancun and Prague together, but clients supporting separate activations must evaluate both predicates.

## Test Cases

| Case | Expected result |
| --- | --- |
| Shanghai genesis before Cancun, then block 1 before Cancun | Encode the empty withdrawals list only at genesis. |
| Ordinary pre-Cancun block with a withdrawal root, an empty list or a parent beacon root | Reject each independently. |
| Cancun block with a missing or incorrect withdrawal root, a missing or nonempty list, or a missing or nonzero parent beacon root | Reject. |
| Requests hash present before Prague or absent from Prague | Reject the header. |
| Prague block with a hash for a nonempty request sequence | Reject during full execution validation. |
| Prague block with the correct commitments | Retain the parent hash call and produce no Beacon requests. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L413-L447) checks the header fields.
The [block validator](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/block_validator.go) checks the withdrawals list and the execution result.
The [verification record](../assets/oip-33/verification.md) includes exact values, import tests and reproduction steps.

## Implementation and Activation

OIP-33 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archive checks](../assets/oip-33/verification.md#archive-checks) confirmed the transition at mainnet block 34,808,967 and ZoneZero block 29,365,581.
In the [historical replay](../assets/oip-33/verification.md#implementation-review), earlier clients called the empty BeaconRoots address at activation.
The deployed binaries and the date clients began skipping that call remain unverified.
Registration schedules no new activation.

## Security Considerations

Validator authorization comes from Istanbul seals.
A header or proposal check can accept a present but incorrect requests hash.
Only full validation checks the commitment against the execution result.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
