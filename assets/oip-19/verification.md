# OIP-19 Implementation Verification

The checks on 2026-12-17 compared [OIP-19](../../OIPs/oip-19.md) with [go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9) and transactions from ONEchain mainnet and ZoneZero.
The original inspection on 2026-10-29 covered [revision `4c0838f`](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156).

## Implementation Review

| v1.5.0 path | Observed behavior |
| --- | --- |
| [Classification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L132-L151) and [destinations](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/const.go#L60-L70) | The engine checks legacy encoding, destination, zero price and signer. A dynamic-fee [suspension request](../oip-58/verification.md#release-tests) stays ordinary. |
| [State processor](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L120-L203) | Rejects ordinary transactions after the suffix, passes classified transactions to finalization and checks one receipt per body entry. |
| [Finalization and assembly](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L1015-L1193) and [PoSA calls](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go) | Both paths run initializers before penalties, reward distribution, mitigation and council updates. Import rejects leftover entries. |
| [Matching and execution](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L1404-L1676) | A signing-hash mismatch leaves the entry pending. A match consumes it before execution. Only a successful call advances the nonce, charges block gas and produces a receipt. |
| [Header validation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L519-L521) and [state validation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/block_validator.go#L148-L203) | The header limits total gas. Import compares executed gas, bloom, receipt root and state root with the header. |
| [Historical state](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/state_accessor.go#L233-L304) and [tracing](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/tracers/api.go#L1096-L1108) | Both use `ApplySystemTransaction` for validated system transactions. Its tracer receipt reports gas for that call alone. |

[PR #68](https://github.com/to-nexus/go-cross/pull/68) introduced the shared execution path.
The [approved revision](https://github.com/to-nexus/go-cross/pull/68#pullrequestreview-4531156871) has the same Git tree as [`31205158d`](https://github.com/to-nexus/go-cross/commit/31205158d88e90bbb224542f9adb6d68c7d06bdb).
That review covered the client change.
The later [BreakpointBravo omission check](../../OIPs/oip-36.md) has separate activation rules.

## Reproducing the Tests

From the OIPs repository root, use a clean go-cross v1.5.0 checkout at `../go-cross` or set `GO_CROSS` to its path.
The overlay adds [block execution tests](system_test.go) and [optional slash tests](optional_test.go) without changing the checkout.

```sh
testfile="$PWD/assets/oip-19/system_test.go"
optional="$PWD/assets/oip-19/optional_test.go"
cd "${GO_CROSS:-../go-cross}"
overlay=$(mktemp)
printf '{"Replace":{"%s/eth/oip19_test.go":"%s","%s/consensus/istanbul/engine/oip19_test.go":"%s"}}\n' \
  "$PWD" "$testfile" "$PWD" "$optional" > "$overlay"
go test -mod=readonly -overlay="$overlay" -count=1 -v ./eth ./consensus/istanbul/engine \
  -run '^(TestOIP19_.*|TestIsSystemTransaction|TestApplySystemTransaction(_SystemCallGasCap)?|TestEngine_(Finalize|MitigateSlashedValidators)|TestSlashValidators(Revert)?|TestDistributeRewards|TestUpdateValidatorSet)$'
```

Both overlay tests and nine release tests passed with Go 1.27.1 on darwin/arm64.

| Test | Result |
| --- | --- |
| `TestOIP19_SystemTransactions` | A single validator signed and imported the first PoSA block after a Breakpoint genesis initialized by `core.MakeGenesis`. An ordinary transfer used nonce 0. The reward transaction used nonce 1, the expected fee and tip, and the maximum signed 64-bit gas limit. |
| Import, replay and tracing | The imported reward receipt matched assembly gas and bloom. Reconstructing state at index 1 and replaying the reward produced nonce 2 and the imported state root. `TraceBlockByHash` returned the transaction hashes and per-call gas of both receipts. |
| Invalid inputs | Assembly rejected a gas limit one below the total. Direct state processing rejected reversed order, a missing or duplicated reward, signed changes to nonce, value or calldata, and a reverting RewardHub. |
| [Osaka gas cap](../oip-38/verification.md#system-transactions) | A zero-price reward call signed by a different account at its first nonce failed the ordinary gas limit check. |
| `TestOIP19_OptionalSlash` | With Bravo disabled, changing slash calldata left the transaction pending and prevented the reward match. A matching slash that reverted followed by a nonce-0 reward produced one receipt for two entries. The processor's receipt-count check rejects that result. |
| [Engine tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine_test.go) | Classification, replay versus consensus execution and the separate gas cap used by simulation. |
| [Finalization tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus_test.go) | Slash and mitigation omissions before and after Bravo, reverting calls, reward calculation and council updates. |

## Archive RPC Checks

The checks used `eth_chainId`, `eth_getBlockByNumber` with full transactions and `eth_getBlockReceipts` at three consecutive heights per network.
The timestamps were one second before, exactly at and one second after the [preset Breakpoint time](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go).

| Archive endpoint | Chain ID | Boundary timestamp | Boundary block | Block hash |
| --- | --- | --- | --- | --- |
| `https://mainnet-archive.onechain.nexus:22001` | 612055 | 1780282800 | 34,808,967 | `0x69b4912db8ac587ef667f0a0bdc4a2e5bf9a3f2f7ab86dbb1dd0f093a7ef8535` |
| `https://testnet-archive.onechain.nexus:22001` | 612044 | 1778814000 | 29,365,581 | `0xa31271a9a2fd409fd8cecd990ee035f2f4a4e578122701d070fac247de31ab38` |

Both parent blocks had no system transactions.
Each boundary block ended with successful zero-value calls to `0x1001`, `0x1002`, `0x1003` and `0x1004` in nonce order 0 through 3.
Each child ended with `RewardHub.distributeReward` at nonce 0.
The reward value and tip matched the ordinary receipts, including the zero-fee case on mainnet.

| Network | Block | Ordinary transactions | System transactions | System gas | Total gas |
| --- | --- | ---: | ---: | ---: | ---: |
| ONEchain mainnet | 34,808,967 | 1 | 4 | 9,433,047 | 9,467,657 |
| ONEchain mainnet | 34,808,968 | 0 | 1 | 144,266 | 144,266 |
| ZoneZero | 29,365,581 | 5 | 4 | 3,774,205 | 5,298,555 |
| ZoneZero | 29,365,582 | 2 | 1 | 324,388 | 430,602 |

For all ten system transactions, `types.Sender` recovered the header coinbase.
Each used legacy encoding, gas price zero and gas limit `2^63 - 1`.
For all six blocks, the sum of receipt gas matched the header and each cumulative value matched the running total.
The recomputed header hashes and blooms matched the RPC responses.
`types.DeriveSha` reproduced the transaction and receipt roots in all six headers.

### Historical Initializers

All four mainnet inputs matched `contracts.InitSystemContract` with the v1.5.0 preset.
On ZoneZero, StakeHub and RewardHub matched, while two calls followed the [earlier registry](https://github.com/to-nexus/go-cross/blob/21653910573ec68d607907f2c86b77b9c169dad1/contracts/upgrade.go).

| Destination | ZoneZero block 29,365,581 | v1.5.0 registry |
| --- | --- | --- |
| ValidatorSet | `updateValidators` (`0x8ee214d3`) | `initialize` (`0xd561e489`) |
| ValidatorSlash | `initialize()` (`0x8129fc1c`) | `initialize(address)` (`0xc4d66de8`) |

Packing the ZoneZero validators and normalized BLS keys with `PackUpdateValidators` reproduced the entire first input.
The last input contained only the four-byte selector.
The [v1.5.0 registry](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go#L74-L78) explicitly warns about replay from genesis on ZoneZero.
The transaction envelope and ordering agree on both networks, but applying the mainnet initializer bytes to this historical ZoneZero block would fail signing-hash comparison.

## Verification Limits

The local block, invalid cases and archived suffixes support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior) of the existing transaction rules.
The invalid bodies were passed directly to the state processor to isolate execution checks.
The optional slash fixture uses mock headers and contract code and stops at finalization.
The [OIP-26 replay](../oip-26/verification.md#historical-replay) verified the signed report and mitigation transactions against archived state and receipt roots on both networks.
The [OIP-31 replay](../oip-31/verification.md#historical-replay) later reproduced the boundary and child state and receipt roots with each network's original initializers.
The initializer tests did not verify validator seals, deployed binaries or minimum releases.
The transition pull request must record the implementation review, verification limits and author and editor accuracy checks.
