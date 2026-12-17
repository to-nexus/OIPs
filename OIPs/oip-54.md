---
oip: 54
title: Checkpoint Merkle Proofs Bound to Block Numbers
description: Each checkpoint leaf commits to a block number and hash, and every proof element is 32 bytes.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Interface
created: 2026-12-17
requires: 15
---

# OIP-54: Checkpoint Merkle Proofs Bound to Block Numbers

## Abstract

This proposal specifies the revision of `cross_getCheckpointProof` introduced in go-cross v1.4.3.
It keeps the [OIP-15](oip-15.md) request, binds each canonical block hash to its block number and omits the absent sibling of the last leaf in an odd-sized range.

## Motivation

OIP-15 proves that a hash belongs to a checkpoint range.
Because the tree sorts each pair before hashing, the same proof can verify for another claimed height in that range.
Including the height in the leaf lets a verifier check the number and hash together without fetching the full header.
Omitting the empty sibling lets consumers decode every proof as a `bytes32[]`.

## Specification

### Request and Result

```text
cross_getCheckpointProof(blockNumber, startBlock, endBlock) -> proof
```

Use the [OIP-15 parameter encoding](oip-15.md#method).
All three parameters MUST be hexadecimal quantity strings in the range `0` through `2^63 - 1`.
The range is inclusive and MUST satisfy all of the following conditions.

```text
startBlock <= blockNumber <= endBlock
2 <= endBlock - startBlock + 1 <= 86400
```

Reject block tags, invalid quantities, invalid ranges and requests for which any canonical header in the range is unavailable.
Return a JSON-RPC error on failure.
On success, return only an array of `0x`-prefixed 32-byte hexadecimal siblings ordered from the leaf toward the root.
The result contains no root, range, direction flags or format identifier.

### Leaf and Tree Construction

Let `K` denote Keccak-256 and `||` denote byte concatenation.
For absolute block number `n`, let `h` be the 32-byte hash of the canonical header at `n`.
Encode `n` as a 32-byte unsigned big-endian integer, even when the range starts above zero.

```text
leaf(n, h) = K(K(uint256_be(n) || h))
pair(a, b) = K(min(a, b) || max(a, b))
```

The inner leaf preimage is the 64-byte Solidity encoding `abi.encode(uint256(n), bytes32(h))`.
Compare node values as unsigned big-endian byte strings.
Place the resulting leaves in ascending block-number order without sorting or hashing them again.

For `c = endBlock - startBlock + 1`, let `d = ceil(log2(c))`.
Pad the leaf level on the right with absent entries to length `2^d` and use the [OIP-15 tree construction](oip-15.md#tree-construction).

- A leaf paired with an absent entry passes up unchanged.
- Two absent entries produce a present node `Z` of 32 zero bytes.
- Combine every pair of present nodes with `pair`, including `pair(Z, Z)` at higher levels.

### Proof Construction

Begin at index `i = blockNumber - startBlock`.
At each level below the root, append the sibling at index `i XOR 1` if it is present, then shift `i` right by one bit.
The only absent sibling occurs at the leaf level when `c` is odd and `blockNumber = endBlock`.
Skip that sibling entirely.
Every present sibling, including `Z`, MUST appear in the proof.

### Verification

Obtain the root, network, range and proof format from an authenticated checkpoint record.
Check the range and claimed block number using the request rules above.
Require a 32-byte claimed hash and exactly `d` siblings, reduced to `d - 1` only for the last block of an odd-sized range.
Every sibling MUST decode to exactly 32 bytes.
Reject the OIP-15 empty string `"0x"` in any position.

```text
node = leaf(blockNumber, claimedHash)
for sibling in proof:
    node = pair(node, sibling)
accept if node == root
```

## Rationale

The inner hash commits to both the number and the hash.
The outer hash takes a 32-byte input, keeping it distinct from the 64-byte input to an internal pair hash.
A leaf with an absent sibling passes up unchanged, so that step needs no proof element.
Substituting `Z` for the missing sibling would add a hash operation and change the root.

## Backwards Compatibility

The RPC name and arguments cannot distinguish the two formats.

| Property | [OIP-15](oip-15.md) | OIP-54 |
| --- | --- | --- |
| Reference release | go-cross v1.4.2 | go-cross v1.4.3 and v1.5.0 |
| Leaf at height `n` | Raw block hash `h` | `leaf(n, h)` |
| Last proof for odd `c` | `d` elements starting with `"0x"` | `d - 1` elements |
| Other proofs | `d` elements | `d` elements |

A full-length proof can have the same shape in both formats.
Removing an empty element from an old proof cannot convert its leaves or siblings.
Producers and consumers MUST agree on the format for each checkpoint and retain OIP-15 verification for historical roots created with raw leaves.

## Test Cases

For blocks 100 through 104, use 32 repetitions of byte `n - 99` as the hash at height `n`.
The OIP-54 root is `0x2840dff574efea4e4fd15d64a1954654b4a2afede395bbfbc40a9c5a083d24ed`.

### Block 102

With parameters `["0x66", "0x64", "0x68"]`, the result has all three siblings.

```json
[
  "0x3f17efbd3067581b2213b27d5f8def82471e2741e531136bf91f7af939f21f83",
  "0x586c4ebfc18d6ff34a06f7461e78a69ea31f2b28fcd970c4ffa59aa54c9005cd",
  "0x232e601b094e77857dd0ed5d4e4a491fd1679cc786724f7676cb872bd4e482f9"
]
```

Keep the hash and proof for 102 and change only the claimed number to 103.
The proof length still matches, but verification MUST fail because the leaf changes.

### Block 104

With parameters `["0x68", "0x64", "0x68"]`, the result skips the absent leaf sibling and retains `Z` at the next level.

```json
[
  "0x0000000000000000000000000000000000000000000000000000000000000000",
  "0x098345d67c99d856cac50938e331f76af6626e26e5cbbe14ec5c75137d70d633"
]
```

Prepending `"0x"`, dropping `Z` or replacing `Z` with `"0x"` MUST fail verification.

## Reference Implementation

The reference client is [go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).

- [RPC, leaf encoding, tree and proof construction](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/crossapi.go)
- [Block number decoding](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/rpc/types.go)
- [Request tests and proof vectors](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/crossapi_test.go)

The [verification record](../assets/oip-54/verification.md) covers the release boundary, test results and verification limits.

## Implementation and Activation

This interface change requires no consensus fork.
The serving client applies its proof construction even to ranges that predate the upgrade.
Checkpoint publishers, relayers and verifiers must coordinate the switch and preserve access to proofs for older roots.
The first checkpoint using this format on each service remains unverified.

## Security Considerations

A provider can return a proof and a matching root for arbitrary data.
Verifiers MUST authenticate the checkpoint independently of the proof response.
The leaf commits to the claimed number and hash, while the network and range still come from the checkpoint record.
Sorted pairs do not establish the physical position of a leaf or prove that the publisher included every height exactly once.

A request can read 86,400 headers and build a tree with 131,072 leaf positions.
Providers should limit requests to bound CPU, memory and storage reads.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
