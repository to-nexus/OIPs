# OIP-53 Implementation Verification

On 2026-12-21, checks compared [OIP-53](../../OIPs/oip-53.md) with [go-cross v1.5.0][release], archived ZoneZero blocks and two local chains.

## Implementation Review

The [approved v1.4.2 revision](https://github.com/to-nexus/go-cross/pull/94#pullrequestreview-5823460313) included the certificate rules and matched the merged tree.
The approval covered the client change.

| Source | Behavior checked |
| --- | --- |
| [Fork predicates](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go) and [network presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go) | BreakpointBravo on the child, PoSA on the parent and the timestamps in [OIP-37](../../OIPs/oip-37.md). |
| [Istanbul extra data](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go) and [header hashing](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/block.go) | The filter preserves `ParentCommit` and encodes both preceding lists. |
| [Header](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/engine.go#L107-L146) and [proposal verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/backend.go#L267-L295) | Both paths use the grandparent snapshot for the parent's seal. |
| [Preparation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L889-L900) and [verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L706-L782) | The producer copies the local parent seal. A verifier can reuse its verification only when the round, bitset and signature all match. |
| [Finalization](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go#L523-L632) | The certified round determines missed proposers. Recent signers are excluded by address. |

## ZoneZero Activation

The [archive checks](../oip-35/verification.md#archive-checks) verified the signed headers at heights 44,834,400, 44,834,405–44,834,407 and 44,834,700 on ZoneZero (chain ID 612044).
Block 44,834,405 had no certificate.
At timestamp `1794286800`, block 44,834,406 certified that original-prefix parent.
Block 44,834,407 certified a version 2 parent that already contained a certificate.
Removing the certificate from either Bravo header caused `ErrInvalidParentCommit`.

The [historical replay](../oip-26/verification.md#historical-replay) reproduced the state and receipt roots of blocks 44,834,405–44,834,407.
Both certified rounds were zero.
The transition fell between validator epochs.

## Validator Rotation

The [import test](rotation_test.go) starts Bravo at epoch block 2 in one chain and at child block 3 in the other.
The initial snapshot has two validators.
The genesis `ValidatorSet` contract holds the single remaining validator with a new BLS key.
The client reads that contract at block 1 to check the epoch list during proposal verification and import.

Both outgoing keys seal block 2 at round zero.
Block 3 carries their round-one certificate for the same parent, forcing full verification.
Only the replacement key signs block 3.
Both chains imported all three blocks with one successful reward transaction each and no slash.

Removing the certificate, signing it with the incoming key or changing its round caused `ErrInvalidParentCommit` in both proposal and header verification.
The test re-signs each modified child before checking its header.
The [four-validator test](../oip-23/verification.md#signed-header-vector) also changes the signer subset, and the [recent signer test](../oip-26/verification.md#signed-rotation) moves a signer to a different index.

## Focused Go Tests

Eleven release tests and both rotation cases passed with Go 1.27.1 on darwin/arm64.
Run from the OIPs root with `GO_CROSS` pointing to [v1.5.0][release].

```sh
(
  set -eu
  base="$PWD/assets/oip-53"
  cd "${GO_CROSS:-../go-cross}"
  overlay=$(mktemp)
  printf '{"Replace":{"%s/consensus/istanbul/backend/oip53_test.go":"%s/rotation_test.go"}}\n' \
    "$PWD" "$base" > "$overlay"
  go test -mod=readonly -count=1 -v -overlay="$overlay" \
    ./core/types ./consensus/istanbul/engine ./consensus/istanbul/backend \
    -run '^(TestOIP53_Rotation|TestIstanbulExtraDecodeRLP|TestIstanbulFilteredHeaderWithRound|TestIstanbulExtraParentCommit|TestEnginePrepare|TestEngineVerifyBlockProposal|TestEngineVerifyCommittedSeals|TestEngineVerifyParentCommit|TestBLSSigners|TestEngine_OfflineProposers|TestEngine_Finalize|TestEngine_MitigateSlashedValidators)$'
)
```

| Test source | Coverage |
| --- | --- |
| [Header tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul_test.go) | Optional-field decoding, reuse of a decoder, round filtering and commitment to the nested certificate. |
| [Engine tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine_test.go) | Preparation across the fork, missing and unexpected certificates, genesis, quorum, canonical bitsets, wrong rounds and matching local seals. |
| [Finalization tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus_test.go) | Certified versus local round, the sixth and seventh certificates for three validators, early termination and omission of successful or reverting calls. |

## Signed Test Vector

A local `VerifyParentCommit` test reproduced the 2026-12-17 vector with two valid seals for one parent.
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

The ZoneZero transition, replay and signed rejection cases support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).
The archive checks trust the starting epoch.
The local chains use the client's BLS implementation and seed the replacement set directly, so they do not test the election process.
Mainnet activation, deployed binaries, minimum releases and independent-client agreement remain unverified.

The transition pull request must identify this path, summarize the evidence and limits and record affected client maintainers' review.
The author and editor must confirm accuracy before merge.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
