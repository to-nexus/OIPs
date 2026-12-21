# OIP-38 Implementation Verification

On 2026-12-21, checks compared [OIP-38](../../OIPs/oip-38.md) with [go-cross v1.5.0][release], signed Istanbul blocks and archive responses.

## Implementation Review

The [approved revision of go-cross #80](https://github.com/to-nexus/go-cross/pull/80#pullrequestreview-5514505894) included the Osaka gas cap in pool admission, block assembly and execution.
Its Git tree matched the merge.
The [original inspection](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) on 2026-10-29 used a revision with Osaka unset on both public networks.
The [v1.5.0 presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L30-L89) configure Osaka and leave Amsterdam unset.

| Path | Behavior checked |
| --- | --- |
| [Activation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L821-L824) and [precheck](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L622-L647) | From Osaka until Amsterdam, ordinary execution rejects a declared limit greater than [`MaxTxGas`](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/protocol_params.go#L31-L32). |
| [Admission](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/txpool/validation.go#L74-L113), [selection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/miner/worker.go#L639-L663) and [reset](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/txpool/legacypool/legacypool.go#L1251-L1270) | The pool validates against its head. The worker filters by candidate time. The legacy pool removes over-limit entries on the transition. |
| [Block processing](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L120-L186) | The processor executes ordinary transactions and passes the classified suffix to finalization. |
| [Call conversion](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/transaction_args.go#L489-L543) and [estimation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/gasestimator/gasestimator.go#L61-L74) | RPC messages use `SkipGasLimitCapCheck`. The estimator independently bounds the search by `MaxTxGas` under Osaka. |

## Block Assembly and Import

The [worker test](cap_test.go) uses a single ECDSA validator, a block gas limit of 40,000,000 and a copy of the ZoneZero configuration with PoSA and Bravo disabled.
To keep the blob sidecar inside the availability window, it sets Osaka time `T` to 60 seconds before the run.
Each pair of blocks starts from the same genesis at `T − 2` on fresh databases.

The test signs legacy (`0x00`), access-list (`0x01`), dynamic-fee (`0x02`), blob (`0x03`), set-code (`0x04`) and fee-delegated (`0x07`) transactions.
Each type passed the following checks at all three limits.

| Declared gas | Candidate at T − 1 | Candidate at T |
| ---: | --- | --- |
| 16,777,215 | Assemble and import | Assemble and import |
| 16,777,216 | Assemble and import | Assemble and import |
| 16,777,217 | Assemble and import | Exclude from assembly and reject on import |

All accepted transactions produced a successful receipt and consumed less than 16,777,215 gas.
For each over-limit case the test re-seals the previously accepted block at `T` with the same transaction.
`InsertChain` returns `ErrGasLimitTooHigh` and leaves the parent as the head.

For the five non-blob types the legacy pool accepted all three limits at the pre-Osaka head.
The worker excluded the over-limit transaction before execution at `T`.
After the empty block became canonical, the pool removed the transaction and rejected resubmission.
The Istanbul pool rejected type `0x03` at every limit with `ErrTxTypeNotSupported`.
The test passes the signed blob transaction and a version 0 sidecar directly to the worker to check execution independently of that policy.

## System Transactions

The [OIP-19 test](../oip-19/system_test.go) imports a PoSA block with Osaka active and a block gas limit of 10,000,000.
The author's reward transaction declares `2^63 - 1` gas.
Its receipt records actual call gas and the block charges the sum of the transfer and reward gas.
A different account signed a zero-price legacy call with the same destination, value, calldata and gas allowance at its own first nonce.
Direct state processing rejected it with `ErrGasLimitTooHigh`.

## Archive Checks

[Replay](../oip-26/verification.md#historical-replay) reproduced the state and receipt roots at ZoneZero blocks 44,834,405 and 44,834,406.
The blocks contained two and three fee-delegated transactions respectively, followed by the author's zero-price reward call to `0x1003` with gas limit `2^63 - 1`.
Both block gas limits were 105,000,000.

The following read-only probes used `https://testnet-archive.onechain.nexus:22001` (612044) and `https://mainnet-archive.onechain.nexus:22001` (612055).
Pass these parameters to both `eth_call` and `eth_estimateGas`, replacing the block number for each row.

```json
[
  {"to":"0x0000000000000000000000000000000000003825","gas":"0x1000001"},
  "0x2ac1e66",
  {"0x0000000000000000000000000000000000003825":{"code":"0x5a6300ffadf781106011575f5260205ff35b5f5ffd"}}
]
```

The code returns the gas left after `GAS` if at least `0xffadf7` remains and reverts otherwise.
With 21,000 intrinsic gas and 2 gas for `GAS`, the minimum input is 16,777,217.
Changing the threshold to `0xffadf6` lowers the minimum to exactly the cap.

| Network and block | Timestamp | `eth_call` result | `eth_estimateGas` result |
| --- | ---: | --- | --- |
| ZoneZero 44,834,405 | 1794286799 | `0xffadf7` | 16,777,217 |
| ZoneZero 44,834,406 | 1794286800 | `0xffadf7` | Execution reverted |
| ZoneZero 44,834,406 with the lower threshold | 1794286800 | `0xffadf7` | 16,777,216 |
| ONEchain mainnet 52,108,200 | 1797583488 | `0xffadf7` | 16,777,217 |

## Local Reproduction

Run from the OIPs root with `GO_CROSS` pointing to [v1.5.0][release].
The recorded run used Go 1.27.1 on darwin/arm64.

```sh
(
  set -eu
  base="$PWD/assets"
  cd "${GO_CROSS:-../go-cross}"
  overlay=$(mktemp)
  cat > "$overlay" <<EOF_JSON
{"Replace":{
"$PWD/miner/oip38_test.go":"$base/oip-38/cap_test.go",
"$PWD/eth/oip19_test.go":"$base/oip-19/system_test.go"
}}
EOF_JSON
  go test -mod=readonly -count=1 -v -overlay="$overlay" \
    ./miner ./eth ./core ./consensus/istanbul/engine \
    -run '^(TestOIP38_GasLimit|TestOIP19_SystemTransactions|TestStateProcessorErrors|TestIsSystemTransaction|TestVerifyProposalTransactions|TestApplySystemTransaction|TestApplySystemTransaction_SystemCallGasCap)$'
)
```

## Verification Limits

The ZoneZero estimation change, system transaction replay and signed import tests support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).
The two archived blocks contained no over-limit ordinary transaction.
Rejection of such blocks was tested locally.
Mainnet activation, deployed versions, minimum releases and independent-client agreement remain unverified.

The transition pull request must summarize this path, evidence and limits and record affected client maintainers' review.
The author and editor must confirm accuracy before merge.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
