# OIP-21 Implementation Verification

On 2026-12-17, the checks compared [OIP-21](../../OIPs/oip-21.md) with two go-cross registries, independent Solidity builds and archived state on ONEchain mainnet and ZoneZero.
The [original inspection](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) was on 2026-10-29.

## Implementation Review

| Scope | Reference and review |
| --- | --- |
| ZoneZero Breakpoint | [Registry at `bbfcdb4`](https://github.com/to-nexus/go-cross/blob/bbfcdb49559801ed8a5bcefa3a312359897489aa/contracts/upgrade.go), including the [original calls](https://github.com/to-nexus/go-cross/pull/55#pullrequestreview-4286884152) and [StakeHub update](https://github.com/to-nexus/go-cross/pull/57#pullrequestreview-4288515281). |
| Mainnet Breakpoint | [Mainnet upgrade review](https://github.com/to-nexus/go-cross/pull/64#pullrequestreview-4387235791) and [v1.5.0 registry][registry]. Its default entry replaced the earlier ZoneZero registry. |
| ZoneZero BreakpointAlpha | [Testnet patch review](https://github.com/to-nexus/go-cross/pull/68#pullrequestreview-4531156871) and [restoration in v1.4.2](https://github.com/to-nexus/go-cross/pull/94#pullrequestreview-5823460313). The [v1.5.0 patch][alpha] applies only to chain 612044. |

The linked approvals cover client changes.
In v1.5.0, the [fork predicates][predicates] and [network presets][presets] select the entries.
[Finalization and assembly][engine] both apply the registry before constructing initialization calls.
The [slot constants][slots] and [BLS conversion][bls] determine storage writes and ValidatorSet key encoding.
The mainnet StakeHub predates the [new registration ABI](../oip-55/verification.md#source-revisions) and [validator suspension entry point](../oip-58/verification.md#release-boundary).
The initializers pass the [pool address](../oip-57/verification.md#release-tests) without deploying the pool.

## Archive RPC Checks

Using the [OIP-19 endpoints and block hashes](../oip-19/verification.md#archive-rpc-checks), the checks compared each boundary block with its parent and child.
They used `eth_getCode`, `eth_getTransactionCount` and `eth_getStorageAt` at explicit heights, plus `eth_getBalance` before and at Breakpoint.
The vectors include the block identity, public PoSA inputs, per-call gas, selectors, Keccak-256 hashes of complete calldata and nonempty runtime hashes.
The inputs came from decoding StakeHub and RewardHub transactions and were checked against the client presets.

| Network and vector | Prague and Breakpoint block | Installed state |
| --- | --- | --- |
| [Mainnet, 612055](mainnet.json) | 34,808,967 | Four proxies and four implementations. Prefunded ValidatorSlash kept its balance and nonce 0. |
| [ZoneZero, 612044](zonezero.json) | 29,365,581 | Direct ValidatorSet and ValidatorSlash, two proxies and two implementations. Prefunded StakeHub kept its balance and its nonce rose from 0 to 1. |

Among the ten addresses checked, only CrossEx had code in either parent.
Its runtime changed and its nonce remained zero.
Each proxy pointed to its listed implementation, with initializers disabled on the implementation.
All installed runtimes matched the next block.
The [four signed calls](../oip-19/verification.md#historical-initializers) used the network-specific ABI.

For each boundary height `H`, history slots `(H - 1) % 8191` and `H % 8191` were zero at both `H - 1` and `H`.
At `H + 1`, only the latter held the hash of `H`.
The [OIP-31 replay](../oip-31/verification.md#historical-replay) confirmed when that hash became visible to ordinary transactions on both networks.

### ZoneZero BreakpointAlpha

Block 31,791,033 at timestamp `1781240400` had hash `0x6b54284c111c4bf05fa4e70acb6e48c1f6fcd5433b83209353f26d1e6b6209fc`.
Only `0x1001`, `0x1004`, `0xa001` and `0xa004` changed code among the sampled addresses.
Their new runtimes matched the mainnet vector.
Both proxies received the implementation pointers and administrator specified in [OIP-21](../../OIPs/oip-21.md#zonezero-breakpointalpha).
ValidatorSlash slots 4 and 5 changed from `50, 0` to `4, 50`.
StakeHub already pointed to `0xca57ede3fe182a2706ed963e377f6daa7000a002` in the parent and retained that pointer.
The only transaction to the four system addresses was a RewardHub distribution.

## Runtime Builds

The cross-contracts revisions are [internal verification sources](../../README.md#verification-sources) and require repository access.
Use one directory per revision named by its seven-character prefix, with the revision's `src`, `foundry.toml`, `remappings.txt`, `soldeer.lock` and installed dependencies.
The builds used Foundry 1.9.0, via IR, 200 optimizer runs, OpenZeppelin Contracts and Contracts Upgradeable 5.4.0, and forge-std 1.10.0 for CrossEx or 1.15.0 otherwise.

| cross-contracts revision | Target | Compiler and metadata |
| --- | --- | --- |
| [`4220afc`](https://github.com/to-nexus/cross-contracts/tree/4220afc0d36775ff52177f501dd1c165444d7f4c) | CrossEx on both networks | 0.8.28, Cancun, IPFS |
| [`5cbc608`](https://github.com/to-nexus/cross-contracts/tree/5cbc608bd77ef186120308ec8219a016197efba2) | Mainnet ValidatorSet, StakeHub and ValidatorSlash, also the two Alpha implementations | 0.8.30, Prague, no CBOR |
| [`373dfdd`](https://github.com/to-nexus/cross-contracts/tree/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6) | Mainnet RewardHub | 0.8.30, Prague, no CBOR |
| [`c6d634a`](https://github.com/to-nexus/cross-contracts/tree/c6d634a6b498d3babd21992082b95c1714030241) | Original ZoneZero contracts and the shared ERC-1967 proxy | 0.8.30, Prague, IPFS |

```sh
(cd 4220afc && forge build --offline --use 0.8.28 src/CrossEx.sol)
(cd 5cbc608 && forge build --offline src/ValidatorSet.sol src/StakeHub.sol src/ValidatorSlash.sol)
(cd 373dfdd && forge build --offline --no-metadata src/RewardHub.sol)
(cd c6d634a && forge build --offline \
  --remappings 'forge-std-1.10.0/=dependencies/forge-std-1.10.0/src/' \
  src/ValidatorSet.sol src/StakeHub.sol src/RewardHub.sol src/ValidatorSlash.sol \
  dependencies/@openzeppelin-contracts-5.4.0/proxy/ERC1967/ERC1967Proxy.sol)
```

The extra forge-std mapping reproduces the ZoneZero metadata.
For each `out/<name>.sol/<name>.json`, decode `deployedBytecode.object` as bytes.
At each compiler-reported `deployedBytecode.immutableReferences` offset for UUPS `__self`, insert the 32-byte left-padded implementation address from the installation table.
Leave runtimes without immutable references unchanged and retain all compiler metadata.
All ten distinct Solidity runtimes matched the archived bytes and the corresponding client artifacts.
The Prague runtime came from [go-cross][history] and matched the history hash in both vectors.

## Reproducing the Tests

From the OIPs repository root, use clean go-cross checkouts at [v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9) and [`bbfcdb4`](https://github.com/to-nexus/go-cross/commit/bbfcdb49559801ed8a5bcefa3a312359897489aa).
Set `GO_CROSS` and `GO_CROSS_ZONEZERO` to override the respective paths.
The overlays add [initialization tests](boundary_test.go) to both clients and [registry tests](registry_test.go) to v1.5.0.

```sh
base="$PWD/assets/oip-21"
(
  cd "${GO_CROSS:-../go-cross}" || exit 1
  export OIP21_VECTOR="$base/mainnet.json"
  overlay=$(mktemp)
  printf '{"Replace":{"%s/consensus/istanbul/engine/oip21_test.go":"%s/boundary_test.go","%s/contracts/oip21_test.go":"%s/registry_test.go"}}\n' \
    "$PWD" "$base" "$PWD" "$base" > "$overlay"
  go test -mod=readonly -count=1 -v -overlay="$overlay" ./contracts ./consensus/istanbul/engine ./core \
    -run '^(TestOIP21_.*|TestSystemContractUpgrade_BreakpointMainnet|TestTryUpdateSystemContract|TestInitSystemContract|TestMakeGenesis)$'
)
(
  cd "${GO_CROSS_ZONEZERO:-../go-cross-zonezero}" || exit 1
  export OIP21_VECTOR="$base/zonezero.json"
  overlay=$(mktemp)
  printf '{"Replace":{"%s/consensus/istanbul/engine/oip21_test.go":"%s/boundary_test.go"}}\n' \
    "$PWD" "$base" > "$overlay"
  go test -mod=readonly -count=1 -v -overlay="$overlay" ./contracts ./consensus/istanbul/engine \
    -run '^(TestOIP21_Breakpoint|TestTryUpdateSystemContract|TestInitSystemContract)$'
)
```

Both runs passed with Go 1.27.1 on darwin/arm64.

| Test | Observed result |
| --- | --- |
| `TestOIP21_Breakpoint` | Both presets matched the decoded inputs. Assembly reproduced all four calldata hashes and receipt gas values per network. Import from the same synthetic pre-state reproduced the state root, receipt root and gas total. Runtime hashes, prefunded balances and nonces matched the archive. |
| Invalid initialization | Import rejected a missing last call and swapped first two calls. Assembly failed when StakeHub was already initialized. |
| `TestOIP21_Registry` | Only the crossing applied the registry. Without Istanbul or PoSA, Prague still installed history while CrossEx, StakeHub and initialization were skipped. An unrelated storage word survived a proxy slot replacement. Block 1 did not repeat a genesis-active upgrade. |
| `TestOIP21_ZoneZeroAlpha` | The patch wrote both proxy and administrator slots, disabled implementation initializers, updated ValidatorSlash storage and preserved the existing StakeHub pointer without adding calls. |
| [Client tests][tests] and [genesis tests][genesis] | Both revisions passed the upgrade and initializer tests. v1.5.0 also passed mainnet runtime hashes and `TestMakeGenesis`, including Prague and Breakpoint active at genesis. |

## Verification Limits

The archived transitions, independent builds and execution tests support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior) of these registry rules.
The engine tests used a fresh signer, selected parent balances and no ordinary transactions.
They compare local assembly and import roots, without reconstructing historical state roots or validating seals.
The Alpha test exercises the registry on selected storage values.
The Solidity builds checked bytecode identity only.
Foundry lint warnings were outside the scope of these checks.
The [v1.5.0 replay warning][warning] still applies to a fresh ZoneZero sync.
Deployed binaries and minimum compatible releases remain unverified.
The transition pull request must record the implementation review, limits and author and editor accuracy checks.

[registry]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go
[alpha]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go#L238-L287
[predicates]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L759-L801
[presets]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go
[engine]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L1015-L1193
[slots]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/const.go
[bls]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go
[history]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/protocol_params.go
[tests]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade_test.go
[genesis]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/genesis_cross_test.go
[warning]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go#L74-L78
