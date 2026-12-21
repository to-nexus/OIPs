# OIP-58 Implementation Verification

Checks on 2026-12-21 compared [OIP-58](../../OIPs/oip-58.md) with three go-cross releases and archived ZoneZero and mainnet state.
References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require repository access.

## Release Boundary

| Component | Finding |
| --- | --- |
| Admin API | Absent in [v1.4.1][before], added in [v1.4.2][first] and unchanged in [v1.4.3][deployed]. [v1.5.0][current] adapts failed-transaction replay to the new EVM API. All three implementations allow three attempts in 30 seconds. |
| RPC registration | The [Ethereum service][backend] registers the method under `admin`. The [console binding][console] takes one argument. |
| Argument decoding | The [older decoder][old-decoder] decodes `[null]` into a zero-valued `uint64`. The [v1.5.0 decoder][decoder] rejects null for a required argument. Both reject an omitted argument. |
| Signing and submission | The [local node key][key] signs the [StakeHub input][binding]. The [transaction defaults][defaults] supply the pool nonce, fee caps and latest-state gas estimate before [submission][submit]. |
| Inclusion | The method reads state before checking the canonical hash and receipt. It uses [pre-transaction state][replay] to diagnose a failed receipt. The [RPC handler][handler] omits the result when the callback returns an error. |
| Contracts | The [Breakpoint StakeHub][initial] and [v2.0.8][old] lack `suspendByValidator`. The entry point appears in [v2.0.9][nine]. [StakeHub v2.0.10][hub] checks the current validator address and updates [ValidatorSet][set]. |

## Network Support

