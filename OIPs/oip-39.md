---
oip: 39
title: Osaka Execution Profile
description: Osaka changes EVM execution, transaction limits and block size while retaining Istanbul blob fees and availability rules.
author: ONEchain Contributors
status: Final
type: Meta
created: 2026-10-29
requires: 27, 32, 34, 38
---

# OIP-39: Osaka Execution Profile

## Abstract

Osaka adds CLZ and P-256 verification, changes MODEXP and BLS verification costs, and limits transaction gas, blob counts and encoded block size.
Istanbul keeps its existing blob fee formula and full sidecar checks.

## Motivation

Clients need to agree on which upstream Osaka rules apply to Istanbul chains.
Using the Ethereum precompile map would omit the ONEchain BLS verifier, and adopting the upstream blob reserve price could change the expected header.

## Specification

### Activation

Osaka applies when London is active, `osakaTime` is set and the block timestamp is at least `osakaTime`.
Istanbul requires no Merge transition.
Both client presets place Osaka after [Breakpoint](oip-34.md) and at the same timestamp as [BreakpointBravo](oip-37.md).
The client checks the two upgrades independently.

| Network | Chain ID | `osakaTime` preset | UTC |
| --- | ---: | ---: | --- |
| ZoneZero | 612044 | 1794286800 | 2026-11-10 05:00 |
| ONEchain mainnet | 612055 | 1797919200 | 2026-12-22 06:00 |

### Included Changes

The following specifications apply at activation.

| Specification | Execution rule |
| --- | --- |
| [EIP-7939](https://eips.ethereum.org/EIPS/eip-7939) | Add `CLZ` (`0x1e`) to the Prague instruction table. It counts leading zero bits in a 256-bit word for 5 gas. |
| [EIP-7823](https://eips.ethereum.org/EIPS/eip-7823) | At `0x05`, MODEXP fails if any declared base, exponent or modulus length exceeds 1,024 bytes, even when the input is shorter. |
| [EIP-7883](https://eips.ethereum.org/EIPS/eip-7883) | Apply the revised MODEXP multiplication and iteration costs with a minimum of 500 gas. |
| [EIP-7951](https://eips.ethereum.org/EIPS/eip-7951) | Verify P-256 signatures at `0x100` for 6,900 gas regardless of input validity. |
| [OIP-38](oip-38.md) | Limit ordinary transactions to 16,777,216 declared gas. System transactions retain their separate allowance. |
| [EIP-7934](https://eips.ethereum.org/EIPS/eip-7934) | Reject blocks whose RLP encoding exceeds 8,388,608 bytes. Count the header, transactions, ommers and withdrawals, excluding blob sidecars. |

### Precompile Map

The Osaka map takes precedence over Breakpoint.
Transaction preparation MUST warm all addresses from `0x01` through `0x11`, plus `0xc0` and `0x100`.

Osaka includes the [OIP-27](oip-27.md#gas-and-authorization) verifier at `0xc0` even without Breakpoint.
Its base charge rises to 150,500 gas, plus 3,500 gas per key for a valid input length.

P-256 accepts exactly five 32-byte fields in order, `hash || r || s || publicKeyX || publicKeyY`.
A valid signature returns a 32-byte word equal to one.
An invalid signature or malformed input returns empty data.

### Blob Schedule and Exclusions

Both presets retain the [OIP-32](oip-32.md) Prague target of six blobs and maximum of nine per block.
Osaka execution limits each transaction to six blobs.
Istanbul excludes the [EIP-7918](https://eips.ethereum.org/EIPS/eip-7918) reserve price and [EIP-7594](https://eips.ethereum.org/EIPS/eip-7594) PeerDAS.
The [OIP-10](oip-10.md) full sidecar checks and public pool restriction still apply.

The reference block producer and `eth_fillTransaction` continue to select sidecar version `0`.
When given blobs, `eth_signTransaction` generates version `1` proofs from Osaka onward.

## Rationale

The shared activation time lets clients switch instruction costs and validity checks together.
Keeping the Istanbul precompile and blob rules preserves validator verification and the existing data availability model.

## Backwards Compatibility

Replay earlier blocks with the rules selected by their timestamps.
Contracts may need larger gas budgets for MODEXP and BLS verification.
Callers must reduce oversized operands, gas limits and blob counts before submitting transactions under Osaka.

## Test Cases

| Input | Before Osaka | From Osaka |
| --- | --- | --- |
| `CLZ` on 0, 1 and `2^255` | Invalid opcode | Return 256, 255 and 0 respectively. |
| MODEXP with one declared length of 1,024 or 1,025 bytes | Both pass the length check. | Only 1,024 passes. |
| Empty MODEXP call with 499 gas | Succeeds. | Runs out of gas. |
| Valid P-256 input at an otherwise empty `0x100` | Empty output | Return a 32-byte one with 6,900 gas. |
| Malformed P-256 input at the same address | Empty output | Return empty data and charge 6,900 gas. |
| Single-key BLS verification under Breakpoint | 4,500 gas | 154,000 gas |
| Ordinary transaction declaring 16,777,217 gas | No Osaka cap | Reject even on direct block import. |
| RLP block of 8,388,608 or 8,388,609 bytes | Both pass the size check. | Only the smaller block passes. |
| One transaction with nine blobs | Within the Prague block maximum | Reject during execution. |
| Six parent blobs, zero parent excess and a 1 gwei base fee | Zero child excess | Still zero under Istanbul. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L13-L95) defines the network presets.
The [verification record](../assets/oip-39/verification.md) covers both Istanbul configurations and the upstream execution tests.

## Implementation and Activation

OIP-39 records existing ZoneZero behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archive calls](../assets/oip-39/verification.md#archive-checks) first showed CLZ, the MODEXP changes and P-256 at ZoneZero block 44,834,406 (timestamp `1794286800`).
BLS pricing and the gas estimation limit changed at the same block.

Mainnet block 52,108,200 still used the earlier rules.
The mainnet timestamp above is a client preset.
Mainnet activation and deployed client versions remain unverified.
Registration schedules no activation.

## Security Considerations

Clients that disagree on size limits, gas costs or blob fees can reject each other's blocks.
Signature callers must check the exact return length and value because a successful call can return empty data.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
