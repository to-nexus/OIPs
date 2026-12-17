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

From BreakpointBravo, an Istanbul block with a PoSA parent carries a commit certificate for that parent.
The child commits to the certificate in both its block hash and its commit-signing hash.
This gives the offline penalty calculation a common record of the round and participating validators.

## Motivation

Two nodes can store the same parent hash with different valid commit rounds or signer sets.
The parent hash excludes those fields so a proposer can form the block before collecting votes.
If each node uses its local seals to compute penalties, the nodes can expect different system transactions for the same child.
A proposer can resolve the ambiguity by including one verifiable certificate in the child.

## Specification

### Presence Rule

Let `C` be a non-genesis header and `P` its parent.
Evaluate BreakpointBravo under [OIP-35](oip-35.md) on `C` and Istanbul PoSA under [OIP-22](oip-22.md) on `P`.
The reference client requires `IstanbulExtra.ParentCommit` exactly when `IsBreakpointBravo(C.Number, C.Time) && IsIstanbulPoSA(P.Number, P.Time)` holds.

| BreakpointBravo on C | PoSA on P | Required encoding |
| --- | --- | --- |
| No | Either | Omit the certificate. |
| Yes | No, including genesis | Omit the certificate. |
| Yes | Yes | Include exactly one certificate. |

A missing required certificate or an unexpected certificate invalidates the header.
The first Bravo block requires a certificate for a PoSA parent that predates Bravo.
If PoSA and Bravo start together, the first PoSA block has no PoSA parent.

### Encoding and Hashing

Append `parentCommit` as the ninth element of the [OIP-23](oip-23.md) extra-data list.
With the certificate present, the child encodes the following list.

```text
[vanity, validators, vote, round, committedSeals, randomReveal,
 signersBitset, signers, [parentRound, parentSignersBitset, parentSeal]]
```

- `parentRound` is an unsigned 32-bit integer.
- `parentSignersBitset` uses the list of unsigned 64-bit words and bit numbering of OIP-23.
- `parentSeal` is a single 96-byte compressed BLS signature, taken from the sole entry in the parent's committed-seal list.

The encoder MUST include both preceding list positions, even when empty.
When the certificate is absent, omit the ninth element entirely and follow OIP-23.

Use the filtered header `F` from [OIP-5](oip-5.md) with the OIP-35 signer-key rule.
For a child carrying a certificate, clear only the child's own seals and signer bits and set its round to `r`.
Both hashes MUST preserve the entire certificate, including at non-epoch heights where `signers` is empty.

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
A verifier cannot perform this full check without the parent and its signing snapshot.

### Offline Penalties

[OIP-26](oip-26.md) reads the committed round from the child and excludes proposers who signed a recent certified commit.
Start with the certificate in `C` and walk backwards for at most `2N` certificates, stopping at the first header without one.
Keep `N` fixed to the size of the set authorized to seal `P`.
Interpret each bitset with the snapshot for its own certified block.
If all candidates are excluded, there is no `slashOffline` call.

## Rationale

A round alone would leave signer participation unverified.
Including the complete certificate allows an independent node to validate both facts without retrieving other nodes' copies of the parent.

## Backwards Compatibility

Blocks before BreakpointBravo retain their prior hash and penalty rules.
A decoder limited to eight elements cannot process a required ninth element.
Clients must coordinate the change with [OIP-37](oip-37.md).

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

Block producers, importing clients and independent header verifiers must use the same fork configuration.
The [OIP-37 presets](oip-37.md#activation-and-included-rules) describe the client configuration.
The first activated blocks and deployed client versions remain unverified.
No additional timestamp or contract upgrade is required by this specification.
Historical replay across activation and a simultaneous validator rotation remain to be checked.

## Security Considerations

Trusting a matching parent hash alone would admit unauthenticated signer claims.
Only previously verified seals qualify for the reuse rule.
A certificate proves participation by the selected keys.
An omitted validator might also have signed, so absence alone cannot establish that the validator was offline.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
