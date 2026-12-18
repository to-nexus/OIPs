---
oip: 27
title: BLS Signature Verification Precompile
description: Packed input, return values and gas charges for BLS signature verification at 0xc0.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
---

# OIP-27: BLS Signature Verification Precompile

## Abstract

The ONEchain precompile at `0x00000000000000000000000000000000000000c0` verifies a single BLS signature or an aggregate signature over one message.
It accepts compressed keys and returns one byte on successful verification.

## Motivation

A failed signature check can return empty data even when the call succeeds.
Contracts need to distinguish that outcome from a valid signature and an execution error.

## Specification

### Availability and Input

The [Breakpoint](oip-34.md) precompile map extends Prague with `0xc0`.
The Osaka map includes `0xc0` independently of Breakpoint and takes precedence when both are active.
Ordinary Prague omits it.
Availability follows the active map even before the first PoSA block.
Transaction preparation MUST warm every address in the selected map.

```text
input = message[32] || signature[96] || publicKey[48] * N
N >= 1
```

Use the 32 message bytes directly, without an ABI selector, length field or additional digest.
Require exactly `128 + 48 * N` bytes.
Decode the compressed BLS12-381 G2 signature, then each compressed G1 public key in order.
Reject invalid encodings, points outside the required subgroups and public keys at infinity.

Use the domain separation tag `BLS_SIG_BLS12381G2_XMD:SHA-256_SSWU_RO_POP_`.
For one key, verify the signature against that key.
For multiple keys, use fast aggregate verification of the same message with all supplied keys, including repetitions.

### Output and Failure

| Outcome | Call result | Return data |
| --- | --- | --- |
| Signature verifies | Success | Exactly `0x01` |
| Signature does not match, including a signature at infinity with a valid single key | Success | Empty |
| Invalid length, encoding, subgroup or public key | Execution error | Empty |
| Insufficient gas | Out of gas | Empty |

A caller MUST check that the call succeeded and returned exactly one byte equal to `0x01`.
An inactive address with no code can also return empty data.

### Gas and Authorization

For a valid length, the required gas is `base + 3500 * N`, even if a point fails to decode.
For an invalid length, the required gas is the base alone.
A successful call consumes the required gas.
An execution error consumes all gas forwarded to the call.

| Schedule | Base | One key (176 bytes) | Two keys (224 bytes) |
| --- | ---: | ---: | ---: |
| Breakpoint | 1,000 | 4,500 | 8,000 |
| Osaka | 150,500 | 154,000 | 157,500 |

These amounts exclude transaction and caller costs.
The [StakeHub proof of possession](oip-55.md#bls-proof-of-possession) uses one key.
Applications using aggregate authorization MUST enforce membership, key uniqueness and proof of possession themselves.

## Rationale

Fixed widths let the verifier derive the key count and gas charge from the input length.
Keeping authorization in the caller lets different applications define their own signer sets.

## Backwards Compatibility

The [EIP-2537 operations](oip-34.md#included-specifications) at `0x0b` through `0x11` use uncompressed field and point encodings.
Their inputs cannot be passed directly to this verifier.

[Revision `4c0838f`](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/vm/contracts.go#L177-L201) used the Breakpoint price in its Osaka map.
The [v1.5.0 Osaka map](oip-39.md#precompile-map) preserves the interface and increases the base charge.
A caller forwarding only 4,500 gas for a single key runs out of gas under the new schedule.

## Test Cases

The [packed vectors](../assets/oip-27/vectors.json) use one 32-byte message.
The [EVM tests](../assets/oip-27/precompile_test.go) check each active schedule with the required gas, one gas less and 100 gas more.

| Input | Expected result with sufficient gas |
| --- | --- |
| `single` or `aggregate` | Return `0x01`. |
| `duplicate` with the same signature aggregated twice and its key listed twice | Return `0x01`. |
| Change the first message byte to `0xff` | Return empty data successfully. |
| Replace the single signature with compressed infinity | Return empty data successfully. |
| Replace a key with compressed infinity or `outsideG1` | Fail with an invalid public key. |
| Replace the signature with `outsideG2` | Fail with an invalid signature. |
| Truncate `single` to 128 bytes or append one byte | Fail with an invalid input length. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go#L1700-L1777) uses the [Prysm blst backend](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/crypto/bls/bls.go).
The [verification record](../assets/oip-27/verification.md) includes the implementation reviews, independent vectors and reproduction steps.

## Implementation and Activation

OIP-27 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archive calls](../assets/oip-27/verification.md#archive-checks) on 2026-12-18 confirmed the following changes at consecutive block heights.

| Network | First block with `0xc0` | First block with Osaka pricing |
| --- | ---: | ---: |
| ONEchain mainnet | 34,808,967 | Unverified as of 2026-12-18 |
| ZoneZero | 29,365,581 | 44,834,406 |

The [mainnet preset](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L33-L37) sets Osaka to timestamp `1797919200` (2026-12-22 06:00 UTC).
Mainnet block 52,083,441 still used Breakpoint pricing.
The exact deployed binaries and minimum compatible releases remain unverified.
Registration schedules no new activation.

## Security Considerations

Counting repeated keys as separate signers can overstate voting authority.
An aggregate check alone cannot establish who controls the keys.
Validate the signer set before using the result to authorize a state change.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
