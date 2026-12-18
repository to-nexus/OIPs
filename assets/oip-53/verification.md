# OIP-53 Implementation Verification

On 2026-12-17, the checks below used [go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9) for [OIP-53](../../OIPs/oip-53.md).

## Source Inspection

| Source | Behavior checked |
| --- | --- |
| [Fork predicates](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go) and [network presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go) | BreakpointBravo on the child, PoSA on the parent and the timestamps in [OIP-37](../../OIPs/oip-37.md). |
| [Istanbul extra data](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go) and [header hashing](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/block.go) | The filter preserves `ParentCommit` and encodes both preceding lists. |
| [Backend](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/engine.go) and [proposal verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/backend.go) | Header and proposal verification use the snapshot at the grandparent for the parent's seal. |
| [Engine](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go) | `ParentCommitRequired`, preparation, exact reuse of a verified seal and full verification of other certificates. |
| [Finalization](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go) | `parentRound`, `filterRecentlyActive` and construction of the slash call from the remaining targets. |

## Focused Go Tests

All ten selected top-level tests passed in a clean export of the tag with Go 1.27.1 on darwin/arm64.
Run from the go-cross root.

```sh
go test -mod=readonly -count=1 ./core/types ./consensus/istanbul/engine \
  -run '^(TestIstanbulExtraDecodeRLP|TestIstanbulFilteredHeaderWithRound|TestIstanbulExtraParentCommit|TestEnginePrepare|TestEngineVerifyCommittedSeals|TestEngineVerifyParentCommit|TestBLSSigners|TestEngine_OfflineProposers|TestEngine_Finalize|TestEngine_MitigateSlashedValidators)$'
```

| Test source | Coverage |
| --- | --- |
| [Header tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul_test.go) | Optional-field decoding, reuse of a decoder, round filtering and commitment to the nested certificate. |
| [Engine tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine_test.go) | Preparation across the fork, missing and unexpected certificates, genesis, quorum, canonical bitsets, wrong rounds and matching local seals. |
| [Finalization tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus_test.go) | Certified versus local round, the sixth and seventh certificates for three validators, early termination and omission of successful or reverting calls. |

## Signed Test Vector

A local `VerifyParentCommit` test used two valid seals for one parent.
The synthetic headers isolate certificate hashing and verification, omitting the randomness reveal and other import requirements.

- Set London to block 0, Breakpoint to time 0, BreakpointBravo to time 3 and the PoSA epoch length to 1000.
- For validator index `i` from 0 through 3, encode `i + 1` as a 20-byte address and a 32-byte test BLS secret key, both big-endian.
  Derive the public keys and signatures using [OIP-23](../../OIPs/oip-23.md).
- Use the 15 base header fields in Ethereum RLP order.
  Set all unspecified numeric fields to zero and all unspecified fixed-length fields to zero bytes of their declared size.
  Use 32 zero bytes of vanity, empty extra-data lists, an empty reveal and no vote.
- Give `P` number and timestamp 2 and `C` number and timestamp 3.
  Use the original Istanbul prefix for `P` and version 2 for `C`, each followed by 16 zero bytes.
  Set `C.parentHash = blockHash(P)`.
- Seal the local `P` at round 1 with indices 0, 1 and 2 (bitset `[7]`).
  For `C.parentCommit`, aggregate signatures over `sealHash(P, 2)` from indices 0, 1 and 3 (bitset `[11]`).
  Leave the child's own commit fields empty.

```text
blockHash(P)   = 0x5b8e7c04c5be3c7572fa12e3cc19fbe9c592d743784a370302300801b29db799
sealHash(P, 2) = 0x58c904bdac6216b6994d734137be95b3b6a8f4523812d55046cd9a13f458372f
parentSeal     = 0x9412c840aa35a0422b296370f63ae605ea726de1a1b99536c7093bf4c4659cc141c4c097fc7966c79ddea557f993fe5207a8f901110645b6259563909b5ad03c68c99e0d38fde85035425183c83f34bf7207c3dd50ed8be81f93cc3e284043e6
blockHash(C)   = 0x8a9ac142c54d300b503742736dc5649c933a602bb8c3e27c92c9d798ea2253ed
sealHash(C, 3) = 0xfde13ab06a0f94e007a1a05f5e81be15dd89eb06d229b88235d2869217ec9f8b
```

Both seals yielded the same parent hash.
The child certificate verified against the local parent until the test swapped public keys 0 and 2.
Changing the nested round to 3, appending a zero word to `[11]`, shortening the seal or flipping one signature bit each changed both child hashes and failed verification.
Changing only the child's own round, seals and signer bitset preserved both hashes at a fixed signing round.
A separate RLP encoder and `cast keccak` reproduced all four hashes.

## Verification Limits

The signed vector uses the client's BLS implementation.
The [OIP-23 rotation test](../oip-23/verification.md#signed-header-vector) verified an alternative certificate for an epoch parent against the outgoing keys and the child against replacement keys.
The [archive checks](../oip-23/verification.md#archive-checks) verified the first ZoneZero certificate at the Bravo boundary.
The [OIP-26 replay](../oip-26/verification.md#historical-replay) covered pre-Bravo membership changes and the Bravo boundary separately.
The [signed rotation](../oip-26/verification.md#signed-rotation) verified the certified round and address filtering across an index change.
Replay with a rotation at Bravo, mainnet activation and deployed binaries remain unverified.
