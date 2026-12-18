# OIP-32 Implementation Verification

On 2026-12-18, the checks compared [OIP-32](../../OIPs/oip-32.md) with [go-cross v1.5.0][release], archive responses and locally assembled Istanbul blocks.

## Implementation Review

| Reviewed change | Scope |
| --- | --- |
| [go-cross #43](https://github.com/to-nexus/go-cross/pull/43#pullrequestreview-3204028909) | Blob execution, header checks and sidecar availability. |
| [go-cross #53](https://github.com/to-nexus/go-cross/pull/53#pullrequestreview-3914250815) | Istanbul pool rejection of type `0x03`. |
| [go-cross #80](https://github.com/to-nexus/go-cross/pull/80#pullrequestreview-5514505894) | Breakpoint schedule selection, fee calculation and sidecar version selection. |

The approved revisions matched the merged blob code.
The first two differed from the merges only in `version/version.go` and `cmd/utils/flags.go` respectively.
The third matched the entire merged tree.

The [historical mainnet](https://github.com/to-nexus/go-cross/blob/1646df77cdfcf32e5f5c828560672f1384f590d2/consensus/misc/eip4844/eip4844.go#L98-L159) and [ZoneZero](https://github.com/to-nexus/go-cross/blob/bbfcdb49559801ed8a5bcefa3a312359897489aa/consensus/misc/eip4844/eip4844.go#L98-L159) selectors used the Prague timestamp for the maximum and target.
Prague and Breakpoint coincided on both networks.
In v1.5.0 the [execution selector](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/misc/eip4844/eip4844.go#L55-L94) also checks Breakpoint directly.
The [preset schedules](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L33-L95) use the [Prague defaults](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L240-L251) from [EIP-7691](https://eips.ethereum.org/EIPS/eip-7691).

The [`eth_config` implementation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/api.go#L1411-L1440) instead looks up the [latest fork by name](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L1177-L1249).
In a synthetic configuration with Cancun and BreakpointBravo active but Prague, Breakpoint and Osaka unset, this lookup returned Prague while execution selected Cancun.
Neither public preset has that combination.

## Archive Checks

| Network | Archive endpoint | First Cancun and Prague block `H` | Timestamp | Sampled head |
| --- | --- | ---: | ---: | ---: |
| Mainnet (612055) | `https://mainnet-archive.onechain.nexus:22001` | 34,808,967 | 1780282800 | 52,094,030 |
| ZoneZero (612044) | `https://testnet-archive.onechain.nexus:22001` | 29,365,581 | 1778814000 | 48,116,924 |

On both endpoints, `eth_chainId` matched `eth_config.current.chainId`.
The reported `current.blobSchedule` was `{"target":6,"max":9,"baseFeeUpdateFraction":5007716}`.
The current fork timestamp was `1780282800` on mainnet and `1794286800` on ZoneZero.
The latter is the [ZoneZero Osaka timestamp](../oip-27/verification.md#archive-checks).
These responses describe the current configuration at inspection time.

The following probes used the same boundary blocks as the [OIP-31 replay](../oip-31/verification.md#historical-replay).

- `eth_getBlockByNumber` confirmed the parent links.
  Both blob gas fields were absent at `H - 1` and zero at `H` and `H + 1`.
- `eth_feeHistory` for three blocks ending at `H + 1` returned zero blob usage and blob base fees of 0, 1 and 1 wei per blob gas, followed by 1 for the next block.
- `eth_call` with a code override of `0x4a60005260206000f3` at `0x0000000000000000000000000000000000032032` probed `BLOBBASEFEE`.
  It failed with an invalid opcode at `H - 1` and returned 1 at both `H` and `H + 1`.
  On ZoneZero it also returned 1 at blocks 44,834,405 and 44,834,406.
- `eth_getBlobSidecars(H, true)` returned `null` on both networks.
  [OIP-10](../../OIPs/oip-10.md#sidecar-rpc) explains why this response alone cannot establish historical availability.

## Local Tests

| Test | Result |
| --- | --- |
| [Schedule](schedule_test.go) | Both presets selected Prague at Breakpoint and Osaka. Header checks accepted the exact limits and rejected one extra blob, missing fields, unaligned usage and incorrect excess. |
| [Block assembly and import](blocks_test.go) | Seven signed blocks passed proposal verification and import. Full sidecars read back from the database matched the originals. Removing a sidecar or changing a blob while keeping its commitment caused rejection in both paths. |
| [RPC versions](rpc_test.go) | With one blob, filling and signing used version 0 at Prague. At Osaka, filling kept version 0 and signing used version 1. Filling with seven hashes failed at both forks. |

At an excess of 5,007,716, the blob base fee was 4 wei per blob gas under Cancun and 2 under Prague and Osaka.
With six parent blobs, zero parent excess and a 1 gwei execution base fee, the Osaka child retained zero excess.

The block tests copied each public preset, moved the fork times inside the availability window and used a single local validator with PoSA disabled.
Both chains started with a nine-blob Prague block followed by a one-blob child with 393,216 excess blob gas.
A third chain inserted a six-blob Cancun block first.
Its Prague child had zero excess, confirming use of the child's target.

The [pool validator](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/txpool/validation.go#L86-L102) rejected every signed test transaction even with type and size filters set to admit it.
The tests supplied the transactions directly to local block assembly.
A separate Osaka execution on a state copy rejected the nine-blob transaction under the [six-blob transaction limit](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L680-L704).
The [RPC argument check](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/transaction_args.go#L128-L134) applies that limit before Osaka as well.

The [miner filter](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/miner/worker.go#L655-L661) and [raw submission conversion](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/api.go#L1947-L2014) retain version 0 on Istanbul.
The [signing path](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/api.go#L2160-L2202) selects version 1 for supplied blobs at Osaka.
These choices do not enable public pool admission.

## Reproduction

From the OIPs root, set `GO_CROSS` to a clean [v1.5.0][release] source tree.
The overlays add only tests.
The following command passed all 18 top-level tests across six packages with Go 1.27.1.

```sh
(
  set -eu
  base="$PWD/assets/oip-32"
  cd "${GO_CROSS:-../go-cross}"
  overlay=$(mktemp)
  cat > "$overlay" <<EOF
{"Replace":{
  "$PWD/consensus/misc/eip4844/oip32_test.go":"$base/schedule_test.go",
  "$PWD/consensus/istanbul/backend/oip32_test.go":"$base/blocks_test.go",
  "$PWD/internal/ethapi/oip32_test.go":"$base/rpc_test.go"
}}
EOF
  go test -mod=readonly -count=1 -v -overlay="$overlay" \
    ./consensus/misc/eip4844 ./consensus/istanbul/backend ./consensus/istanbul/core \
    ./core ./core/rawdb ./internal/ethapi \
    -run '^(TestOIP32_.*|TestCalcExcessBlobGas.*|TestCalcBlobFee.*|TestFakeExponential|TestIsDataAvailable.*|TestCheckDataAvailableInBatch|TestBlockBlobSidecarsStorage|TestRoundChange_ReproposesPreparedBlockWithSidecars|TestRPCGetBlobSidecars|TestGetBlobSidecarByTxHash|Test(Send|Fill|Sign)BlobTransaction)$'
)
```

## Verification Limits

The archive checks establish the header and opcode transition.
Zero usage cannot distinguish the two schedules' limits or fee fractions.
The configured values, implementation reviews and local boundary tests supply that evidence for [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).

No public transaction was submitted.
These checks did not establish production of blocks containing blobs on either network, multi-validator delivery, historical retention or independent-client agreement.
Deployed binaries and minimum compatible releases remain unverified.
The transition pull request must record the evidence, limits and author and editor accuracy checks.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
