---
oip: 35
title: Istanbul Digest V2
description: The BreakpointBravo mix-digest prefix and the commitment of epoch signer keys to Istanbul header hashes.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Core
created: 2026-10-29
requires: 8, 23, 24
---

# OIP-35: Istanbul Digest V2

## Abstract

This proposal specifies digest version 2 for Istanbul blocks from BreakpointBravo.
It changes the fixed prefix of `mixDigest` and keeps epoch BLS signer keys in the filtered header used for the block hash and the commit-signing hash.

## Motivation

Digest version 2 makes epoch signer keys part of block identity.
A distinct prefix lets clients select the hashing rule from the header itself without redefining historical block hashes.

## Specification

### Activation

Digest version 2 applies to a block when London is active, `breakpointBravoTime` is configured, and the block timestamp is at least that value.
The genesis block keeps the original prefix even when BreakpointBravo is active from genesis.
The predicate is independent of PoSA activation, so it also applies to Istanbul blocks that use the ECDSA reveal of [OIP-8](oip-8.md).

### Mix Digest Prefix

From activation, the 16-byte prefix of `mixDigest` is `0x43726f737320497374616e62756c2e32` (`Cross Istanbul.2`).
It replaces the original prefix `0x43726f737320497374616e62756c2e20` (`Cross Istanbul. `).
The prefix is selected by the predicate of the block being built or validated.
Derive the 16-byte tail under [OIP-24](oip-24.md#digest-construction) for PoSA blocks and [OIP-8](oip-8.md#header-mix-digest) otherwise.
The EVM value remains `keccak256(mixDigest)` over all 32 bytes, so the prefix change also changes `PREVRANDAO`.
A validator MUST recompute and compare all 32 bytes.

### Signer-Key Commitment

Apply the [OIP-23](oip-23.md) filter to both hashes.
Clear the current seals and `signersBitset`, using round zero for the block hash and the committed round for the signing hash.
The validated `mixDigest` prefix determines whether to retain `signers`.

| Prefix and fields | Filtered extra data |
| --- | --- |
| Original prefix | Six elements, with signer keys removed. |
| Version 2 without a certificate | Eight elements if `signers` remains, with `0xc0` in position 7. Six if both trailing lists are absent. |
| Version 2 with an [OIP-53](oip-53.md) certificate | Nine elements. Positions 7–9 hold `0xc0`, the epoch keys or `0xc0`, and the complete certificate. |

Verify the certificate with the parent's digest version, even at the first version 2 block.

## Rationale

The validated prefix identifies the hashing rule for historical replay.
Excluding current seals and signer bits lets validators fix the block hash before collecting votes.

## Backwards Compatibility

Blocks before activation keep the original prefix and hash filtering.
Re-encoding an original-prefix header with version 2 filtering changes its identity.
From activation, block hashes and `PREVRANDAO` values differ from those computed under the original prefix.
The BreakpointBravo timestamp also enters the EIP-2124 fork identifier of [OIP-12](oip-12.md).

## Test Cases

| Case | Expected result |
| --- | --- |
| Timestamp immediately before and at BreakpointBravo | Select the original and version 2 prefix respectively. |
| Genesis with BreakpointBravo active from genesis | Keep the original prefix. |
| Non-PoSA block after BreakpointBravo | Keep the OIP-8 reveal derivation with the version 2 prefix. |
| Change an epoch signer key under the version 2 prefix | Change the filtered block hash. |
| Original-prefix historical header | Exclude signer keys from the filtered hash. |
| Version 2 epoch header with signer keys and no PoSA parent | Encode eight filtered elements with `signersBitset` as `0xc0`. |
| Version 2 non-epoch header with a PoSA parent | Include both empty lists followed by the parent certificate. |
| Correct prefix with a modified tail | Reject the mix-digest mismatch. |

## Reference Implementation

The reference client is [go-cross v1.5.0 at 496548228](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).

- [Digest prefixes and filtered-header hashing](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go).
- [Digest selection, genesis prefix, and validation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go).
- [BreakpointBravo predicate](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go).
- [Existing digest tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul_test.go).

See the [verification record](../assets/oip-35/verification.md) for tested cases and limits.

## Implementation and Activation

Digest version 2 follows `IsBreakpointBravo`.
At the [configured ZoneZero timestamp](oip-37.md#activation-and-included-rules), [header verification](../assets/oip-23/verification.md#archive-checks) confirmed the switch to version 2 at block 44,834,406.
[OIP-24 vectors](../assets/oip-24/vectors.json) give the block hash, reveal, digest and `PREVRANDAO` before, at and after this transition.
[OIP-26 replay](../assets/oip-26/verification.md#historical-replay) reproduced the state and receipt roots of all three blocks.
Mainnet activation remains unverified.

The following checks remain before advancing beyond Draft.

- Publish filtered-header hash vectors and add digest and `PREVRANDAO` vectors for mainnet and non-PoSA blocks.
- Verify the mainnet boundary headers and replay mainnet across activation.

## Security Considerations

Clients that disagree on the activation timestamp compute different block hashes and random values and therefore split.
The prefix change does not alter the bias properties of the random value described in OIP-8 and OIP-24.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
