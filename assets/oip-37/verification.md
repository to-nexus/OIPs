# OIP-37 Implementation Verification

On 2026-12-21, checks compared [OIP-37](../../OIPs/oip-37.md) with [go-cross v1.5.0][release], archived ZoneZero blocks and local activation tests.

## Implementation Review

The [original revision](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) inspected on 2026-10-29 implemented digest version 2 and the omission check without parent certificates.
The [approved v1.4.2 revision](https://github.com/to-nexus/go-cross/pull/94#pullrequestreview-5823460313) included certificates and recent signer filtering and matched the merged tree.
That approval covered the client changes.

The [activation predicate](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L802-L826) checks London and the child's timestamp.
The [network presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L13-L89) give Bravo and Osaka the same timestamp on each network.

## ZoneZero Activation

The [header checks](../oip-35/verification.md#archive-checks) verified signatures, both filtered hashes and contract-visible `PREVRANDAO`.
The [replay test](../oip-26/verification.md#historical-replay) reproduced the state and receipt roots of the three transition blocks and three later blocks with mitigation.

| ZoneZero block | Observation |
| ---: | --- |
| 44,834,400 | Swapping the published epoch keys preserved both hashes. |
| 44,834,405 | The last original-prefix header had no certificate. |
| 44,834,406 | At timestamp `1794286800`, the first version 2 header certified the original-prefix parent. |
| 44,834,407 | The certified parent itself contained a certificate. Removing the required certificate from either Bravo header failed validation. |
| 44,834,700 | Swapping epoch keys changed both hashes and invalidated the aggregate signature. |
| 44,902,806, 44,989,206 and 45,075,606 | Removing `mitigate` from each local copy triggered the [omission check](../oip-36/verification.md#historical-replay) before the council update. |

The sampled Bravo certificates all had round zero and the transition fell between epochs.
The following local tests cover cases absent from those blocks.

| Test | Result |
| --- | --- |
| [Validator rotation](../oip-53/verification.md#validator-rotation) | Block import succeeded with Bravo at the epoch or its child. The outgoing keys certified the epoch at a different round from the local commit. Only the incoming key signed the child. |
| [Recent signers](../oip-26/verification.md#signed-rotation) | A missed proposer who signed at an earlier index was excluded by address. A different signer at that index did not exempt the proposer. |
| [Optional calls](../oip-36/verification.md#boundary-tests) | An empty target list skipped the trial. Missing or mismatched calls triggered rejection from Bravo only when the trial succeeded. Trial effects were discarded. |
| [Mainnet preset](../oip-35/verification.md#local-boundary-tests) | Reusing signed reveals at synthetic times immediately before and at the configured timestamp changed the prefix and `PREVRANDAO` while preserving the digest tail. |

## Fork Identifiers

The [fork ID test](forkid_test.go) uses each preset's genesis and synthetic head times around `T = breakpointBravoTime`.
The client [deduplicates equal timestamps](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/forkid/forkid.go#L247-L300).
An independent CRC32 calculation used the [genesis hashes](../../OIPs/oip-12.md#fork-identifiers) followed by each listed timestamp as eight big-endian bytes.

| Network | Timestamps before T | ID at T − 1 (hash, next) | ID at T (hash, next) |
| --- | --- | --- | --- |
| ZoneZero | 1778814000, 1781240400 | `(0x88d73a5c, 1794286800)` | `(0x4b760fd8, 0)` |
| ONEchain mainnet | 1780282800 | `(0x3950beda, 1797919200)` | `(0x0824211c, 0)` |

At `T`, the filter accepted the preceding checksum with `next = T` and rejected it with `next = 0` or `next = T + 1`.
Removing either Bravo or Osaka from a copy of each preset left both IDs unchanged.
The [local configuration check](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L1126-L1137) detected the missing Bravo timestamp at `T` and reported a rewind time of `T − 1`.

Run from the OIPs root with `GO_CROSS` pointing to [v1.5.0][release].
The recorded run used Go 1.27.1.

```sh
(
  set -eu
  base="$PWD/assets/oip-37"
  cd "${GO_CROSS:-../go-cross}"
  overlay=$(mktemp)
  printf '{"Replace":{"%s/core/forkid/oip37_test.go":"%s/forkid_test.go"}}\n' \
    "$PWD" "$base" > "$overlay"
  go test -mod=readonly -count=1 -v -overlay="$overlay" ./core/forkid -run '^TestOIP37_ForkID$'
)
```

## Verification Limits

The archive checks trust the starting epoch and use execution witnesses from one archive.
The local tests control the validator sets and timestamps.
Mainnet activation, live peer behavior, deployed versions, minimum releases and independent-client agreement remain unverified.

## Registration Review

The five finalized dependencies, ZoneZero replay and local boundary tests support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).
The transition pull request must identify this path and summarize the evidence and limits.
Before merge, the author and editor must confirm accuracy and the pull request must record [agreement from the responsible maintainers or participants](../../OIPs/oip-1.md#final-and-living).

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
