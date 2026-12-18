---
oip: 53
title: Parent Commit Certificates for Istanbul
description: A certificate in each qualifying child header binds the parent commit round and BLS signers to the child hash.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Core
created: 2026-12-17
requires: 5, 22, 23, 26, 35
---

# OIP-53: Parent Commit Certificates for Istanbul

## Abstract

From BreakpointBravo, each Istanbul block with a PoSA parent commits to the parent's round, signer set and aggregate signature.
Verifiers use this certificate to compute the same offline penalties.

## Motivation

A parent's block hash excludes its final round and seals.
Two nodes can therefore store different valid commits for the same hash and derive different penalty transactions from their local copies.
A certificate in the child gives both nodes the same evidence.

## Specification

### Presence Rule

For a non-genesis child `C` and its parent `P`, evaluate [OIP-35 BreakpointBravo](oip-35.md) on `C` and [OIP-22 PoSA](oip-22.md) on `P`.
The reference predicate for `IstanbulExtra.ParentCommit` is `IsBreakpointBravo(C.Number, C.Time) && IsIstanbulPoSA(P.Number, P.Time)`.

| BreakpointBravo on C | PoSA on P | Required encoding |
| --- | --- | --- |
| No | Either | Omit the certificate. |
| Yes | No, including genesis | Omit the certificate. |
| Yes | Yes | Include exactly one certificate. |

Reject any deviation from this table.
The first Bravo block needs a certificate if its parent was already PoSA.
Simultaneous activation of PoSA and Bravo leaves the first block without a certificate.

### Encoding and Hashing

A certificate extends the [OIP-23](oip-23.md) extra-data list to nine elements.

```text
[vanity, validators, vote, round, committedSeals, randomReveal,
 signersBitset, signers, [parentRound, parentSignersBitset, parentSeal]]
```

- `parentRound` is an unsigned 32-bit integer.
- `parentSignersBitset` uses the list of unsigned 64-bit words and bit numbering of OIP-23.
- `parentSeal` is the parent's sole committed seal, a 96-byte compressed BLS signature.

With a certificate, the encoder MUST include both preceding lists, even when empty.
Otherwise omit the ninth element and follow OIP-23.

Apply the [OIP-5](oip-5.md) header filter `F` with the OIP-35 signer-key rule.
Both hashes MUST preserve the entire parent certificate, even when `signers` is empty.

```text
F(C, r).extraData = RLP([vanity, validators, vote, r, [], randomReveal, [], signers, parentCommit])
blockHash(C)      = keccak256(RLP(F(C, 0)))
sealHash(C, r)    = keccak256(RLP(F(C, r)))
```

### Production and Validation

A proposer copies a valid certificate from its verified parent before computing the child's hashes.
A verifier MUST check the parent link and validate the certificate during both proposal and header verification, independently of the child's own commit seals.

1. Resolve the snapshot at `P`'s parent by hash and number.
   This snapshot identifies the `N` validators authorized to seal `P`, even when `P` publishes new epoch keys.
2. Interpret the bitset in ascending validator-address byte order.
   Reject empty selections, out-of-range bits, redundant words and selections of fewer than `ceil(2N / 3)` distinct validators.
3. Compute `sealHash(P, parentRound)` with the parent's own digest version.
   Preserve any certificate nested in `P`.
4. Verify `parentSeal` over that 32-byte hash with the selected BLS keys under OIP-23.
   Reject malformed inputs and failed verification.

An implementation MAY reuse successful verification of the parent's own seal if its round, bitset and aggregate signature all match the certificate exactly.
A verifier MUST check a different certificate for the same parent in full and accept it if valid.

### Offline Penalties

[OIP-26](oip-26.md#client-target-selection) uses the certified round to identify missed proposers and excludes recent signers by address.
The scan starts at `C`, spans at most `2N` consecutive certificates and stops at the first gap.
Keep `N` fixed for the window and resolve each bitset against its own signing snapshot.
If no targets remain, omit `slashOffline`.

## Rationale

The signature authenticates both the round and the selected keys.
A round alone would leave signer participation unverified.

## Backwards Compatibility

Earlier blocks retain their hash and penalty rules.
Eight-element decoders need an upgrade before the first required certificate.

## Test Cases

For an encoding-only fixture, set the first eight extra-data fields to their zero values and append `[2, [11], 0x010203]`.
The encoded extra data is `0xd080c0c080c080c0c0c702c10b83010203`.
The three-byte seal exercises serialization only and MUST fail signature validation.

| Input or change | Expected result |
| --- | --- |
| Four ordered validators, bitset `[11]`, valid seal from indices 0, 1 and 3 | Accept the three-signature quorum. |
| Keep the seal and change the round or replace the bitset with `[3]`, `[27]` or `[11, 0]` | Reject each variant. |
| Valid alternative certificate for the same parent | Accept after verification even if the local copy differs. |
| Change the nested round, signer bits or signature | Both child hashes change at a fixed signing round. |
| Change only the child's own final seals, signer bits or commit round | The child block hash stays fixed. |
| Parent is an epoch boundary | Use the outgoing set for the parent certificate and the resulting snapshot for the child. |
| First Bravo child of a PoSA parent lacks the certificate | Reject. |
| Child of genesis carries a certificate | Reject. |

## Reference Implementation

The reference client is [go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).

- [Extra-data encoding and hash filtering](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go)
- [Certificate construction and verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go)
- [Parent and validator snapshot lookup](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/engine.go)
- [Proposal verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/backend.go)
- [Certified round and recent signer filtering](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go)

The [verification record](../assets/oip-53/verification.md) includes a signed test vector, focused test results and verification limits.

## Implementation and Activation

Producers, importers and header verifiers must coordinate on the [OIP-37](oip-37.md#activation-and-included-rules) fork settings.
No additional timestamp or contract upgrade is required.
The [ZoneZero header checks](../assets/oip-23/verification.md#archive-checks) confirmed the first required certificate at block 44,834,406.
The [signed rotation test](../assets/oip-26/verification.md#signed-rotation) checked target selection when a signer's index changed within the window.
Mainnet activation, deployed versions and full-state replay across a simultaneous validator rotation remain unverified.

## Security Considerations

Matching the parent hash alone cannot justify reusing a verified seal.
The certificate proves that the selected keys signed, but omitted validators may also have signed.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
