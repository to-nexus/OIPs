# OIP-39 Implementation Verification

On 2026-12-21, checks compared [OIP-39](../../OIPs/oip-39.md) with [go-cross v1.5.0][release], public archive responses and Ethereum execution fixtures.

## Implementation Review

The [original inspection](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) on 2026-10-29 found unset Osaka timestamps, Breakpoint pricing at `0xc0` and a separate Osaka blob entry.
The [release presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L13-L95) set both timestamps and retain the Prague blob schedule.
The [Istanbul rules](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L1471-L1499) apply the [Osaka predicate](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L821-L824) independently of the Merge.

| Release path | Behavior checked |
| --- | --- |
| [Instruction table](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/jump_table.go#L116-L120) and [CLZ](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/eips.go#L291-L316) | Osaka extends Prague with a five-gas leading-zero count. |
| [Precompiles](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go#L177-L200) | Osaka enables both MODEXP changes, reprices `0xc0` and adds P-256 at `0x100`. |
| [Body validation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/block_validator.go#L49-L55) and [block encoding](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/block.go) | The validator compares the entire encoded block with the inclusive 8 MiB limit. The [producer's size reserve](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/miner/worker.go#L87-L111) only affects assembly. |

## Archive Checks

The [archive endpoints](../oip-32/verification.md#archive-checks) returned chain IDs 612044 and 612055.
`eth_getBlockByNumber` linked ZoneZero blocks 44,834,405–44,834,407 with consecutive timestamps around `1794286800`.
The [boundary block hash](../oip-27/verification.md#archive-checks) matched the earlier BLS checks.

The following `eth_call` probes used explicit block numbers.
Mainnet block 52,108,200 (timestamp `1797583488`) matched the first results column.

| Probe | ZoneZero 44,834,405 | ZoneZero 44,834,406 and 44,834,407 |
| --- | --- | --- |
| `CLZ` on 0, 1 and `2^255` | Invalid opcode | 256, 255 and 0 |
| Empty MODEXP call with 199, 200, 499 and 500 gas | Success flags 0, 1, 1, 1 | Success flags 0, 0, 0, 1 |
| Each MODEXP length separately at 1,024 and 1,025 | Both accepted | 1,024 accepted, 1,025 rejected |
| Valid P-256 input with 6,900 and 6,899 execution gas | Both returned empty data | 32-byte one and out of gas, respectively |
| P-256 with a changed hash or a 159-byte input | Empty data | Empty data |

To repeat the calls, use 1,000,000 total gas unless specified otherwise.

- For CLZ, override the code of `0x0000000000000000000000000000000000003939` with `0x5f351e5f5260205ff3` and pass each input as a 32-byte big-endian word.
- For MODEXP pricing, override the same address with `0x5f5f5f5f60056101f4fa5f5260205ff3` and send empty calldata.
  Replace `01f4` with each two-byte gas amount forwarded by `STATICCALL` to `0x05`.
- For the length check, call `0x05` with three 32-byte big-endian words for base, exponent and modulus lengths.
  Set one word at a time and omit the operand bytes.
- For `0x100`, use the first [P-256 fixture](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/testdata/precompiles/p256Verify.json), `CallP256Verify`.
  Use 30,424 or 30,423 total gas for the valid input, including 23,524 intrinsic gas.
  For invalid cases, flip the low bit of the first byte or drop the last byte.

The [transition replay](../oip-26/verification.md#historical-replay) reproduced state and receipt roots across the same ZoneZero blocks.
[Gas estimation](../oip-38/verification.md#archive-checks) and [BLS pricing](../oip-27/verification.md#archive-checks) also changed at block 44,834,406.

## Istanbul Tests

Both tests use the public presets at synthetic timestamps one second before and exactly at `osakaTime`.

- The [EVM test](execution_test.go) keeps `0xc0` active and exercises CLZ, MODEXP and P-256 without a Merge transition.
  Valid, truncated and all-zero P-256 inputs each consumed 6,900 gas at Osaka and failed with one gas less.
- The [size test](size_test.go) checks the actual RLP byte count before calling `ValidateBody` with a known parent.
  All three sizes passed before Osaka.
  At Osaka, 8,388,607 and 8,388,608 bytes passed, and 8,388,609 returned `ErrBlockOversized`.
  The padding transaction isolates body validation from header verification and transaction execution.

The following related checks also passed on the release.

| Tests | Result |
| --- | --- |
| [OIP-27](../oip-27/verification.md#local-evm-tests) | The active and warm address sets matched. A single key cost 154,000 gas at Osaka, including with Breakpoint disabled. The [StakeHub integration test](../oip-55/verification.md#local-evm-integration) separately covers registration and signer rotation. |
| [OIP-32](../oip-32/verification.md#local-tests) | The Prague excess formula stayed in effect. Execution rejected a nine-blob transaction. Filling used version 0 and signing used version 1. |
| [OIP-37](../oip-37/verification.md#fork-identifiers) | The shared Bravo and Osaka timestamp entered the fork ID once. |
| [OIP-38](../oip-38/verification.md#block-assembly-and-import) | All six ordinary transaction types were checked across activation. Only authenticated reward calls used the system allowance in the [OIP-19 tests](../oip-38/verification.md#system-transactions). |

## Ethereum Execution Fixtures

The [block test runner](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/tests/block_test.go#L83-L130) passed all 1,204 selected cases from [execution-specs tests@v21.0.1](https://github.com/ethereum/execution-specs/releases/tag/tests%40v21.0.1).
It [removes `0xc0`](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/tests/init_test.go#L299-L316) for Ethereum compatibility.
The Istanbul tests above exercise the unmodified release map.

| Suite | Prague to Osaka | Osaka |
| --- | ---: | ---: |
| EIP-7823 MODEXP bounds | 1 | 23 |
| EIP-7883 MODEXP pricing | 1 | 168 |
| EIP-7934 RLP size | 2 | 10 |
| EIP-7939 CLZ | 1 | 598 |
| EIP-7951 P-256 | 3 | 397 |

Both size transition fixtures accepted an 8,388,609-byte block before Osaka.
At activation, one accepted 8,388,608 bytes and the other rejected 8,388,609.

## Local Reproduction

Run from the OIPs root with `GO_CROSS` pointing to a clean [v1.5.0][release] tree.
The recorded run used Go 1.27.1 on darwin/arm64.

```sh
(
  set -eu
  base="$PWD/assets"
  cd "${GO_CROSS:-../go-cross}"
  export OIP27_VECTORS="$base/oip-27/vectors.json"
  overlay=$(mktemp)
  cat > "$overlay" <<EOF
{"Replace":{
  "$PWD/core/oip39_test.go":"$base/oip-39/size_test.go",
  "$PWD/core/vm/oip39_test.go":"$base/oip-39/execution_test.go",
  "$PWD/core/vm/oip27_test.go":"$base/oip-27/precompile_test.go"
}}
EOF
  go test -mod=readonly -count=1 -v -overlay="$overlay" ./core ./core/vm \
    -run '^(TestOIP39_(Execution|BlockSize)|TestOIP27_Precompile|TestOpCLZ|TestPrecompiledModExpEip(2565|7883)|TestPrecompiledP256Verify)$'
)
```

For the Ethereum tests, place the fixture release's `fixtures.tar.gz` in `build/cache` in the clean client tree.
Verify the [pinned checksum](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/build/checksums.txt#L3-L6) before extraction.

```sh
(
  set -eu
  cd "${GO_CROSS:-../go-cross}"
  grep '  fixtures.tar.gz$' build/checksums.txt | (cd build/cache && shasum -a 256 -c -)
  mkdir -p tests/spec-tests
  tar -xzf build/cache/fixtures.tar.gz -C tests/spec-tests \
    fixtures/blockchain_tests/for_praguetoosakaattime15k/osaka \
    fixtures/blockchain_tests/for_osaka/osaka
  go test -mod=readonly -count=1 -v -parallel 2 ./tests \
    -run '^TestExecutionSpecBlocktests$/^for_(praguetoosakaattime15k|osaka)$/^osaka$/^eip(7823|7883|7934|7939|7951)_'
)
```

## Verification Limits

Archive simulations establish the responding nodes' behavior at the selected heights.
The largest of the four sampled blocks was 5,453 bytes.
Only the block authors' reward transactions exceeded the ordinary gas cap.
Local tests covered rejection of oversized blocks and transactions.
Mainnet activation, deployed binaries, minimum releases and independent-client agreement remain unverified.

## Registration Review

The four finalized dependencies, ZoneZero observations and reproducible boundary tests support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).
The transition pull request must summarize this evidence and its limits.
Before merge, the author and editor must confirm accuracy and the pull request must record [agreement from the responsible maintainers or participants](../../OIPs/oip-1.md#final-and-living).

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