Both [archive endpoints](../oip-32/verification.md#archive-checks) and the ZoneZero public RPC reported `Geth/v1.4.3-stable-023a1feb/linux-arm64/go1.25.0` through `web3_clientVersion`.
The revision prefix matches [go-cross v1.4.3][deployed].
The mainnet public RPC returned `-32601` for that query.
These observations identify the responding clients only at the time of the checks.

At each block below, call `eth_call` twice from the validator address in the next section to StakeHub at `0x1002`.
Encode `suspendByValidator(uint256)` with `2000000000` and `0` separately, without state overrides.
Both inputs gave the same outcome at each height.

| Network | Block | Outcome |
| --- | ---: | --- |
| ZoneZero (612044) | 44,747,848 | Empty revert data before the StakeHub upgrade. |
| ZoneZero | 44,747,849 and 44,747,898 | Empty revert data with the new StakeHub and the earlier ValidatorSet. |
| ZoneZero | 44,747,899 and 48,373,287 | Success with empty return data. |
| Mainnet (612055) | 52,350,400 | Empty revert data. The StakeHub runtime matched v2.0.8. |

The [separate proxy upgrades](../oip-56/verification.md#upgrade-boundaries) explain why the new StakeHub alone was insufficient.
The [contract comparisons](../oip-56/verification.md#deployed-contracts) identify the implementations at the later heights.

## Validator Transactions

Validator `0x53bdc4196454c15af773bf00d3b4bc1bc913b751` submitted three ordinary dynamic-fee transactions to StakeHub on ZoneZero for operator `0x1ff80eab19c61915ef0ec7752163d72e7274416b`.
The [earlier calls by this validator](../oip-56/verification.md#validator-request-and-reward) used fee delegation (`0x07`).
The following calls used the RPC's transaction type (`0x02`).

| Block | Nonce | Gas limit | Deadline before → after | Transaction hash |
| ---: | ---: | ---: | --- | --- |
| 46,222,375 | 2,404,066 | 125,106 | 0 → 1795696320 | `0x13e1366e747d226417fb793109440e8c3196bd1b72c41fb99b8ede118ff44e59` |
| 46,222,652 | 2,404,092 | 62,011 | 1795696320 → 1795699920 | `0x9c1a8b0ccfe042604fe587821d239f1a56ddf1391eb2b416872e9f15dab38d6b` |
| 46,222,750 | 2,404,093 | 61,581 | 1795699920 → 0 | `0xb47b217756b93eece4dc406a8ec4c61399708a23d5dbf9f1f4632f783a7c03fb` |

For each transaction, the following checks passed.

1. Match `eth_getTransactionByHash` and `eth_getTransactionReceipt` to the block hash and transaction position in `eth_getBlockByNumber`.
   Check chain ID 612044, zero value, sender, destination and the exact 36-byte input for the new deadline.
2. At the parent block, check the sender's nonce with `eth_getTransactionCount`.
   Run `eth_estimateGas` with the same sender, destination and calldata and compare the result with the gas limit.
   The fee cap was 5 gwei, equal to twice the parent base fee of 1 gwei plus the 3 gwei priority fee cap.
3. Check receipt status `1` and the `ValidatorSuspended(address,uint256)` event for the operator.
   Read `getValidatorSuspendInfo(address)` at the parent and inclusion blocks.
   The flag was true exactly when the recorded deadline was nonzero.

At all three blocks, the ERC-1967 implementation slots at `0x1002` and `0x1001` pointed to `0x218737dca81fa3ab597153cd5c928ded6000a002` and `0xaa61db391974531cd30d3fd87d77a4995000a001` respectively.
Using the [runtime comparison procedure](../oip-21/verification.md#runtime-builds), the full code of both implementations matched cross-contracts v2.0.10.
The same builds matched the embedded go-cross v1.4.3 and v1.5.0 runtimes after inserting the local implementation addresses `0xa002` and `0xa001` at the compiler's immutable offsets.

## Release Tests

Run the first command in go-cross v1.4.2, v1.4.3 and v1.5.0 with dependencies installed and UDP binding allowed for node discovery.
Run the second command in v1.5.0.

```sh
go test -mod=readonly -count=1 -v ./eth -run '^TestAdminAPI_SuspendIstanbulValidator$'
go test -mod=readonly -count=1 -v ./consensus/istanbul/engine ./rpc \
  -run '^Test(IsSystemTransaction|ParsePositionalArguments|ParsePositionalArgumentsEmpty)$'
```

All five [admin test cases][admin-tests] passed on each release with Go 1.27.1 on darwin/arm64.
They covered signing, inclusion, nonce conflicts before and after admission, failed receipts and estimation for an unregistered address.
The classifier and both argument parsing tests passed on v1.5.0.

Run in cross-contracts with locked dependencies, Foundry 1.9.0 and Solidity 0.8.30.

```sh
forge test --offline --match-contract '^(StakeHubTest|ValidatorSetTest)$' --match-test '^test_suspend'
```

All 18 tests passed on v2.0.10 and all 19 passed on each of [`2b51dea`][later] and [v2.0.12][release].
They covered current-address authorization, changing and clearing deadlines, last-member protection and reelection after removal.

## Local RPC Checks

The [Go overlay](suspension_test.go) starts a two-validator node with discovery and dialing disabled.
It uses the node's IPC endpoint, observes the transaction pool and imports synthetic blocks.
Only the cancellation case invokes the Go method directly to control its context.

From the OIPs root, set `GO_CROSS` to the absolute path of each client checkout.
Use a short temporary directory path for the Unix socket.

```sh
(
  set -eu
  base="$PWD/assets/oip-58"
  cd "$GO_CROSS"
  overlay=$(mktemp)
  trap 'rm -f "$overlay"' EXIT
  printf '{"Replace":{"%s/eth/oip58_test.go":"%s/suspension_test.go"}}\n' \
    "$PWD" "$base" > "$overlay"
  go test -mod=readonly -count=1 -v -overlay="$overlay" ./eth \
    -run '^TestOIP58_SuspendIstanbulValidator$'
)
```

All seven cases passed on each release.

| Case | Observed result |
| --- | --- |
| Set, extend and clear | The signed transactions carried the expected sender, destination, zero value and calldata. The RPC returned each hash after inclusion. `eth_call` confirmed deadlines 2000000000, 2000003600 and 0. During suspension, `[null]` submitted the clear on v1.4.2 and v1.4.3. On v1.5.0 it returned `-32602`, preserved the deadline and required an explicit zero to clear. |
| Argument limits | Missing, quoted, negative, fractional, extra and overflowing arguments returned `-32602`. Both `2^48` and `2^64 - 1` reached estimation and returned code `3` with the full checked-cast error data. The pool stayed empty. |
| Missing proxy | The RPC returned `-32000` with `stake hub is not deployed` and added no transaction. |
| Three nonce conflicts | Other transactions took nonces 0, 1 and 2. All attempts retained the same input. The RPC returned `-32000` with `suspend tx is dropped 3 times`. |
| Failed receipt | The other validator suspended first in the same block. The RPC reported `-32000`, the failed hash and `NotEnoughValidators()`. The caller stayed active. |
| Caller cancellation | After pool admission the Go method returned the hash and a cancellation error. Later inclusion set the requested deadline. |
| Timeout | After 30 seconds the RPC returned `-32000` with the hash and `context deadline exceeded`. Later inclusion still set the deadline. |

The 2026-12-17 in-process checks also reproduced set and clear with a fresh genesis using the v2.0.12 StakeHub and ValidatorSet runtimes.

## Encoding Checks

```sh
cast calldata 'suspendByValidator(uint256)' 2000000000
cast sig 'ValidatorNotExists()'
cast sig 'SafeCastOverflowedUintDowncast(uint8,uint256)'
```

The results matched the [input vector](../../OIPs/oip-58.md#test-cases), `0x5926e0c3` and `0x6dfcc650` respectively.

## Verification Limits

The IPC tests exercise decoding, signing, pool admission, receipt handling and the resulting contract state.
The archive checks independently confirm the transaction format and state transitions on the same contract implementations.
Together they cover the interface without assuming that a particular tool submitted the observed transactions.

No administrative RPC was called on a live node.
The checks do not establish public namespace exposure, the submitting client version or mainnet support for validator maintenance.
The local tests used ordinary transfers to consume nonces and did not run a live Istanbul proposer.
Missing receipts and unavailable replay state were checked in source only.

[before]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/api_admin.go
[first]: https://github.com/to-nexus/go-cross/blob/68428b46ce976235eef9000a1b84f7ed1e03e43e/eth/api_admin.go
[deployed]: https://github.com/to-nexus/go-cross/blob/023a1feb21abfe5aca67a9502e262b3f399a521f/eth/api_admin.go#L160-L355
[current]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/api_admin.go#L160-L358
[backend]: https://github.com/to-nexus/go-cross/blob/023a1feb21abfe5aca67a9502e262b3f399a521f/eth/backend.go
[console]: https://github.com/to-nexus/go-cross/blob/023a1feb21abfe5aca67a9502e262b3f399a521f/internal/web3ext/web3ext.go#L164-L166
[old-decoder]: https://github.com/to-nexus/go-cross/blob/023a1feb21abfe5aca67a9502e262b3f399a521f/rpc/json.go#L310-L355
[decoder]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/rpc/json.go#L475-L527
[key]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/node/config.go#L399-L424
[binding]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/latest/stake_hub.go#L211-L219
[defaults]: https://github.com/to-nexus/go-cross/blob/023a1feb21abfe5aca67a9502e262b3f399a521f/internal/ethapi/transaction_args.go
[submit]: https://github.com/to-nexus/go-cross/blob/023a1feb21abfe5aca67a9502e262b3f399a521f/internal/ethapi/api.go#L1758-L1780
[replay]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/state_accessor.go
[handler]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/rpc/handler.go
[admin-tests]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/api_admin_test.go
[initial]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol
[old]: https://github.com/to-nexus/cross-contracts/blob/b93e2c5102dc793bdc1bced34554e98e66cb9ed7/src/StakeHub.sol
[nine]: https://github.com/to-nexus/cross-contracts/blob/3905c3a02fd4825739f2cc61dc8c9a11a3670fc2/src/StakeHub.sol
[hub]: https://github.com/to-nexus/cross-contracts/blob/37c49824b3e990344fe8bb83b23d153e934c851c/src/StakeHub.sol
[set]: https://github.com/to-nexus/cross-contracts/blob/37c49824b3e990344fe8bb83b23d153e934c851c/src/ValidatorSet.sol
[later]: https://github.com/to-nexus/cross-contracts/tree/2b51dea00aa92fd51e921ebf18171dd522aa7d7d
[release]: https://github.com/to-nexus/cross-contracts/tree/180efbbbf54838097759aa245c21b1a15451bfa9
