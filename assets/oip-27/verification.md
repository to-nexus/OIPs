# OIP-27 Implementation Verification

Checks on 2026-12-18 compared [OIP-27](../../OIPs/oip-27.md) with [go-cross v1.5.0][release] and archive calls on ONEchain mainnet and ZoneZero.
The [original inspection](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) was on 2026-10-29.

## Implementation Review

| Client path | Behavior checked |
| --- | --- |
| [Fork rules](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L1471-L1499) and [map selection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go#L251-L306) | Osaka takes priority over Breakpoint. Plain Prague omits `0xc0`. |
| [Transaction preparation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go) and [access list](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state/statedb.go#L1495-L1515) | The state transition passes the active precompile addresses to `Prepare`. |
| [Verifier](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go#L1700-L1777) and [gas constants](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/protocol_params.go#L210-L214) | Length determines gas before the BLS backend checks signatures and keys. |
| [Gas deduction](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go#L314-L345) and [EVM static call](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/evm.go#L457-L496) | A mismatch returns the unused gas. An exceptional halt consumes the remaining call budget. |

The [reviewed BLS change](https://github.com/to-nexus/go-cross/pull/53#pullrequestreview-3914250815) matched the merged precompile and gas files.
The only difference in the merged tree was in `cmd/utils/flags.go`.
The approvals for the [Osaka map](https://github.com/to-nexus/go-cross/pull/80#pullrequestreview-5514505894) and [v1.4.2 repricing](https://github.com/to-nexus/go-cross/pull/94#pullrequestreview-5823460313) matched the respective merged Git trees.
These reviews covered client changes.

## Independent Vectors

The [packed inputs](vectors.json) were generated with `github.com/protolambda/bls12-381-util` v0.1.0 and `kilic/bls12-381` v0.1.0.
The [client backend](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/crypto/bls/bls.go) uses Prysm v5.3.2 with blst.
Both paths use the [versions pinned by the client](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/go.mod) and the domain tag in [OIP-27](../../OIPs/oip-27.md#availability-and-input).

To reproduce the inputs, use the 32 bytes `00 01 ... 1f` as the message.
Deserialize test scalars 1 and 2 as 32-byte big-endian values.
Use `SkToPk` and `Sign` for each scalar, then concatenate the message, compressed signature and compressed public keys in the order shown.
The independent generator checked both individual signatures with `Verify` and the aggregates with `FastAggregateVerify`.

| Field | Signature | Public keys |
| --- | --- | --- |
| `single` | Signature 1 | Key 1 |
| `aggregate` | `Aggregate` of signatures 1 and 2 | Keys 1 and 2 |
| `duplicate` | `Aggregate` of signature 1 twice | Key 1 twice |

For `outsideG1` and `outsideG2`, take the first point in the wrong-subgroup case of the [G1](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/testdata/precompiles/fail-blsG1MultiExp.json) and [G2](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/testdata/precompiles/fail-blsG2MultiExp.json) fixtures, respectively.
With gnark-crypto v0.18.1, each point passed `IsOnCurve`, failed `IsInSubGroup` and was compressed with `Bytes`.
The tests substitute those bytes into an otherwise valid input.

## Local EVM Tests

From the OIPs repository root, set `GO_CROSS` to a clean [v1.5.0][release] checkout.
The [overlay](precompile_test.go) and both [release tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts_test.go#L351-L356) passed with Go 1.27.1 on darwin/arm64.

```sh
(
  base="$PWD/assets/oip-27"
  cd "${GO_CROSS:-../go-cross}" || exit 1
  export OIP27_VECTORS="$base/vectors.json"
  overlay=$(mktemp)
  printf '{"Replace":{"%s/core/vm/oip27_test.go":"%s/precompile_test.go"}}\n' \
    "$PWD" "$base" > "$overlay"
  go test -mod=readonly -count=1 -v -overlay="$overlay" ./core/vm \
    -run '^(TestOIP27_Precompile|TestPrecompiledBLSSignatureVerification(Osaka)?)$'
)
```

The overlay compares the entire execution map and warm address list with the expected addresses.
It checks access-list membership after `StateDB.Prepare` with no transaction destination.

| Configuration | Active and warm precompiles | Single-key gas |
| --- | --- | ---: |
| One second before mainnet Breakpoint | `0x01–0x09` | Inactive |
| Prague without Breakpoint or Osaka | `0x01–0x11` | Inactive |
| At Breakpoint and one second before Osaka | `0x01–0x11`, `0xc0` | 4,500 |
| At Osaka, with and without Breakpoint | `0x01–0x11`, `0xc0`, `0x100` | 154,000 |

For an inactive address with no code, `StaticCall` returned empty data and all 4,500 gas.
For each active configuration, 14 cases ran with one gas below the required amount, exactly that amount and 100 gas extra.
Every short call ran out of gas.
With 100 extra gas, valid signatures and mismatches returned 100 gas and decoding errors returned zero.
[OIP-55](../oip-55/verification.md#local-evm-integration) separately checks the single-key call through StakeHub.

The separate [OIP-34 execution tests](../oip-34/verification.md#execution-fixtures) exercised all seven EIP-2537 addresses under Breakpoint.
The [archive simulations](../oip-34/verification.md#archive-execution-checks) confirmed their activation alongside `0xc0` on both networks.

## Archive Checks

Using the [OIP-19 endpoints](../oip-19/verification.md#archive-rpc-checks), check `eth_chainId` and fetch the parent, boundary and child with `eth_getBlockByNumber`.
Each triple had linked hashes and timestamps one second apart.
The boundary timestamps matched the [v1.5.0 presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L33-L89).

| Network | Boundary | Height | Timestamp | Block hash |
| --- | --- | ---: | ---: | --- |
| Mainnet (612055) | Breakpoint | 34,808,967 | `1780282800` | `0x69b4912db8ac587ef667f0a0bdc4a2e5bf9a3f2f7ab86dbb1dd0f093a7ef8535` |
| ZoneZero (612044) | Breakpoint | 29,365,581 | `1778814000` | `0xa31271a9a2fd409fd8cecd990ee035f2f4a4e578122701d070fac247de31ab38` |
| ZoneZero (612044) | Osaka pricing | 44,834,406 | `1794286800` | `0xc5fa7da752ed044cee0c159ce393863c04d92e0c9e178669d1761f0dc99e0ed4` |

At each height, run `eth_call` with the applicable total gas limit and with one gas less.
Use the Breakpoint totals for both pre-Breakpoint parents.
The totals include 21,000 transaction gas and 4 or 16 gas per zero or nonzero input byte.

| Input | Intrinsic gas | Breakpoint total | Osaka total |
| --- | ---: | ---: | ---: |
| `single` | 23,792 | 28,292 | 177,792 |
| `aggregate` | 24,572 | 32,572 | 182,072 |

For example, this call returned `0x01`.
Changing the gas limit to 177,791 produced an out-of-gas error.

```sh
cast call 0x00000000000000000000000000000000000000c0 \
  --data "$(jq -r .single assets/oip-27/vectors.json)" \
  --block 44834406 --gas-limit 177792 \
  --rpc-url https://testnet-archive.onechain.nexus:22001
```

Both Breakpoint parents returned empty data at either tested budget.
At each Breakpoint boundary and child, and in the ZoneZero Osaka parent, both inputs returned `0x01` at the Breakpoint totals and ran out of gas one unit below.
ZoneZero switched to the Osaka totals at 44,834,406 and retained them in its child.
Mainnet block 52,083,441 still used the Breakpoint totals.

At all three boundaries, calls with 300,000 gas matched all 14 local cases.
The repeated key verified with the doubled signature.
A signature at infinity returned empty data, while a key at infinity caused an invalid-public-key error.

## Verification Limits

The archive responses establish the observed interface and prices on both networks.
The independent inputs and local EVM checks cover encoding, error handling, gas exhaustion and warming.
Together they support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).

Archive calls simulate execution at a selected height.
They do not establish that these inputs were mined or that all Osaka rules were active.
The mainnet Osaka boundary, exact client binaries and minimum releases remain unverified.
The transition pull request must record the evidence, limits and author and editor accuracy checks.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
