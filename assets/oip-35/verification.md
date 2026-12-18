# OIP-35 Implementation Verification

On 2026-12-18, the checks compared [OIP-35](../../OIPs/oip-35.md) with [go-cross v1.5.0][release], six archived headers and two synthetic reveal cases.

## Implementation Review

The original [source inspection](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) on 2026-10-29 predated parent certificates.
The [Bravo change](https://github.com/to-nexus/go-cross/pull/78) introduced the prefix switch.
The [approved v1.4.2 revision](https://github.com/to-nexus/go-cross/pull/94#pullrequestreview-5823460313) matched the merged tree and included certificate encoding.
This approval covered the client change.

| Reference path | Behavior |
| --- | --- |
| [Activation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L802-L818) and [preparation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L834-L880) | The final timestamp selects the prefix independently of the reveal type. |
| [Header verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L485-L617) | Genesis keeps the original prefix. Other blocks require the full digest derived from the verified reveal. |
| [Extra-data encoding](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go#L186-L244) and [filtering](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go#L301-L335) | Empty key lists normalize to absent. A certificate forces both preceding list positions. |

## Archive Checks

The [archive test](archive_test.go) checked the chain ID, heights and parent links from the grandparent through the child.
It used the preceding epoch's address and key pairs to verify the parent and current headers, then checked the parent certificate rule.
The [OIP-23 helper](../oip-23/seal_test.go) rebuilt the filtered RLP separately and checked the aggregate signature.
At each height, an `eth_call` with override code `0x445f5260205ff3` returned the Keccak-256 hash of the full digest.

| Network | Height | Observation |
| --- | ---: | --- |
| ONEchain mainnet (612055) | 52,108,200 | Original prefix and six filtered fields at timestamp 1797583488. |
| ZoneZero (612044) | 44,834,400 | Last epoch before Bravo. The filter removed the published keys. |
| ZoneZero | 44,834,405–44,834,407 | The prefix switched at 44,834,406, timestamp 1794286800. The first certificate covered an original-prefix parent. |
| ZoneZero | 44,834,700 | First epoch after Bravo. The filter kept the ordered keys and certificate. |

The [OIP-24 vectors](../oip-24/vectors.json) give the reveals, digests and opcode results across the ZoneZero transition.
Rerunning the [OIP-26 replay](../oip-26/verification.md#historical-replay) for those three blocks reproduced the state and receipt roots.

### Filtered Hash Vectors

Use the header at each height as input.
The actual commits used round zero.
The second hash uses a synthetic signing round of two to distinguish the two filter inputs.

| Network and height | Block hash | Signing hash at round 2 |
| --- | --- | --- |
| Mainnet 52,108,200 | `0x3ba031afb99b8cbe59fe31e6142feb7c0d81a3a827bd36a2c9c29e2031dae92b` | `0xaf6d39dbd64ce08e9776f8c6e12a21c0f56e8647c1fee3c41e183ac01332abf0` |
| ZoneZero 44,834,400 | `0x0059d0dd8947bbfdd2ca1e513371462b2e8738b1ec7c802585b814539b5ff45d` | `0xb530507d01bc9159f7f281643875ed92201fe64994a07248b639921e473b116e` |
| ZoneZero 44,834,406 | `0xc5fa7da752ed044cee0c159ce393863c04d92e0c9e178669d1761f0dc99e0ed4` | `0x30ed731619e8be202bc63f825892b23e8f26480e15b7efb4011706d737176a5c` |
| ZoneZero 44,834,700 | `0x7140f1bd91edc62b587048772b3218208e270bc575471ccff5f265ee7f045279` | `0x896ece5d9095a5a25f8eb067d9531f1af213583869093c1d67d3318396c40f17` |

Swapping the first two keys preserved both hashes at each original-prefix epoch.
At 44,834,700 it changed both hashes and invalidated the existing aggregate.
Removing the required certificate from version 2 headers failed certificate verification.
The resulting filter inputs had eight fields with keys and six without.

## Local Boundary Tests

The [network presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L30-L89) set mainnet Bravo to `T = 1797919200` (2026-12-22 06:00 UTC).
The [reveal test](reveal_test.go) reuses two signed mainnet payloads because neither signature covers the timestamp.
It runs the [OIP-24 verifier and EVM test](../oip-24/reveal_test.go) at `T - 1` and `T`, keeping the original height, parent digest and reveal.
The ECDSA case disables PoSA in a private copy of the configuration.

| Input height | Synthetic version 2 digest | Expected `PREVRANDAO` |
| --- | --- | --- |
| 34,808,967 (ECDSA) | `0x43726f737320497374616e62756c2e3227dcfb53a248488d57432668bea4d2cd` | `0x28d03a0e0b00829952aab6f9955356bd9dd4d2974a5ca67512ae8c03f0755a8a` |
| 34,808,968 (BLS) | `0x43726f737320497374616e62756c2e3274ec1de4c47ec66b439b273cfc01f932` | `0x8843bfd0e6e7603e4011bf9ffda23bc6690cbeb0bd005d5fe3d207ee2427cf01` |

Both cases preserved the tail and changed the opcode result at `T`.
A swapped prefix or flipped tail bit failed verification.
The [engine tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine_test.go#L42-L195) also covered disabled Bravo, genesis and signed children with and without PoSA.

## Reproduction

Run from the OIPs root with `GO_CROSS` pointing to a clean [v1.5.0][release] source tree.
All ten local tests and both archive runs passed with Go 1.27.1.
The archive checks require historical headers and `eth_call` state overrides.

```sh
(
  set -eu
  base="$PWD/assets"
  cd "${GO_CROSS:-../go-cross}"
  export OIP24_VECTORS="$base/oip-24/vectors.json"
  overlay=$(mktemp)
  cat > "$overlay" <<EOF
{"Replace":{
"$PWD/consensus/istanbul/engine/oip24_test.go":"$base/oip-24/reveal_test.go",
"$PWD/consensus/istanbul/engine/oip35_test.go":"$base/oip-35/reveal_test.go",
"$PWD/consensus/istanbul/backend/oip23_archive_test.go":"$base/oip-23/archive_test.go",
"$PWD/consensus/istanbul/backend/oip23_seal_test.go":"$base/oip-23/seal_test.go",
"$PWD/consensus/istanbul/backend/oip35_test.go":"$base/oip-35/archive_test.go"
}}
EOF
  go test -mod=readonly -count=1 -v -overlay="$overlay" ./consensus/istanbul/engine ./core/types \
    -run '^(TestOIP35_Reveal|TestOIP24_Reveal|TestIstanbulExtraDecodeRLP|TestIstanbulFilteredHeaderWithRound|TestIstanbulExtraParentCommit|TestMakeIstanbulDigest|TestIsIstanbulDigest|TestEnginePrepare|TestMakeMixHashBLS|TestEngineVerifyParentCommit)$'
  for net in mainnet testnet; do
    OIP35_RPC="https://$net-archive.onechain.nexus:22001" \
      go test -mod=readonly -count=1 -v -overlay="$overlay" ./consensus/istanbul/backend -run '^TestOIP35_Archive$'
  done
)
```

## Verification Limits

The ZoneZero transition, signed epochs and replay support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).
The archive test trusts the starting epoch and shares the client's RLP and Keccak routines.
It does not reconstruct the elections.
The synthetic cases exercise reveal verification and the EVM only.
Mainnet boundary headers and replay, deployed binaries, minimum releases and independent-client agreement remain unverified.

The transition pull request must record the registration path, evidence, limitations and affected client maintainers' review.
The author and editor must confirm accuracy before merge.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
