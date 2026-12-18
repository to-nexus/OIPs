# OIP-23 Implementation Verification

On 2026-12-18, the checks compared [OIP-23](../../OIPs/oip-23.md) with [go-cross v1.5.0][release], archived headers and independently signed COMMIT messages.

## Implementation Review

The [BLS approval](https://github.com/to-nexus/go-cross/pull/53#pullrequestreview-3914250815) covered the original message, seal and snapshot changes.
The approved revision differed from the merge only in `cmd/utils/flags.go`.
The approved [byte ordering](https://github.com/to-nexus/go-cross/pull/67#pullrequestreview-4483487171) and [v1.4.2](https://github.com/to-nexus/go-cross/pull/94#pullrequestreview-5823460313) trees matched their merges.
These approvals cover client changes.
The original inspection on 2026-10-29 and the optional-field review on 2026-11-13 used [revision 4c0838f](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156).

| v1.5.0 path | Behavior checked |
| --- | --- |
| [PoSA predicate](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L810-L818) and [snapshot update](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/engine.go#L574-L640) | Breakpoint installs the configured keys. Later PoSA epochs publish the next set. |
| [Message handler](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/core/handler.go#L172-L224), [COMMIT](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/core/commit.go#L95-L174) and [seal verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/backend.go#L342-L377) | The outer signature identifies the validator. The inner seal must match that validator's BLS key and the proposal at the current round. |
| [Assembly](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L201-L244) and [bitset](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L1242-L1270) | The sender's index follows address byte order. Assembly rejects duplicate indices. Verification reconstructs the exact word list. |
| [Header checks](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L621-L733) and [parent lookup](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/engine.go#L111-L146) | Current seals use the parent snapshot. A different parent certificate needs the grandparent snapshot. |
| [Encoding](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go#L186-L244) and [hash filter](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go#L311-L335) | Encoding preserves both signer positions when a certificate follows. Filtering drops current seals and bits, and retains epoch keys under version 2. |

[OIP-24](../oip-24/verification.md#signer-registration) traces two registered BLS keys through the sampled rotations to proposer reveals.
[OIP-55](../oip-55/verification.md#local-evm-integration) covers the later registration ABI.
The [OIP-27 precompile](../oip-27/verification.md#independent-vectors) accepts repeated keys and has no consensus bitset or quorum check.

## Archive Checks

The [archive test](archive_test.go) checked the RPC chain ID, every returned header hash and the parent links across each transition.
It seeded the backend's parent snapshot from the header immediately before Breakpoint or from the preceding PoSA epoch.
It then ran `Backend.VerifyHeader` and let snapshot application select the keys for the child.

| Network | Last ECDSA header | First BLS header | Rotation epoch | Child | Council size |
| --- | ---: | ---: | ---: | ---: | --- |
| Mainnet (612055) | 34,808,967 | 34,808,968 | 35,575,800 | 35,575,801 | 21 to 21, one replacement |
| ZoneZero (612044) | 29,365,581 | 29,365,582 | 31,168,500 | 31,168,501 | 7 to 8, one addition |

Both Breakpoint headers landed at the [configured timestamp](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L30-L93).
Their children followed one second later.
Removing the empty eighth field from either first BLS header preserved the hash and passed verification.
At both rotations the outgoing set verified the epoch and the incoming set verified its child.
Swapping sets failed in go-cross and in the separate [bitset and signature check](seal_test.go).

ZoneZero block 44,834,405 used the original prefix at time 1794286799.
At time 1794286800, block 44,834,406 used version 2 and carried the first required parent certificate.
Its child also passed verification.
Shortening the boundary header to seven or eight fields failed the parent certificate check.

The separate check reconstructed the filtered extra data and verified all eight sampled BLS aggregates below.
The observed rounds were zero.
A different valid quorum can produce a different bitset for the same block hash.

| Network | First PoSA | Rotation epoch | Child of rotation | First Bravo | Child of Bravo |
| --- | --- | --- | --- | --- | --- |
| Mainnet | `0xfd35e` | `0xff35c` | `0x1beb5c` | Unchecked | Unchecked |
| ZoneZero | `0x6e` | `0x6e` | `0xee` | `0x1b` | `0x1b` |

## Signed Header Vector

The [COMMIT test](commit_test.go) uses the mainnet configuration with a synthetic parent at height 299 and Bravo at `breakpointTime + 3`.
It derives four secp256k1 addresses from test scalars 1 through 4 and sorts them by address bytes.
The outgoing BLS keys use scalars 1 through 4 in that order.
Epoch 300 publishes keys 5 through 8 for the same addresses.

The [receiver overlay](receiver.go) starts the core in a prepared view at sequence 300, round 2.
It feeds encoded COMMITs through the release message handler, backend, seal assembly and header verifier.
An invalid outer signature, another validator's inner seal, a round-zero signature and a different proposal digest each left the count at zero.
Repeating the first valid message kept the count at one.
Indices 0, 1 and 3 reached quorum with bitset `[11]`.

```text
blockHash(300)   = 0xfdf2d59df8bd6bbe71e49c2bef3e5309e1ea67702ccc33749480afb5ba85cc2b
sealHash(300, 2) = 0x575b0b133924628354c9ad995e0980d754a7d5f312cf87aefd53b653f026ae69
aggregate        = 0xb3a4aabed55bef7ca3ce5cf97e773427fbda5d33dc4ba3f6c3e995ab396defd976c91d138f7e4fe1f8237b6748907b22066940d761822a9e3b1cb0253c5780f8f147ce9b4845ed15f07b0a1d25eb2f22122057da21f1389652c26f57ec70f0cf
```

The [independent implementation](../oip-27/verification.md#independent-vectors) used `protolambda/bls12-381-util` v0.1.0 to sign the filtered hash and aggregate the signatures.
Its bytes matched the client's [Prysm v5.3.2 and blst backend](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/crypto/bls/bls.go).
Header verification rejected a valid two-signer aggregate, wrong signer selection, unknown bits, a trailing zero word, an empty selection, a changed round, multiple seals, a short signature and a malformed selected key.
Assembly rejected a repeated index.
A separate 65-address test resolved `[2^63, 1]` to indices 63 and 64.

At height 301 the child carried a different valid round-2 certificate for block 300 with bitset `[7]`.
The verifier therefore checked the parent certificate against the outgoing keys.
The child used round 3 and the replacement keys with bitset `[11]`.
Using the replacement keys for the parent or the outgoing keys for the child failed.

## Reproduction

From the OIPs root, set `GO_CROSS` to a clean [v1.5.0][release] source tree.
All 12 local top-level tests and both archive runs passed with Go 1.27.1.
The archive commands use read-only RPC requests and pass the saved JSON batches to the test.

```sh
(
  set -eu
  base="$PWD/assets/oip-23"
  cd "${GO_CROSS:-../go-cross}"
  tmp=$(mktemp -d)
  cat > "$tmp/overlay.json" <<EOF
{"Replace":{
"$PWD/consensus/istanbul/backend/oip23_archive_test.go":"$base/archive_test.go",
"$PWD/consensus/istanbul/backend/oip23_seal_test.go":"$base/seal_test.go",
"$PWD/consensus/istanbul/core/oip23.go":"$base/receiver.go",
"$PWD/consensus/istanbul/backend/oip23_commit_test.go":"$base/commit_test.go"
}}
EOF
  go test -mod=readonly -count=1 -v -overlay="$tmp/overlay.json" \
    ./consensus/istanbul/backend ./consensus/istanbul/engine \
    ./consensus/istanbul/core ./core/types \
    -run '^(TestOIP23_(Commit|WordBoundary)|TestSealIndexes|TestIstanbulExtraDecodeRLP|TestIstanbulFilteredHeaderWithRound|TestIstanbulExtraParentCommit|TestEngineVerifyCommittedSeals|TestEngineVerifyParentCommit|TestWriteCommittedSealsBLS|TestBLSSigners|TestEngineVerifyBlockProposal|TestSnapshotLoadValidatorsByteSorted)$'

  check_headers() {
    endpoint=$1
    shift
    batch='[{"jsonrpc":"2.0","id":0,"method":"eth_chainId","params":[]}'
    for height in "$@"; do
      batch="$batch$(printf ',{"jsonrpc":"2.0","id":%d,"method":"eth_getBlockByNumber","params":["0x%x",false]}' "$height" "$height")"
    done
    curl -fsS --max-time 60 -H 'Content-Type: application/json' \
      --data "$batch]" "$endpoint" -o "$tmp/headers.json"
    OIP23_HEADERS="$tmp/headers.json" go test -mod=readonly -count=1 -v \
      -overlay="$tmp/overlay.json" ./consensus/istanbul/backend -run '^TestOIP23_Archive$'
  }
  check_headers https://mainnet-archive.onechain.nexus:22001 \
    34808966 34808967 34808968 35575500 35575799 35575800 35575801
  check_headers https://testnet-archive.onechain.nexus:22001 \
    29365580 29365581 29365582 31168200 31168499 31168500 31168501 \
    44834400 44834404 44834405 44834406 44834407
)
```

## Verification Limits

Archived headers establish the observed switch to BLS and the snapshot change at each sampled rotation.
The signed vector checks a nonzero round and alternative parent certificate using the same snapshots as the message and header paths.
Together with the implementation review they support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).

The tests trusted the starting snapshots and did not recompute the sampled elections, replay full state or run a live validator network.
The [OIP-26 replay](../oip-26/verification.md#historical-replay) separately verified state and receipt roots for the children of two ZoneZero membership changes and across the Bravo boundary.
The separate signature check shares go-cross header types, RLP and Keccak routines.
Mainnet Bravo activation, deployed binaries and minimum releases remain unverified.
The transition pull request must record the evidence, limits and author and editor accuracy checks.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
