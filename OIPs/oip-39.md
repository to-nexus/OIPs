---
oip: 39
title: Osaka Execution Profile
description: Osaka execution changes adopted on Istanbul chains and the upstream Osaka features they exclude.
author: ONEchain Contributors
status: Draft
type: Meta
created: 2026-10-29
requires: 27, 32, 34, 38
---

# OIP-39: Osaka Execution Profile

## Abstract

This Meta proposal lists the Osaka execution changes in the reference client for Istanbul chains.
It records the upstream changes adopted by reference, the ONEchain precompile kept in the Osaka map, and the upstream Osaka features that Istanbul chains exclude.

## Motivation

Importing upstream Osaka code does not imply adopting every associated feature on a chain without an Ethereum consensus layer.
Opcode availability, cryptographic call costs, input bounds, block size, and blob fees affect validity and historical replay, so the adopted set must be explicit.

## Specification

### Activation

Osaka is active when London is active, `osakaTime` is configured, and the block timestamp is at least that value.
The reference Istanbul rule builder permits it without a proof-of-stake transition.
In the reference fork order, Osaka follows Breakpoint and BreakpointBravo when those are configured.
The [v1.5.0 presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L33-L89) set `osakaTime` to `1794286800` on ZoneZero and `1797919200` on ONEchain mainnet.

### Included Changes

Upstream EIPs listed without a separate ONEchain proposal are adopted by reference, subject to this activation condition.

| Specification | Change | Reference behavior |
| --- | --- | --- |
| [EIP-7939](https://eips.ethereum.org/EIPS/eip-7939) | CLZ | Opcode `0x1e` returns the number of leading zero bits in a 256-bit word; zero returns 256. |
| [EIP-7823](https://eips.ethereum.org/EIPS/eip-7823) | MODEXP bounds | Each declared base, exponent, and modulus length is limited to 1024 bytes, even when the supplied data is shorter. |
| [EIP-7883](https://eips.ethereum.org/EIPS/eip-7883) | MODEXP pricing | The Osaka multiplication and iteration calculation, with a minimum cost of 500 gas. |
| [EIP-7951](https://eips.ethereum.org/EIPS/eip-7951) | P-256 verification | Address `0x100`, 6900 gas, and a 160-byte input `hash || r || s || publicKeyX || publicKeyY`. |
| [OIP-38](oip-38.md) | Transaction gas limit cap | `2^24` for ordinary transactions, with the system transaction exception. |
| [EIP-7934](https://eips.ethereum.org/EIPS/eip-7934) | Block size limit | An RLP-encoded block larger than 8,388,608 bytes is invalid. |

The Osaka instruction table inherits Prague and adds CLZ.
MODEXP remains at address `0x05`; its Osaka instance enables both the input bound and the new pricing.
A valid P-256 signature returns a 32-byte word equal to one; a wrong input length or failed verification returns empty data, and the gas cost applies regardless of validity.

### Precompile Map

Osaka adds P-256 and retains the [OIP-27](oip-27.md) verifier at `0xc0` even without Breakpoint.
Its map takes precedence when both forks are active.
Transaction preparation MUST warm the full execution map.

Revision `4c0838f` kept Breakpoint pricing.
The [v1.5.0 Osaka map](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go) raises the base charge to `150500` gas and the single-key [OIP-55](oip-55.md) proof to `154000` gas.

### Blob Schedule and Exclusions

The v1.5.0 public presets retain the [OIP-32](oip-32.md) Prague schedule at Osaka, with a target of six blobs and a maximum of nine per block.
Osaka execution limits each transaction to six blobs.
Istanbul keeps the original excess formula and excludes the [EIP-7918](https://eips.ethereum.org/EIPS/eip-7918) reserve-price adjustment.
The [OIP-10](oip-10.md) full sidecar checks and pool restriction remain in force without [EIP-7594](https://eips.ethereum.org/EIPS/eip-7594) PeerDAS.
The block producer and `eth_fillTransaction` keep selecting version `0`.
When supplied with blobs, `eth_signTransaction` generates version `1` proofs after Osaka.

## Rationale

The Osaka changes share one activation condition but keep their upstream algorithms by reference.
Retaining `0xc0` avoids treating an upstream-only precompile map as ONEchain runtime behavior.
Listing the exclusions prevents inherited Ethereum helpers from being mistaken for enabled ONEchain services.

## Backwards Compatibility

The changes apply only from activation; historical execution keeps the earlier instruction tables, gas schedules, and blob fee formula.
MODEXP calls with oversized operands or older gas budgets, transactions above the gas cap, and blocks above the size limit can fail after activation.

## Test Cases

| Case | Expected result |
| --- | --- |
| CLZ inputs 0, 1, and 2^255 | Return 256, 255, and 0 respectively. |
| MODEXP declared operand length 1024 or 1025 | Allow the bounded input subject to other checks; reject the oversized one. |
| MODEXP call at the old gas budget | Apply the Osaka pricing. |
| Valid 160-byte P-256 input | Return a 32-byte one and charge 6900 gas. |
| Malformed P-256 input | Return empty data. |
| Osaka map selection | Keep `0xc0` active and warm alongside the upstream addresses. |
| Block whose RLP encoding exceeds 8,388,608 bytes | Reject. |
| Istanbul Osaka block with a high execution base fee | Do not apply the EIP-7918 reserve-price branch. |
| One transaction with nine blob hashes | Reject during Osaka execution even if the block has room. |
| Fill and sign a transaction with blob data after Osaka | Fill with version 0 and sign with version 1. |

## Reference Implementation

The original inspection used [go-cross at revision 4c0838f](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156).
The network presets, blob rules and BLS verification prices follow [v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).

- [Osaka predicate and fork order](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/config.go).
- [Instruction tables](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/vm/jump_table.go).
- [CLZ definition](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/vm/eips.go).
- [MODEXP, P-256, and precompile maps](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/vm/contracts.go).
- [Gas and size constants](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/protocol_params.go).
- [Block size limit](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/block_validator.go).
- [Blob schedule and EIP-7918 exclusion](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/misc/eip4844/eip4844.go).
- [Transaction blob limit](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L682-L703) and [sidecar version selection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/api.go#L1947-L1955).

See the [verification record](../assets/oip-39/verification.md) for tested cases and limits.

## Implementation and Activation

[OIP-27 archive checks](../assets/oip-27/verification.md#archive-checks) confirmed the new `0xc0` pricing from ZoneZero block 44,834,406.
Mainnet block 52,083,441 still used Breakpoint pricing.
[Gas estimation](../assets/oip-38/verification.md#archive-checks) enforced the cap at the ZoneZero boundary, while mainnet block 52,108,200 still allowed a higher estimate.
The complete Osaka profile and deployed client versions remain unverified.
This Draft schedules no new activation.

[OIP-32 tests](../assets/oip-32/verification.md#local-tests) cover blob fees and sidecar versions with Osaka active on Istanbul.
Upstream CLZ, MODEXP, P-256 and block-size vectors still need to run on both sides of activation.

## Security Considerations

Incorrect operand bounds or gas pricing can expose denial-of-service costs.
Signature callers must validate return length and value and must not confuse empty output with a successful verification.
Accidentally enabling the excluded blob fee branch changes header validity and can split clients.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
