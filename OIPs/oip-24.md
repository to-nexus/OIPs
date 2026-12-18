---
oip: 24
title: PoSA Random Reveal
description: BLS random reveals, parent-mixed randomness, and the EVM random value for Istanbul PoSA.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 8, 23
---

# OIP-24: PoSA Random Reveal

## Abstract

Under Istanbul PoSA, the proposer signs the block number and chain ID with its BLS key.
The header mixes the reveal hash with the parent digest.
The EVM continues to expose the hash of the complete digest through `PREVRANDAO`.

## Motivation

Validators must agree on the signed bytes, the proposer's key and the parent input.
A difference in any of them can change both header validity and the value a contract reads at opcode `0x44`.

## Specification

### Reveal Authorization

Apply the [OIP-23 PoSA rules](oip-23.md#scope-and-extra-data) to the block being verified.
For other Istanbul blocks, use the [OIP-8 ECDSA reveal](oip-8.md#reveal-message-and-signature).

Let `BE` encode an unsigned integer in the fewest big-endian bytes and `K` denote Keccak-256.
The proposer signs the following bytes directly, without a separator, padding or preliminary hash.

```text
payload = BE(blockNumber) || BE(chainId)
```

For mainnet's first PoSA block (34,808,968, chain ID 612055), the payload is `0x021324880956d7`.
Store the 96-byte compressed BLS signature in `randomReveal`, the sixth element of the Istanbul extra data.

Resolve the header's `coinbase` in the parent snapshot.
The outgoing set authorizes an [epoch block](oip-22.md#periods-and-epochs), including its reveal.
Reject an unauthorized proposer, a missing or invalid key, a malformed signature or a signature that fails verification over the payload under the [OIP-23 ciphersuite](oip-23.md#commit-verification).

### Digest Construction

Let `p` be the parent's 32-byte `mixDigest`.
Use zero-based, end-exclusive slices and bytewise XOR.

```text
tail       = p[16:32] XOR K(randomReveal)[0:16]
mixDigest  = prefix || tail
PREVRANDAO = K(mixDigest)
```

Select the 16-byte prefix for the current block.

| Block | Prefix |
| --- | --- |
| Before BreakpointBravo | `0x43726f737320497374616e62756c2e20` |
| From [BreakpointBravo](oip-35.md#activation) | `0x43726f737320497374616e62756c2e32` |

The first PoSA block uses its parent's tail even when the parent used ECDSA.
A prefix change leaves the mixing rule intact.
Validators MUST recompute and compare all 32 bytes of `mixDigest`.
The [EVM mapping](oip-8.md#evm-value) hashes all 32 bytes, including the prefix.

## Rationale

The signed payload preserves the historical integer encoding.
Mixing the parent tail carries the preceding block's contribution forward while reserving the first 16 bytes for the Istanbul digest version.

## Backwards Compatibility

Pre-PoSA blocks retain their original ECDSA verification and unchained digest derivation.
The opcode and the size of the returned word stay unchanged.

## Test Cases

| Case | Expected result |
| --- | --- |
| Valid reveal and parent | Accept the digest and return its Keccak-256 hash at opcode `0x44`. |
| Another validator's key, a different chain ID or a truncated reveal | Reject the signature. |
| Change one bit of the parent tail | Reject the unchanged PoSA digest. The ECDSA derivation is unaffected. |
| Substitute the other recognized prefix | Reject the digest even when its tail is correct. |
| First Bravo block with a PoSA parent | Mix the previous tail and hash the result with the version 2 prefix. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L542-L617) verifies the proposer, reveal and digest.
The [verification record](../assets/oip-24/verification.md) includes [archived vectors](../assets/oip-24/vectors.json) and a reproducible signature and EVM test.

## Implementation and Activation

OIP-24 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Header and opcode checks](../assets/oip-24/verification.md#archive-checks) confirmed the following transitions.

| Network | Last ECDSA reveal | First BLS reveal | First version 2 digest |
| --- | ---: | ---: | ---: |
| Mainnet | 34,808,967 | 34,808,968 | Unverified |
| ZoneZero | 29,365,581 | 29,365,582 | 44,834,406 |

Deployed client versions remain unverified.
Registration schedules no new activation.

## Security Considerations

The proposer can withhold a block after learning its reveal.
Applications should not rely on this value alone for an unbiased draw.
The variable-length fields can yield the [same payload for different block and chain pairs](oip-8.md#test-cases).
Reveals, commit seals and registration proofs share the same BLS domain tag and rely on their message encodings for separation.

[Initial keys](../assets/oip-24/verification.md#signer-registration) come from the network configuration.
StakeHub checks [proof of possession](oip-55.md#bls-proof-of-possession) on subsequent registrations and key changes.
Only the active snapshot grants signing authority.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
