---
oip: 23
title: BLS Istanbul Consensus and Header Extensions
description: Aggregate BLS commit seals, signer bitsets, and epoch key commitments for Istanbul PoSA.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 5, 6, 7, 22
---

# OIP-23: BLS Istanbul Consensus and Header Extensions

## Abstract

Istanbul PoSA replaces individual ECDSA commit seals in the header with one aggregate BLS signature and a signer bitset.
Epoch headers publish the keys for the next block.

## Motivation

Aggregated signatures reduce committed-seal size but require an unambiguous mapping from a bit to an authorized validator key.
Header encoding and hash filtering must preserve historical block identities.

## Specification

### Scope and Extra Data

Apply these rules when the block satisfies the [OIP-22 PoSA predicate](oip-22.md#activation-and-state-inputs).
Earlier blocks use the [OIP-5](oip-5.md) ECDSA rules even when a decoder accepts trailing fields.

The first six RLP elements retain the OIP-5 field order.
`committedSeals` holds the aggregate after commitment and `randomReveal` holds the [OIP-24](oip-24.md) 96-byte BLS signature.
The remaining fields are ordered as follows.

| Position | Field | Encoding |
| --- | --- | --- |
| 7 | `signersBitset` | Unsigned 64-bit words. Bit `i` counts from the low bit at offset `i mod 64` in word `floor(i / 64)`. |
| 8 | `signers` | Ordered list of 48-byte compressed BLS public keys at an epoch boundary. |
| 9 | `parentCommit` | Parent certificate when required by [OIP-53](oip-53.md). |

Emit positions 7 and 8 together if either list is present (even empty) or a certificate follows.
Encode an empty position as `0xc0`.
The encoder therefore produces eight elements for a sealed PoSA header without a parent certificate and nine with one.
Decoders also accept seven elements, treating the missing `signers` as empty.
The epoch and parent certificate checks still apply.

### Commit Messages

The [OIP-7 COMMIT](oip-7.md#signing-and-authorization) carries the sequence, round, proposal digest and individual BLS seal.
The outer ECDSA signature authenticates the sender and covers all four fields.
For the current prepared view, match the digest to the proposal's block hash and verify the inner seal against the sender's snapshot key and the round-specific signing hash.
Count each sender once.
Header assembly MUST reject repeated signer indices before aggregating the seals.

### Commit Verification

Use BLS12-381 with 48-byte compressed G1 public keys, 96-byte compressed G2 signatures and domain separation tag `BLS_SIG_BLS12381G2_XMD:SHA-256_SSWU_RO_POP_`.
For a committed PoSA header, apply the following checks.

1. Require exactly one signature in `committedSeals`.
2. Sort the parent snapshot's validator and key pairs by ascending validator address bytes.
   Resolve each set bit against this order.
   Rebuild the words from the selected indices and require an exact match, rejecting empty selections, unknown bits and excess words.
3. Require the [OIP-6 quorum](oip-6.md#validator-set-and-quorum) of at least `ceil(2N / 3)` distinct validators from a snapshot of size `N`.
4. Decode the selected keys and signature and require `FastAggregateVerify` to succeed over the 32-byte signing hash for the committed round.
   Reject malformed encodings.

At non-epoch heights, both validator-address and signer-key lists MUST be empty.
This check also applies to unsealed proposals.
At an epoch, producers MUST publish the pairs specified by the [OIP-22 epoch rules](oip-22.md#periods-and-epochs).
The outgoing snapshot authorizes the epoch block and the published set authorizes its child.

### Hash Commitments

For header `H`, let `F(H, r)` clear the current seals and signer bits and set the round to `r`.
The original digest prefix also removes signer keys, leaving six elements.
[OIP-35](oip-35.md) retains the epoch keys under digest version 2.

```text
blockHash(H)   = keccak256(RLP(F(H, 0)))
sealHash(H, r) = keccak256(RLP(F(H, r)))
```

From BreakpointBravo, include the [OIP-53 certificate](oip-53.md) exactly when the parent was PoSA.
Both hashes preserve its round, signer bits and signature.
Verify it against the parent's signing set independently of the child's seals.

## Rationale

The bitset keeps aggregate signers tied to snapshot authority.
The current block's seals and signer bits stay outside its hash because validators assemble them after fixing the block content.

## Backwards Compatibility

Six-element decoders cannot validate PoSA headers.
Eight-element decoders need OIP-53 support before the first mandatory parent certificate.

## Test Cases

| Case | Expected result |
| --- | --- |
| Quorum of distinct authorized signers | Accept a valid aggregate certificate. |
| Duplicate signer during aggregation | Reject. |
| Unknown bit or extra noncanonical word | Reject the bitset. |
| Correct signature from too few selected validators | Reject for insufficient quorum. |
| Seven-element extra-data when OIP-53 requires no certificate | Decode with an empty signer-key list, then apply the bitset, certificate, and epoch-list checks. |
| Child of a PoSA epoch block under Bravo | Verify the parent with the outgoing set and the child with the new snapshot. |
| Original-prefix historical header | Exclude signer keys from the filtered hash. |
| BLS inner seal with an invalid outer message signature | Reject the consensus message. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L621-L733) verifies aggregate seals.
The [verification record](../assets/oip-23/verification.md) includes a signed round-2 header, COMMIT message tests and independent aggregate checks.

## Implementation and Activation

OIP-23 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archived headers](../assets/oip-23/verification.md#archive-checks) show the transition from individual ECDSA seals to a BLS aggregate and later changes in signing authority.

| Network | Last ECDSA block | First BLS block | Sampled rotation epoch | First block using the new set |
| --- | ---: | ---: | ---: | ---: |
| Mainnet | 34,808,967 | 34,808,968 | 35,575,800 | 35,575,801 |
| ZoneZero | 29,365,581 | 29,365,582 | 31,168,500 | 31,168,501 |

The checks did not identify deployed binaries or the adoption dates of later verifier changes.
Registration schedules no new activation.

## Security Considerations

Fast aggregate verification relies on proof of possession for each key.
Distinct signer indices alone cannot establish key ownership or uniqueness.
When an operator registers or replaces a BLS key, StakeHub verifies the [OIP-55 proof of possession](oip-55.md#bls-proof-of-possession) through [OIP-27](oip-27.md).
ECDSA authorization covers only the consensus address.
The [initial keys](../assets/oip-24/verification.md#signer-registration) come from network configuration and enter StakeHub without a registration proof.
A valid aggregate over the wrong round or key list is not a valid block certificate.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
