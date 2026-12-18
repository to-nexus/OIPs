# OIP-34 Implementation Verification

On 2026-12-18, checks compared [OIP-34](../../OIPs/oip-34.md) with [go-cross v1.5.0][release], the historical network registries and Ethereum execution fixtures.
The [original inspection](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) on 2026-10-29 covered source only.

## Historical Replay

The [archive endpoints](../oip-31/verification.md#historical-replay) returned the chain IDs and genesis hashes in [OIP-18](../../OIPs/oip-18.md#networks).
At each Breakpoint height `H`, the parent, boundary and child had timestamps `T - 1`, `T` and `T + 1`.
The block hashes matched the [mainnet](../oip-21/mainnet.json) and [ZoneZero](../oip-21/zonezero.json) vectors.
Both historical configurations and the [v1.5.0 presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L13-L88) place Cancun, Prague and Breakpoint at `T`.

| Network | Historical replay configuration | `H` | First epoch | First epoch after a council period change |
| --- | --- | ---: | ---: | ---: |
| Mainnet | [`1646df7`](https://github.com/to-nexus/go-cross/blob/1646df77cdfcf32e5f5c828560672f1384f590d2/params/config.go#L43-L88) | 34,808,967 | 34,809,000 | 34,884,600 |
| ZoneZero | [`bbfcdb4`](https://github.com/to-nexus/go-cross/blob/bbfcdb49559801ed8a5bcefa3a312359897489aa/params/config.go#L92-L137) | 29,365,581 | 29,365,800 | 29,441,400 |

The following checks passed again on both networks.

- [OIP-31 replay](../oip-31/verification.md#reproduction) executed `H` and `H + 1` from their parent states with the revisions above.
  Gas used, logs bloom, receipt roots and state roots matched all four headers.
- [OIP-21 installation](../oip-21/verification.md#reproducing-the-tests) reproduced the [four initializers](../oip-19/verification.md#historical-initializers), receipt gas and runtime hashes using v1.5.0 for mainnet and `bbfcdb4` for ZoneZero.
  Import rejected missing or reordered initializers.
- [OIP-22 epoch checks](../oip-22/verification.md#archive-checks) used the same installation revisions.
  Both sampled epochs matched the prepared address and key lists, with 21 pairs on mainnet and seven on ZoneZero.
  BLS commit verification passed on the first PoSA block, the first period change, both epochs and their children.

The original ZoneZero [snapshot update](https://github.com/to-nexus/go-cross/blob/bbfcdb49559801ed8a5bcefa3a312359897489aa/consensus/istanbul/backend/engine.go#L548-L578) installed configured keys before considering epoch replacement.
It predates the [explicit vote clearing](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/engine.go#L598-L634) in v1.5.0.

### Component Evidence

| Scope | Existing checks |
| --- | --- |
| Header authority | [ECDSA and BLS headers](../oip-23/verification.md#archive-checks) and [reveal-derived randomness](../oip-24/verification.md#archive-checks) changed at `H + 1`. |
| Settlement | [Reward distribution](../oip-25/verification.md#archive-checks) began on the child. [Penalty replay](../oip-26/verification.md#historical-replay) covered later reports and mitigation. |
| Execution | Archive calls at the boundary exercised [`0xc0`](../oip-27/verification.md#archive-checks), [code delegation](../oip-29/verification.md#archive-checks) and the [calldata floor](../oip-30/verification.md#archive-checks). |
| Block fields | [Blob gas](../oip-32/verification.md#archive-checks) and [Beacon-related fields](../oip-33/verification.md#archive-checks) matched both boundaries. These blocks used zero blob gas. |

## Archive Execution Checks

The following read-only `eth_call` simulations ran at `H - 1` and `H` on both networks.

For `SELFDESTRUCT`, call `0x3434` with empty data and the following state overrides.
Left-pad both addresses to 20 bytes.

| Address | Code | Balance |
| --- | --- | --- |
| `0x3434` | `0x600060006000600060006134355af16000526134353160205260406000f3` | Unchanged |
| `0x3435` | `0x30ff` | 42 wei |

The caller returned the success flag and the balance of the existing contract after it executed `ADDRESS SELFDESTRUCT`.
The two 32-byte words decoded to `(1, 0)` before Breakpoint and `(1, 42)` at Breakpoint.

For `0x0b` through `0x11`, read the first JSON entry in each of the following [v1.5.0 precompile files](https://github.com/to-nexus/go-cross/tree/49654822814fd36be7ff209c7956074eb36673d9/core/vm/testdata/precompiles) in address order.
Use `Input` as calldata and compare the returned bytes with `Expected`.

```text
blsG1Add.json  blsG1MultiExp.json  blsG2Add.json  blsG2MultiExp.json
blsPairing.json  blsMapG1.json  blsMapG2.json
```

All seven addresses returned empty data at `H - 1` and the expected bytes at `H` on both networks.

## Execution Fixtures

The [execution test](execution_test.go) uses the [state test runner](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/tests/state_test_util.go#L272-L374) and enables the [Adventure or Breakpoint table](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/evm.go#L162-L188) on a copy of the fixture fork configuration.
It retains Ethereum fee accounting to compare each post-state root and cumulative gas value.
It checks [ONEchain transfer logs](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/cross_transfer_log.go#L17-L55) separately by address, signature, topic count and data length.

| Ethereum state tests | Selected table | Cases passed | Additional transfer logs |
| --- | --- | ---: | ---: |
| Shanghai EIP-6780 | Adventure | 129 | 226 |
| Prague EIP-6780 | Breakpoint | 212 | 368 |
| Prague EIP-2537 | Breakpoint | 978 | 0 |

All 1,319 cases matched the fixture roots and gas.
The BLS suite traced calls to every [runtime address](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go#L153-L175) from `0x0b` to `0x11`.
The [Breakpoint table](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/jump_table.go#L122-L128) inherits [Cancun deletion rules](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/instructions.go#L906-L963) through Prague.

## Boundary Tests

The [signed header test](boundary_test.go) uses a one-member ECDSA snapshot, an empty parent ValidatorSet contract and a synthetic council period change.
It exercises the [activation predicates](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L755-L817), [header preparation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L839-L968) and [signer check](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L542-L609).

| Child of a block at `T - 1` | Observed result |
| --- | --- |
| Height 300 at `T` | ECDSA header verification passed. The registry selected four initialization calls. |
| Height 300 at `T + 1` without PoSA configuration | ECDSA verification passed and the registry selected no initializers. |
| Height 300 at `T + 1` with PoSA | The pre-PoSA parent excluded an election. With no parent contract code, preparation copied the outgoing address and empty key. The epoch address check passed. |
| Height 301 at `T + 1` with PoSA | Preparation omitted both epoch lists. |

Both late PoSA headers failed verification with `ErrInvalidPublicKey` because the outgoing snapshot lacked the proposer's BLS key.
The registry selected four initializers in both cases, but neither header reached finalization.
All four cases reserved [3,000,000 gas](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L160-L193) for system transactions.

The [registry test](../oip-21/registry_test.go) checked the missing PoSA section and confirmed that block 1 does not repeat a genesis-active installation.
[Snapshot and council tests](../oip-22/verification.md#local-tests) covered vote clearing, validator replacement and a coincident epoch and election with a PoSA parent.
[Genesis tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/genesis_cross_test.go#L145-L204) confirmed initialized validators, stake balances and history code.
The [custom builder](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/genesis_cross.go#L73-L126) also sets Bravo and Osaka to zero and uses [bundled contract runtimes](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/predeploy/predeploy.go#L82-L108).

## Local Reproduction

Run from the OIPs root with `GO_CROSS` pointing to [v1.5.0][release].
Place [execution-specs tests@v21.0.1](https://github.com/ethereum/execution-specs/releases/tag/tests%40v21.0.1) `fixtures.tar.gz` in the client's `build/cache` directory.
The recorded run used Go 1.27.1 and verified the [pinned SHA-256](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/build/checksums.txt#L3-L6).

```sh
(
  set -eu
  base="$PWD/assets"
  cd "${GO_CROSS:-../go-cross}"
  work=$(mktemp -d)
  archive=build/cache/fixtures.tar.gz
  grep '  fixtures.tar.gz$' build/checksums.txt | (cd build/cache && shasum -a 256 -c -)
  tar -xzf "$archive" -C "$work" \
    fixtures/state_tests/for_shanghai/cancun/eip6780_selfdestruct \
    fixtures/state_tests/for_prague/cancun/eip6780_selfdestruct \
    fixtures/state_tests/for_prague/prague/eip2537_bls_12_381_precompiles
  export OIP34_FIXTURES="$work/fixtures"
  cat > "$work/overlay.json" <<EOF
{"Replace":{
  "$PWD/tests/oip34_test.go":"$base/oip-34/execution_test.go",
  "$PWD/consensus/istanbul/engine/oip34_test.go":"$base/oip-34/boundary_test.go",
  "$PWD/consensus/istanbul/engine/oip22_test.go":"$base/oip-22/council_test.go",
  "$PWD/consensus/istanbul/backend/oip22_test.go":"$base/oip-22/snapshot_test.go",
  "$PWD/contracts/oip21_test.go":"$base/oip-21/registry_test.go"
}}
EOF
  go test -mod=readonly -count=1 -v -overlay="$work/overlay.json" \
    ./tests ./consensus/istanbul/engine ./consensus/istanbul/backend ./contracts ./core \
    -run '^(TestOIP34_.*|TestOIP22_Council|TestOIP22_Snapshot|TestOIP21_Registry|TestMakeGenesis)$'
)
```

## Verification Limits

The archive simulations show how the responding nodes executed calls at the selected heights.
The signed header tests used synthetic snapshots and did not import a public block that skipped `T`.
The fixture comparisons exclude Istanbul fee distribution and full receipt equality.
The checks leave independent-client agreement, deployed binaries, original operator configuration files and minimum releases unverified.

## Registration Review

The finalized dependencies, historical replay, epoch checks and execution tests support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).
The transition pull request must identify this path and summarize the evidence and limits.
Before merge, the author and editor must confirm accuracy and the pull request must record [agreement from the responsible maintainers or participants](../../OIPs/oip-1.md#final-and-living).

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
