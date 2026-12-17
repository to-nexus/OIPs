---
oip: 27
title: BLS Signature Verification Precompile
description: The ONEchain 0xc0 compressed BLS signature verification interface and gas schedule.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Core
created: 2026-10-29
---

# OIP-27: BLS Signature Verification Precompile

## Abstract

This proposal specifies the ONEchain-specific precompile at address `0x00000000000000000000000000000000000000c0`.
It verifies a single or aggregate BLS signature using compressed keys and is distinct from the EIP-2537 operation precompiles.

## Motivation

Contracts must know the exact byte layout, output length, failure mode, and active gas schedule.
Treating this precompile as a Solidity ABI boolean or as an EIP-2537 pairing call gives incompatible results.

## Specification

### Availability and Input

The reference Breakpoint precompile map adds `0xc0` to the Prague precompiles; [OIP-39](oip-39.md) specifies its retention in the Osaka map.
Availability follows the selected EVM precompile map, not merely the presence of a PoSA council.
The ordinary Prague map does not include this ONEchain extension.
Transaction preparation MUST warm the complete selected map, including `0xc0`.

```text
input = message[32] || signature[96] || publicKey[48] * N
N >= 1
```

There is no ABI selector, dynamic-array offset, length word, or implicit message hashing before the supplied 32 bytes reach the BLS verifier.
Reject inputs of at most 128 bytes or whose remaining length is not a multiple of 48.
Deserialize keys and signature through the reference BLS backend.
For one key, run signature verification over the 32-byte message.
For multiple keys, use same-message fast aggregate verification.

### Output and Failure

| Outcome | Returned data | Call outcome |
| --- | --- | --- |
| Valid signature | `0x01` | Success. |
| Well-formed but nonmatching signature | Empty bytes | Success. |
| Invalid input length, undecodable signature, or undecodable key | No successful result | Precompile execution error. |

The result is not a 32-byte ABI-encoded boolean.
A caller MUST check call success, returned length, and returned bytes; an absent precompile can also return empty data.

### Gas and Authorization

At the reference revision `4c0838f`, structurally valid input costs `1000 + 3500 * N` gas.
Malformed length costs the base charge of `1000`.
In [go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go), the Breakpoint map keeps that schedule and the Osaka map changes the [base charge](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/protocol_params.go) to `150500`.
Verifying the [StakeHub proof of possession](oip-55.md#bls-proof-of-possession) uses a 176-byte input and costs `4500` or `154000` gas respectively, excluding the surrounding contract call.
As for other precompiles, an execution error consumes all gas supplied to the call, not only the required gas.

Verification does not establish that supplied keys belong to validators, are distinct, or have proven possession.
The reference call itself does not query council membership or deduplicate keys.
Applications requiring aggregate authorization MUST establish those conditions in their own registration and verification protocol.
The EIP-2537 curve-operation precompiles, adopted by reference in [OIP-34](oip-34.md), use uncompressed field and point encodings rather than this compressed layout.

## Rationale

A fixed packed layout avoids decoding overhead, while explicit result lengths preserve the existing interface.
Keeping authorization separate prevents a cryptographically valid signature from being mistaken for validator approval.

## Backwards Compatibility

The v1.5.0 Osaka price change preserves the address, input and result encoding.
Callers with a fixed gas allowance for the earlier schedule must account for the active map.

## Test Cases

| Case | Expected result |
| --- | --- |
| Valid single-key input, length 176 | 4500 gas under Breakpoint or 154000 under v1.5.0 Osaka. Return `0x01`. |
| Valid two-key input, length 224 | 8000 gas under Breakpoint or 157500 under v1.5.0 Osaka. Apply aggregate verification. |
| Input length 128 or 177 | Charge the active base price. The execution error consumes all supplied gas. |
| Well-formed signature for another message | Successful call with empty output. |
| Malformed compressed key | Precompile execution error consuming all supplied gas. |
| Call before an applicable precompile map is active | Do not interpret empty return data as a verified signature. |
| Breakpoint transaction preparation | Warm `0xc0` together with the Prague precompiles. |
| Prague map without Breakpoint | Do not expose `0xc0`. |

These cases define verification work; they are not a report of passing runtime tests.

## Reference Implementation

The baseline is [go-cross at revision 4c0838f](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156).

- [Precompile maps and implementation](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/vm/contracts.go).
- [Gas constants](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/protocol_params.go).
- [Compressed BLS backend](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/crypto/bls/bls.go).
- [Single-key verification tests in v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts_test.go) cover the [Breakpoint](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/testdata/precompiles/blsSignatureVerification.json) and [Osaka](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/testdata/precompiles/blsSignatureVerificationOsaka.json) prices.

Implementation checks and their scope are recorded in the separate [verification record](../assets/oip-27/verification.md).

## Implementation and Activation

The selected precompile map determines availability and pricing.
The [OIP-39 Osaka map](oip-39.md#precompile-map) takes precedence when both Osaka and Breakpoint are active.

This Draft schedules no new activation.
Source settings and implementation presence do not establish historical deployment or the binaries running on a network.

Before advancing beyond Draft:

- Add independent single-key and aggregate vectors under the ciphersuite of [OIP-23](oip-23.md).
- Test malformed, infinity, subgroup, duplicate-key, insufficient-gas, and inactive-address behavior.

## Security Considerations

Fast aggregate verification requires trusted key provenance and appropriate proof-of-possession protections.
Duplicate or attacker-selected keys must not be counted as independent voting authority.
Incorrect empty-return handling can turn verification failure into an authorization success.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
