# OIP-29 Implementation Verification

On 2026-12-18, the checks compared [OIP-29](../../OIPs/oip-29.md) with [go-cross v1.5.0][release], archive simulations and signed Istanbul blocks.

## Implementation Review

The [maintainer approval for go-cross #43](https://github.com/to-nexus/go-cross/pull/43#pullrequestreview-3204028909) covered set-code transactions, authorization processing, delegated execution and pool policy.
The approved revision `cd12c67` differed from the merge only in `version/version.go`.
The original inspection on 2026-10-29 used `4c0838f`.
Its [execution precheck](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/state_transition.go#L443-L452) lacked an explicit Prague guard and its [RPC defaults](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/internal/ethapi/transaction_args.go#L137-L155) allowed `yParity > 1`.
The tests below cover both checks added after the original approval.

| Path in v1.5.0 | Behavior |
| --- | --- |
| [Encoding](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/tx_setcode.go#L37-L67) and [authorization signature](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/tx_setcode.go#L118-L166) | Each authority signs its chain ID, target and nonce independently of the sender. |
| [Signer selection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/transaction_signing.go#L41-L55) and [Breakpoint signer](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/transaction_signing.go#L310-L320) | Breakpoint enables sender recovery for type `0x04` independently of Prague. |
| [Pool admission](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/txpool/validation.go#L86-L92), [list length](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/txpool/validation.go#L201-L206) and [execution](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L719-L731) | Both paths require Prague and a nonempty list. Execution also rejects creation. |
| [Pending authorities](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/transaction.go#L636-L666) and [pool limits](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/txpool/legacypool/legacypool.go#L623-L688) | The pool tracks recovered signers before state-dependent tuple checks. It limits pending transactions and permits same-nonce replacements. |
| [Execution order](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L960-L990) and [tuple processing](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L1193-L1318) | The sender nonce advances first. Recovery warms the authority before the code and nonce checks. Accepted tuples update the refund counter for existing accounts. |
| [EVM lookup](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/evm.go#L732-L758) and [CALL-family gas](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/eips.go#L565-L570) | Execution follows one indicator. The four call instructions account for access to the target. |
| [RPC defaults](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/transaction_args.go#L135-L175) and [type selection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/transaction_args.go#L546-L590) | An authorization list selects type `0x04`. Filling checks the destination and parity and estimates gas when omitted. |
| [Fee delegation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/tx_feedelegate_dynamic_fee.go#L28-L50) and [GasAbs](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/gasabs/client.go#L209-L225) | The wrapper and sponsorship path require a type `0x02` payload. |

## Archive Checks

| Network | Archive endpoint | First Prague block `H` | Timestamp |
| --- | --- | ---: | ---: |
| Mainnet (612055) | `https://mainnet-archive.onechain.nexus:22001` | 34,808,967 | 1780282800 |
| ZoneZero (612044) | `https://testnet-archive.onechain.nexus:22001` | 29,365,581 | 1778814000 |

The probes checked `eth_chainId`, parent hashes and [preset timestamps](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L30-L93) at `H - 1`, `H` and `H + 1`.
The timestamps were one second apart.
None of the six blocks contained a type `0x04` transaction.

A disposable authority `A` signed a nonce-zero authorization for each chain using `types.SignSetCode`.
The target was `0x0000000000000000000000000000000000029029`.
At each height, both addresses had empty code and `A` had nonce zero.
The probe called `A` with the signed list and overrode the target code with `0x305f52303b6020523860405260605ff3`.
It returned three words for `ADDRESS`, `EXTCODESIZE(ADDRESS)` and `CODESIZE`.

| `eth_call` on both networks | `H - 1` | `H` and `H + 1` |
| --- | --- | --- |
| Signed authorization | Invalid opcode `0xef` | `(A, 23, 16)` |
| Indicator installed by override at `A`, no list | Invalid opcode `0xef` | `(A, 23, 16)` |
| Tuple chain ID changed to 1 | `0x` | `0x` |
| No list or indicator | `0x` | `0x` |

At and after `H`, `debug_traceCall` with `callTracer` and `onlyTopCall: true` reported 46,137 gas for the signed call.
`eth_estimateGas` returned 46,519.
At `H`, 46,136 gas failed and 46,137 succeeded.
An empty list failed, while a tuple with `yParity = 27` returned `0x`.

### RPC Construction

Separate `eth_fillTransaction` requests used the live endpoints with an explicit gas limit of 100,000.
Both returned an unsigned type `0x04` transaction preserving the signed tuple and rejected a missing destination.
In separate requests, both also encoded an empty list and a tuple with `yParity = 27`.
Filling a transaction establishes its encoding only.

The local v1.5.0 client returned `ErrTxTypeNotSupported` before reaching the EVM for the pre-Prague call.
It also rejected parity 27 during filling.
When supplied directly in a signed transaction, that tuple was skipped during execution.

## Local Tests

[The block test](delegation_test.go) used each public chain ID and its Prague and Breakpoint timestamps.
Each local chain used one Istanbul validator without PoSA and disabled later Alpha, Bravo and Osaka forks.
The test signed, RLP-encoded, decoded and imported six blocks per chain and checked canonical receipts and state.
Before Prague, the pool and transaction-to-message conversion rejected type `0x04`.
The next five blocks each carried one signed transaction.

| Transaction | Result after import |
| --- | --- |
| Install a writer for an existing authority | Slot zero at the authority became 42. The writer's storage stayed empty. The receipt charged 55,605 gas. |
| Skip six invalid tuples, then install a reverting target with chain ID zero | The write of 43 reverted. The new indicator, nonce 2 and value 42 remained. Seven tuple charges and one refund yielded 188,509 gas. |
| Apply two updates and replay the first | The second target contained another indicator. Execution halted at `0xef` after one lookup. Nonce 4 and both refunds persisted, leaving a charge of 275,000 gas. |
| Clear the delegation | Code became empty, nonce reached 5 and storage retained 42. |
| Sender at nonce 4 authorizes itself | The tuple used nonce 5. The sender ended at nonce 6 with the writer delegation and its own stored value of 42. |

The skipped tuples used a wrong chain ID, maximum nonce, zero `r`, parity 27, an authority with ordinary code and a mismatched nonce.
Separate checks rejected creation, an empty list and a set-code payload inside a type `0x07` wrapper.
With Breakpoint active and Prague unset, sender recovery succeeded while the pool and execution rejected the transaction.
The [OIP-30 settlement test](../oip-30/verification.md#local-tests) checked the capped authorization refund and calldata floor with 100 and 1,000 nonzero bytes.

The [pool tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/txpool/legacypool/legacypool_test.go#L2316-L2671) exercised sender limits, replacements and reorganization of pending authorizations.
[The RPC test](rpc_test.go) used a local test backend with the mainnet chain ID and an unlocked test account.
It compared `Call`, `EstimateGas` and `FillTransaction`, then signed and decoded the raw transaction.
The decoded transaction preserved the list, recovered distinct sender and authority addresses and had no fee payer.

## Reproduction

From the OIPs root, set `GO_CROSS` to a clean [v1.5.0][release] source tree.
All 12 top-level tests passed with Go 1.27.1.

```sh
(
  set -eu
  base="$PWD/assets"
  cd "${GO_CROSS:-../go-cross}"
  overlay=$(mktemp)
  cat > "$overlay" <<EOF
{"Replace":{
  "$PWD/consensus/istanbul/backend/oip29_test.go":"$base/oip-29/delegation_test.go",
  "$PWD/internal/ethapi/oip29_test.go":"$base/oip-29/rpc_test.go",
  "$PWD/consensus/istanbul/backend/oip30_test.go":"$base/oip-30/floor_test.go"
}}
EOF
  go test -mod=readonly -count=1 -v -overlay="$overlay" \
    ./consensus/istanbul/backend ./core ./core/types ./core/txpool/legacypool ./internal/ethapi \
    -run '^(TestOIP29_.*|TestOIP30_Settlement|TestEIP7702|TestParseDelegation|TestSetCodeAuthorizationJSONYParity|TestSetCodeTransactions|TestSetCodeTransactionsReorg|TestSetDefaultsEmptyAuthList|TestCreateAccessListAuthorizationGas|TestFeeDelegationSigning|TestFeeDelegationReplacementNotDoubleCounted)$'
)
```

## Verification Limits

The archive calls reproduce delegated execution at historical block boundaries.
The signed imports establish authorization, rollback and gas behavior in the reference client.
Together with the implementation review they support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).

No public transaction was submitted.
The checks did not identify the first mined set-code transaction or deployed binaries, or test production wallets, multiple validators or independent clients.
The transition pull request must record the evidence, limits and author and editor accuracy checks.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
