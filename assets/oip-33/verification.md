# OIP-33 Implementation Verification

On 2026-12-18, the checks compared [OIP-33](../../OIPs/oip-33.md) with [go-cross v1.5.0][release], ten archived blocks and a local Istanbul chain with separate Cancun and Prague activations.

## Implementation Review

| Reviewed change | Scope |
| --- | --- |
| [go-cross #43](https://github.com/to-nexus/go-cross/pull/43#pullrequestreview-3204028909) | Istanbul header checks and construction of the Cancun and Prague fields. |
| [go-cross #80](https://github.com/to-nexus/go-cross/pull/80#pullrequestreview-5514505894) | Skipping the BeaconRoots call for a zero root on Istanbul. |
| [go-cross #94](https://github.com/to-nexus/go-cross/pull/94#pullrequestreview-5823460313) | Istanbul engine selection for verification and finalization, covered by [OIP-4](../oip-4/verification.md#implementation-review). |

The reviewed code matched the corresponding merged changes.
These approvals cover the cited client revisions only.
The original inspection on 2026-10-29 found the zero-root check in [revision `4c0838f`](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/state_processor.go#L266-L270).
The earlier processors in the [OIP-31 replay](../oip-31/verification.md#historical-replay) called the empty BeaconRoots address before the history call.
Both produced the recorded state and receipt roots at activation and its child.

| v1.5.0 path | Observed behavior |
| --- | --- |
| [Genesis](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/genesis.go#L560-L597) and [block encoding](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/block.go#L297-L310) | Shanghai at genesis produces a present empty list and its empty trie root. A nil list omits the field. |
| [Block production](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/miner/worker.go#L205-L244) and [header construction](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/miner/worker.go#L354-L372) | Istanbul selects the empty list and zero parent root at Cancun. The Prague request commitment is set inside the Cancun branch. |
| [Istanbul verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L413-L447) | Checks the withdrawal root, parent root and presence of the requests hash. |
| [Body and state checks](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/block_validator.go#L73-L177) | Validates list presence and trie root before execution. Full state validation compares the hash of the resulting requests. |
| [Block processing](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L115-L187) and [mining](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/miner/worker_cross.go#L393-L401) | Istanbul bypasses the post-execution withdrawal, deposit and queue processing. |
| [Pre-execution](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L225-L241) and [zero-root check](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L431-L440) | The Prague history call remains active when the BeaconRoots call is skipped. |

The [announcement handler](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/handler.go#L280-L307) uses single-header verification and full insertion.
The [fetcher](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/fetcher/block_fetcher.go#L600-L619) can reconstruct an empty list from the header.
The [download queue](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/downloader/queue.go#L931-L969) checks received lists against header roots.
[Receipt import](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/blockchain.go#L1580-L1611) validates headers without replaying transactions.
The [stateless check](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/block_validator.go#L157-L177) returns before the requests hash comparison.
The [direct database writer](../oip-4/verification.md#verification-limits) trusts its caller and bypasses validation.

## Archive Checks

| Network | Archive endpoint | First Cancun and Prague block `H` | Timestamp |
| --- | --- | ---: | ---: |
| Mainnet (612055) | `https://mainnet-archive.onechain.nexus:22001` | 34,808,967 | 1780282800 |
| ZoneZero (612044) | `https://testnet-archive.onechain.nexus:22001` | 29,365,581 | 1778814000 |

The timestamps match the [public presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L30-L93).
After checking `eth_chainId`, the probes paired `eth_getBlockByNumber(height, false)` with `debug_getRawBlock(height)` at each height below.
Decoding the raw blocks with go-cross reproduced all ten RPC block hashes and the parent links for each contiguous sample.
Both networks returned the same field layout.

| Height | RLP header fields | RLP block items | Final withdrawals item | Parent beacon root | Requests hash |
| --- | ---: | ---: | --- | --- | --- |
| Genesis | 17 | 4 | `0xc0` | Absent | Absent |
| 1 and `H - 1` | 16 | 3 | Absent | Absent | Absent |
| `H` and `H + 1` | 21 | 4 | `0xc0` | 32 zero bytes | Empty requests hash |

When the final item was present, the RPC response contained `withdrawals: []` and the empty withdrawals root.
Otherwise both keys were absent.
The two commitments have distinct values.

| Field | Value |
| --- | --- |
| Empty withdrawals root | `0x56e81f171bcc55a6ff8345e692c0f86e5b48e01b996cadc001622fb5e363b421` |
| Empty requests hash | `0xe3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` |

At `H` and `H + 1`, `eth_getCode` returned `0x` at the [BeaconRoots, withdrawal queue and consolidation queue addresses](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/protocol_params.go#L268-L280) on both networks.
This checks account contents at those heights only.

## Local Tests

[The overlay](beacon_test.go) used one validator, Shanghai at genesis, Cancun at time 2 and Prague at time 3.
All three non-genesis blocks passed assembly, sealing, header verification and full insertion.
The test read the stored genesis body because [the chain's genesis handle](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/blockchain.go#L471) contains only the header.

- Re-signed headers with premature, missing or incorrect withdrawal and parent roots, or premature or missing requests hashes, failed single-header checks, header and cutoff imports, receipt import and full insertion with and without a head update.
- With the signed header unchanged, full insertion rejected an extra empty list before Cancun and a missing or nonempty list from Cancun.
- A Prague block committing to a request with bytes `0x0102` passed header and [proposal verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L267-L306).
  Both full insertion paths rejected it with `invalid requests hash`.
- Execution traces of these transaction-free blocks recorded no calls before Prague and only the history call at Prague.
  Each execution produced zero requests.

At Prague, each preset's [active system contract list](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L1252-L1281) contained only history storage.
Constructing a synthetic genesis at that timestamp yielded the empty list, zero parent root and empty requests hash.
The [generic fork-order check](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L944-L997) rejected Cancun scheduled after Prague but accepted an unset Cancun.
That omitted-fork configuration falls outside OIP-33 and cannot rely on the reference producer to set the required Prague hash.

## Reproduction

From the OIPs root, set `GO_CROSS` to a clean [v1.5.0][release] source tree.
The command includes the [OIP-4 tests](../oip-4/istanbul_test.go) and the release's worker, announcement and downloader regressions.
All 17 top-level tests passed across four packages with Go 1.27.1.

```sh
(
  set -eu
  base="$PWD/assets"
  cd "${GO_CROSS:-../go-cross}"
  overlay=$(mktemp)
  cat > "$overlay" <<EOF
{"Replace":{
  "$PWD/consensus/istanbul/backend/oip33_test.go":"$base/oip-33/beacon_test.go",
  "$PWD/consensus/istanbul/backend/oip4_test.go":"$base/oip-4/istanbul_test.go"
}}
EOF
  go test -mod=readonly -count=1 -v -overlay="$overlay" \
    ./consensus/istanbul/backend ./miner ./eth/downloader ./eth/fetcher \
    -run '^(TestOIP(4|33)_.*|TestBeacon_.*|TestBlockChain_.*Istanbul|TestVerifyHeaders?|TestWorker_BuildImportParity|TestEmptyBlocks|TestQueue_Deliver|TestFullSequentialAnnouncements)$'
)
```

## Verification Limits

The archives establish the deployed encodings on both networks.
The replay, code review and local tests cover execution, the separate fork predicates and invalid inputs for [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).

The checks did not establish the deployed binaries, when operators first skipped the BeaconRoots call, or independent-client agreement.
The announcement and downloader tests did not exercise malformed blocks over a live network.
The transition pull request must record the evidence, limits and author and editor accuracy checks.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
