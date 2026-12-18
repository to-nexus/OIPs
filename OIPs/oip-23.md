---
oip: 23
title: BLS Istanbul Consensus and Header Extensions
description: Aggregate BLS commit seals, signer bitsets, and epoch key commitments for Istanbul PoSA.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Core
created: 2026-10-29
requires: 5, 6, 7, 22
---

# OIP-23: BLS Istanbul Consensus and Header Extensions

## Abstract

Istanbul PoSA replaces individual ECDSA commit seals with one aggregate BLS signature.
Epoch headers publish the signer keys that [OIP-35](oip-35.md) binds to the block hash from BreakpointBravo.

## Motivation

Aggregated signatures reduce committed-seal size but require an unambiguous mapping from a bit to an authorized validator key.
Header encoding and hash filtering must preserve historical block identities.

## Specification

### Scope and Extra Data

At [OIP-22](oip-22.md) PoSA activation, the following rules replace the [OIP-5](oip-5.md) definitions of `committedSeals` and `randomReveal` and the individual seals in [OIP-6](oip-6.md).
The OIP-6 quorum and [OIP-7](oip-7.md) message protocol still apply.
Earlier blocks retain the base ECDSA rules even when a decoder accepts trailing fields.

The first six RLP elements follow OIP-5 with the 96-byte BLS `randomReveal` from [OIP-24](oip-24.md).
The remaining fields are ordered as follows.

| Position | Field | Encoding |
| --- | --- | --- |
| 7 | `signersBitset` | Unsigned 64-bit words. Bit `i` counts from the low bit at offset `i mod 64` in word `floor(i / 64)`. |
| 8 | `signers` | Ordered list of 48-byte compressed BLS public keys at an epoch boundary. |
| 9 | `parentCommit` | Parent certificate when required by [OIP-53](oip-53.md). |

Emit positions 7 and 8 together if either list is present (even empty) or a certificate follows.
Encode an empty position as `0xc0`.
A sealed PoSA header has eight elements without a certificate and nine with one.
Decoders also accept seven elements, treating the missing `signers` as empty.
When a certificate is required, validation rejects both shorter forms.

### Commit Verification

A PoSA committed header contains exactly one aggregate signature in `committedSeal`.
Resolve the bitset against the authorizing snapshot in ascending validator-address order.
Rebuild the words from recognized bits and require an exact match, rejecting empty selections, unknown bits and excess words.
The selected distinct validator count MUST satisfy the inherited quorum threshold.
Verify the aggregate signature over the filtered header hash with the committed round using the selected BLS keys.
Reject malformed keys, malformed signatures, or unsuccessful aggregate verification.
Signatures use the BLS12-381 ciphersuite with domain separation tag `BLS_SIG_BLS12381G2_XMD:SHA-256_SSWU_RO_POP_`, with 48-byte G1 public keys and 96-byte G2 signatures.
The certificate is checked with same-message fast aggregate verification, which is secure only if every key in the authorizing snapshot has a verified proof of possession.
At non-epoch heights, both validator-address and signer-key lists MUST be empty.
At an epoch, producers MUST publish the pairs specified by the [OIP-22 epoch rules](oip-22.md#periods-and-epochs).
The outgoing snapshot authorizes the epoch block and the published set authorizes its child.

The COMMIT message retains its sequence, round, digest, and seal payload and its outer ECDSA message signature.
Its inner commit seal uses BLS in the PoSA profile and is checked for the source validator before being counted.
Header assembly rejects duplicate signer indices before aggregating the inner seals.

### Hash Commitments

Clear the current seals and signer bits in both hashes.
Use round zero for the block hash and the committed round for the signing hash.
The original OIP-24 prefix also clears signer keys, leaving six elements.
OIP-35 retains the keys.

From BreakpointBravo, include the OIP-53 certificate exactly when the parent was PoSA.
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

The reference client is [go-cross v1.5.0 at 496548228](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).

- [Extra-data and hash filtering](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go).
- [Seal verification and assembly](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go).
- [Commit messages](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/core/commit.go).
- [BLS backend](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/crypto/bls/bls.go).
- [Existing BLS seal and bitset tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine_test.go).

See the [verification record](../assets/oip-23/verification.md) for tested cases and limits.

## Implementation and Activation

BLS commit verification is selected by `IsIstanbulPoSA`.
The cryptographic backend is the blst implementation pinned through Prysm v5.3.2.

[Archive checks](../assets/oip-22/verification.md#archive-checks) verified BLS commits on the first PoSA blocks, mainnet 34,808,968 and ZoneZero 29,365,582, and on selected later blocks.
Deployed client versions and the activation of later verification changes remain unverified.
This Draft schedules no activation.

The following checks remain before advancing beyond Draft.

- Extend the [OIP-27 signature vectors](../assets/oip-27/verification.md#independent-vectors) to a committed header hash, round and signer bitset.
- Run activation, council-rotation, message, and full-header verification tests against the same snapshot.

## Security Considerations

Rogue keys, duplicate keys, malformed encodings, and incorrect snapshot selection can undermine aggregate verification.
When an operator registers or replaces a BLS key, StakeHub verifies the [OIP-55 proof of possession](oip-55.md#bls-proof-of-possession) through [OIP-27](oip-27.md).
ECDSA authorization covers only the consensus address.
Keys supplied by network configuration are trusted by that configuration.
A valid aggregate over the wrong round or key list is not a valid block certificate.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
