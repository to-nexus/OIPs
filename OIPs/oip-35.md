---
oip: 35
title: Istanbul Digest V2
description: BreakpointBravo changes the Istanbul digest prefix and binds epoch signer keys to both header hashes.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 8, 23, 24
---

# OIP-35: Istanbul Digest V2

## Abstract

From BreakpointBravo, Istanbul headers use a new `mixDigest` prefix and include epoch BLS signer keys in both the block hash and the commit-signing hash.

## Motivation

The original hash filter discarded the keys published by an epoch header.
Reordering them left both hashes unchanged.
Version 2 binds the ordered keys to the header that publishes them.

## Specification

### Activation

Use version 2 for a non-genesis block if London is active, `breakpointBravoTime` is set and the block timestamp is at least that value.
Otherwise use the original prefix, including at genesis.
This decision is independent of PoSA.

### Mix Digest Prefix

| Version | First 16 bytes of `mixDigest` |
| --- | --- |
| Original | `0x43726f737320497374616e62756c2e20` |
| Version 2 | `0x43726f737320497374616e62756c2e32` |

For PoSA, derive the last 16 bytes under [OIP-24](oip-24.md#digest-construction), using the parent's tail even across the transition.
For ECDSA, use the first 16 bytes of the [OIP-8 reveal hash](oip-8.md#header-mix-digest) without parent mixing.
For every non-genesis header, validators MUST recompute and compare all 32 bytes.
`PREVRANDAO` returns `keccak256(mixDigest)`, including the prefix.

### Signer-Key Commitment

Apply the [OIP-23 hash filter](oip-23.md#hash-commitments) using the header's own digest version.
Clear the current seals and `signersBitset`.
Set the round to zero for the block hash or to the signing round for the commit-signing hash.
Treat an absent or empty `signers` list as having no keys.

| Prefix and fields | Filtered extra data |
| --- | --- |
| Original prefix | Six elements. Omit signer keys. |
| Version 2 with neither keys nor a certificate | Six elements. |
| Version 2 with keys only | Eight elements. Append the empty list `0xc0` and the ordered keys. |
| Version 2 with a parent certificate | Nine elements. Append `0xc0`, the ordered keys or `0xc0`, and the complete certificate. |

For an [OIP-53 parent certificate](oip-53.md), use the parent's prefix and the certified round to compute its signing hash.
The first version 2 block can therefore certify an original-prefix parent.

## Rationale

The prefix lets a client select the hash filter from the header alone.
The epoch keys are known before voting, while the current seals and signer bits depend on the votes received.

## Backwards Compatibility

Historical replay must retain the original filter before activation.
Changing the prefix changes both the block hash and `PREVRANDAO` even when the tail stays the same.
The BreakpointBravo timestamp also enters the EIP-2124 fork identifier of [OIP-12](oip-12.md).

## Test Cases

| Case | Expected result |
| --- | --- |
| Timestamp immediately before and at BreakpointBravo | Select the original and version 2 prefix respectively. |
| Genesis with BreakpointBravo active from genesis | Keep the original prefix. |
| Non-PoSA block after BreakpointBravo | Keep the OIP-8 reveal derivation with the version 2 prefix. |
| Swap two epoch keys | Keep both hashes under the original prefix. Change both under version 2 and reject the old aggregate. |
| Version 2 epoch header with signer keys and no PoSA parent | Encode eight filtered elements with `signersBitset` as `0xc0`. |
| Version 2 non-epoch header with a PoSA parent | Include both empty lists followed by the parent certificate. |
| Correct prefix with a modified tail | Reject the mix-digest mismatch. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go#L301-L335) implements both hash filters.
The [verification record](../assets/oip-35/verification.md) provides hash vectors and reproducible tests.

## Implementation and Activation

OIP-35 records existing ZoneZero behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archived headers and replay](../assets/oip-35/verification.md#archive-checks) confirm the switch at block 44,834,406 (timestamp `1794286800`).
The first subsequent epoch, block 44,834,700, committed to its signer keys.

ONEchain mainnet block 52,108,200 still used the original prefix.
The [mainnet preset](../assets/oip-35/verification.md#local-boundary-tests) sets `breakpointBravoTime` to `1797919200` (2026-12-22 06:00 UTC).
Mainnet activation and deployed client versions remain unverified.
Operators and client implementers must coordinate the fork settings for each network.

## Security Considerations

Accepting either recognized prefix without checking activation can split consensus.
Binding the keys to the header does not establish that they belong to the elected validators.
The prefix change does not alter the bias properties of the random value described in OIP-8 and OIP-24.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
