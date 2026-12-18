# OIP-30 Implementation Verification

On 2026-12-18, the checks compared [OIP-30](../../OIPs/oip-30.md) with [go-cross v1.5.0][release], archive simulations and signed Istanbul blocks.

## Implementation Review

The [maintainer approval for go-cross #43](https://github.com/to-nexus/go-cross/pull/43#pullrequestreview-3204028909) covered Prague floor calculation, pool admission and settlement.
The approved revision `cd12c67` differed from the merge only in `version/version.go`.
The [original inspection](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/state_transition.go#L572-L586) on 2026-10-29 used revision `4c0838f`.
The checks below cover the later v1.5.0 implementation.

| Path | Behavior |
| --- | --- |
| [Fork rules](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L1471-L1496) and [gas constants](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/protocol_params.go#L94-L96) | Istanbul enables the Prague predicate without a Merge transition. Both public presets leave Amsterdam unset. |
| [Intrinsic gas](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L72-L145) and [floor](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L196-L256) | Creation, access lists and authorizations affect intrinsic gas. The Prague floor counts only input bytes. |
| [Pool](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/txpool/validation.go#L63-L179) and [execution](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L772-L801) | Both reject insufficient gas using their respective header contexts. |
| [Gas purchase](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L487-L570) and [settlement](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L1122-L1190) | The buyer prepays gas and receives the remainder after the capped refund and floor adjustment. |
| [Receipt](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L367-L386) and [fee credit](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L851-L893) | Receipt gas and the execution fee use the adjusted charge. |

## Archive Checks

| Network | Archive endpoint | First Prague block `H` | Timestamp |
| --- | --- | ---: | ---: |
| Mainnet (612055) | `https://mainnet-archive.onechain.nexus:22001` | 34,808,967 | 1780282800 |
| ZoneZero (612044) | `https://testnet-archive.onechain.nexus:22001` | 29,365,581 | 1778814000 |

The probes checked `eth_chainId` and the [preset timestamps](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L30-L93) against `eth_getBlockByNumber` at `H - 1`, `H` and `H + 1`.
Both networks returned the same results below.

For each height, `eth_getCode` returned `0x` at `0x0000000000000000000000000000000000030030`.
The probes used that destination, no value and a gas limit of 100,000 with `debug_traceCall`, `callTracer` and `onlyTopCall: true`.
The last row overrides the destination code with `0x5f5f55` and storage slot zero with the word 1.

| Input | Trace gas used at `H - 1` | Trace gas used at `H` and `H + 1` |
| --- | ---: | ---: |
| Empty | 21,000 | 21,000 |
| 100 copies of `00` | 21,400 | 22,000 |
| 50 copies of `0001` | 22,000 | 23,500 |
| 100 copies of `01` | 22,600 | 25,000 |
| 100 copies of `01`, storage clear | 22,804 | 25,000 |

Without code, `eth_call` with 100 nonzero bytes and 24,999 gas succeeded at `H - 1`.
At `H` and `H + 1` it failed with `insufficient gas for floor data gas cost`.
A limit of 25,000 succeeded at all three heights.
With the storage override, 25,000 and 27,603 ran out of gas at every height and 27,604 succeeded.

The probes also matched each transaction hash to its receipt from `eth_getBlockReceipts`.
All 11 ordinary transactions in these samples used more than their calculated floors.
The [OIP-19 system calls](../../OIPs/oip-19.md) were excluded.

## Local Tests

[The settlement test](floor_test.go) used one validator, a configured fee recipient and no PoSA.
It assembled, signed and imported two consecutive blocks with Prague at time 2.
Each block contained a type `0x02` transfer followed by an [OIP-2](../../OIPs/oip-2.md) type `0x07` call with a separate payer.
Both transactions carried 100 nonzero bytes, transferred 7 wei and reserved 100,000 gas each.

| Transaction | Gas before refund | Refund counter | Charge before Prague | Prague charge | Prague gas returned |
| --- | ---: | ---: | ---: | ---: | ---: |
| Transfer | 22,600 | 0 | 22,600 | 25,000 | 75,000 |
| Sponsored storage clear | 27,604 | 4,800 | 22,804 | 25,000 | 75,000 |

Cumulative gas rose from 45,404 to 50,000.
The tests checked the gas pool, receipt totals, refund and floor traces, sender and payer debits, recipient value and fee credits.
Both transaction types passed the pool's basic checks at 25,000 gas.
At 24,999 both passed before Prague and failed pool validation and execution at Prague.

Separate message executions tested one gas below and exactly at the greater of the two minimums.
The creation inputs start with `STOP`.
The authorization cases use one signed tuple for an existing account and check the installed delegation indicator.

| Input | Intrinsic gas | Floor | Final charge |
| --- | ---: | ---: | ---: |
| One-byte initcode | 53,006 | 21,010 | 53,006 |
| `STOP` followed by 1,400 nonzero bytes | 75,492 | 77,010 | 77,010 |
| 100 nonzero bytes, one access list address and one key | 26,900 | 25,000 | 26,900 |
| 100 nonzero bytes, one authorization | 47,600 | 25,000 | 38,080 |
| 1,000 nonzero bytes, one authorization | 62,000 | 61,000 | 61,000 |

The [authorization refund](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L1230-L1244) adds 12,500 gas to the counter.
The [refund cap](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L1319-L1328) limited it to 9,520 and 12,400 respectively.
In the second case, the floor reduced the net saving to 1,000 gas.

### Estimation

With the local [estimator](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/gasestimator/gasestimator.go#L125-L200) error ratio set to zero, the plain transfer estimate rose from 22,600 to 25,000.
The storage clear required 27,604 on both sides of Prague.
A 24,999 gas cap failed with `ErrFloorDataGas` at Prague for both transactions.
The archive `eth_estimateGas` calls with the storage override and 100,000 gas returned 27,773 before Prague and 27,688 from Prague.

The [balance check](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/gasestimator/gasestimator.go#L77-L117) uses the sender's funds even for an internal message with a separate payer.
On a state copy with exactly 7 wei for the sender and a funded payer, estimation returned `ErrInsufficientFundsForTransfer`.
Applying the same signed transaction succeeded and charged 25,000 gas.
This comparison exercises the internal estimator and makes no assumption about RPC support for fee-payer arguments.

### Overflow

The [overflow test](overflow_test.go) injects synthetic zero and nonzero byte counts after counting the input.
The second overlay uses two words of the otherwise unused Prague `value` parameter to supply these counts.
It leaves the arithmetic and overflow checks unchanged.
This avoids allocating an input too large for memory.

The largest valid token count, `(2^64 - 1 - 21000) // 10`, yielded `2^64 - 6` gas.
The client returned `ErrGasUintOverflow` for one extra token and for overflow in either the nonzero-byte multiplication or the token sum.

## Reproduction

From the OIPs root, set `GO_CROSS` to a clean [v1.5.0][release] source tree.
The first command ran seven top-level tests against the unmodified client.
The separate overflow test passed all four cases.
Both runs used Go 1.27.1.

```sh
(
  set -eu
  base="$PWD/assets/oip-30"
  cd "${GO_CROSS:-../go-cross}"
  tmp=$(mktemp -d)
  cat > "$tmp/blocks.json" <<EOF
{"Replace":{"$PWD/consensus/istanbul/backend/oip30_test.go":"$base/floor_test.go"}}
EOF
  go test -mod=readonly -count=1 -v -overlay="$tmp/blocks.json" \
    ./consensus/istanbul/backend ./core ./core/types ./internal/ethapi \
    -run '^(TestOIP30_Settlement|TestFloorDataGas|TestIntrinsicGas|TestFeeDelegationSigning|TestFeeDelegationMinedChargesPayer|TestEstimateGas|TestBlockChainAPI_EstimateGas)$'

  sed '/^func FloorDataGas(/,/^}/s|// Pre-Amsterdam|z, nz = value[0], value[1]|' \
    core/state_transition.go > "$tmp/state_transition.go"
  cat > "$tmp/counts.json" <<EOF
{"Replace":{
  "$PWD/core/state_transition.go":"$tmp/state_transition.go",
  "$PWD/core/oip30_test.go":"$base/overflow_test.go"
}}
EOF
  go test -mod=readonly -count=1 -v -overlay="$tmp/counts.json" \
    ./core -run '^TestOIP30_Overflow$'
)
```

## Verification Limits

The archive calls establish how the endpoints execute historical block rules.
The signed imports and balance checks demonstrate settlement when the floor binds.
Together with the implementation review they support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).

No public transaction was submitted.
The checks did not identify a mined transaction whose charge was raised by the floor, determine deployed binaries or establish independent-client agreement.
[OIP-25](../oip-25/verification.md) covers subsequent PoSA distribution separately.
The transition pull request must record the evidence, limits and author and editor accuracy checks.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
