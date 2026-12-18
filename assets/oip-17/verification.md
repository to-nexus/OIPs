# OIP-17 Implementation Verification

The checks on 2026-12-17 compared [OIP-17](../../OIPs/oip-17.md) with [go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9) and sampled ONEchain mainnet and ZoneZero.

## Implementation Review

The initial inspection on 2026-10-28 used [revision `4c0838f`](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156).
At that revision, Shanghai without Adventure selected zero-difficulty block preparation.
The [OIP-4 tests](../oip-4/verification.md#reproducing-the-tests) verified that v1.5.0 prepares and imports Istanbul blocks across Shanghai with Adventure simultaneous, delayed or disabled.

| v1.5.0 path | Observed behavior |
| --- | --- |
| [Fork configuration](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go) and [network presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go) | `IsAdventure` checks London and the timestamp. Fork ordering requires Shanghai no later than Adventure. Both presets set all three activation values to zero. |
| [Instruction selection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/evm.go) and [jump table](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/jump_table.go#L147-L152) | Adventure adds EIP-1153 and EIP-5656 to Shanghai and retains legacy `SELFDESTRUCT`. |
| [State preparation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state/statedb.go), [intrinsic gas](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go) and [initcode limits](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/common.go) | Coinbase warming, creation transaction metering and initcode limits still check Shanghai. |
| [Signer](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/transaction_signing.go) and [pool validation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/txpool/validation.go) | Adventure admits type `0x07` alongside legacy, access-list and dynamic-fee transactions. |
| [Block context](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/evm.go) and [transfer logs](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/cross_transfer_log.go) | Adventure selects `CrossTransfer` for native transfers. Istanbul derives the EVM random value from the header digest independently of Adventure. |
| [Fee calculation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/misc/eip1559/eip1559.go) and [collection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L850-L881) | Istanbul keeps its gas limit and base fee rules. The configured beneficiary or fallback coinbase receives the full execution fee in this profile. |
| [Genesis](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/genesis.go), [Istanbul headers](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go) and [block bodies](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/block_validator.go) | Shanghai genesis includes an empty withdrawal commitment and list. Ordinary Adventure blocks before Cancun omit both. |
| [Precompiles](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go), [genesis allocation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/predeploy/predeploy.go) and [upgrades](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go) | Adventure retains Berlin precompiles. The presets include CrossEx, bridge contracts and Multicall3 at genesis. Adventure triggers no contract replacement. |

## Reproducing the Tests

From the OIPs repository root, use a clean go-cross v1.5.0 checkout at `../go-cross` or set `GO_CROSS` to its path.
The Go overlay runs [two tests](adventure_test.go) against the client using the signed [OIP-2 vector](../oip-2/fee-delegation.json) on local chains.

```sh
export OIP2_VECTOR="$PWD/assets/oip-2/fee-delegation.json"
testfile="$PWD/assets/oip-17/adventure_test.go"
cd "${GO_CROSS:-../go-cross}"
overlay=$(mktemp)
printf '{"Replace":{"%s/consensus/istanbul/backend/oip17_test.go":"%s"}}\n' "$PWD" "$testfile" > "$overlay"
go test -mod=readonly -overlay="$overlay" -count=1 -v ./consensus/istanbul/backend -run '^TestOIP17_'
go test -mod=readonly -count=1 -v ./core ./core/types ./core/state ./core/vm \
  -run '^(TestFeeDelegation(Signing|MinedChargesPayer)|TestCrossTransferSig|TestAddTransferLog_(transferTx|callContract)|TestOpMCopy|TestTransientStorageReset|TestStateDBTransientStorage)$'
```

Both overlay tests and all eight selected release tests passed with Go 1.27.1 on darwin/arm64.
`TestOIP17_Activation` checked an unset timestamp, activation at zero, inactive London and rejection of missing or late Shanghai.

`TestOIP17_Adventure` used Shanghai at time 0, Adventure at time 2 and no later forks.
Each case started from the same genesis because both transactions use nonce zero.
The test restored the fixture timestamp after preparation, signed with one validator and imported each block.

| Time | Transaction | Result |
| --- | --- | --- |
| 1 | Sender-paid `0x02` | Transfer succeeded without a protocol log. Pool validation and message conversion rejected the separate `0x07` vector. |
| 2 | Sender-paid `0x02` | One CrossEx log captured the sender's balance after gas prepayment and transfer, before refund. |
| 2 | Payer-funded `0x07` | Pool validation accepted the transaction. One CrossEx log captured the sender's balance after the transfer with no gas debit. |

The test checked log topics and all 96 data bytes, the absence of withdrawal fields and the final balances of the sender, payer, recipient and fee beneficiary.
Both payment paths used 21,000 gas and credited the full fee to the same beneficiary.
Separate EVM calls rejected each of `TSTORE`, `TLOAD` and `MCOPY` at time 1 and returned the expected word at time 2.

The release tests covered fee delegation signatures and payment, transfer logs, transient storage rollback and reset, and overlapping and zero-length memory copies.
The [OIP-2](../oip-2/verification.md) and [OIP-3](../oip-3/verification.md) records describe additional transaction and log checks.

## Archive RPC Checks

At each endpoint, `eth_chainId` identified the network and `eth_getBlockByNumber` returned genesis and block 100.
The genesis hashes matched the [client presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/cross_params.go).
Both genesis responses included the empty withdrawals root and an empty list.
Both block 100 responses omitted those fields and had timestamps earlier than the respective preset Cancun times.
The [OIP-33 archive checks](../oip-33/verification.md#archive-checks) confirmed the corresponding RLP encodings at genesis, block 1 and the Cancun boundary.

| Endpoint | Chain ID | Block 100 hash |
| --- | --- | --- |
| `https://mainnet-archive.onechain.nexus:22001` | 612055 | `0x69c395c6f0765d820e2d946b3d60de5a061751abf63094f0b219fd496e8efeb3` |
| `https://testnet-archive.onechain.nexus:22001` | 612044 | `0xa068d82d0f13e73a30ba0905bf4c66793781cb991e4ba600b3790d30df959b99` |

At block `0x64`, an `eth_call` with creation data `0x602a5f5d5f5c5f5260205f60205e60206020f3` and gas `0x186a0` stored 42 in transient slot zero, loaded it and copied the word to memory offset 32.
Both endpoints returned the 32-byte word ending in `2a`, matching the local Adventure result.

### Recorded Transfers

An `eth_getLogs` query for the [CrossTransfer event](../../OIPs/oip-3.md) at the CrossEx address covered blocks 5,000,000 through 5,000,099 on each network.
For each sample below, `eth_getTransactionByHash` and `eth_getTransactionReceipt` agreed on the transaction type and block hash.
The transaction hash appeared at the reported index in the block returned by `eth_getBlockByNumber`.

| Network | Block | Type | Transaction hash |
| --- | --- | --- | --- |
| ONEchain mainnet | 5,000,046 | Legacy | `0x52eb249a02148aae3c57573667b8c36a15008b8e99ddcc99f15b86c38321d8aa` |
| ZoneZero | 5,000,052 | `0x07` | `0x0a3ef6e55a4c0716a2287995742534c1f880f2e82be029d4be8389563fc3241c` |

Both receipts reported success.
The first log in each receipt matched the CrossEx address, event signature, sender and recipient.
Its 96-byte data field began with the transaction value.
On ZoneZero, the transaction and receipt also reported the same `feePayer`, distinct from the sender.

## SELFDESTRUCT Compatibility

The [OIP-34 fixtures](../oip-34/verification.md#execution-fixtures) reproduced the state roots and gas usage of 129 Shanghai cases with the Adventure table.
The [archive simulations](../oip-34/verification.md#archive-execution-checks) confirmed the change in self-transfer behavior at both Breakpoint boundaries.

## Verification Limits

The finalized dependencies, signed block imports and recorded transactions support retrospective registration of the existing Adventure profile.
The tests cover selected cases in one client and do not establish cross-client agreement or exhaustive opcode coverage.
The local tests checked balance snapshots and fee accounting.
The archive checks did not replay the transactions or independently verify receipt proofs.
The opcode calls used historical state through the responding node and cannot identify historical binaries, the first activation block or the minimum compatible release.

## Registration Review

The Draft-to-Final pull request must identify [OIP-1's retrospective path](../../OIPs/oip-1.md#documenting-existing-deployed-behavior) and summarize this evidence and its limits.
Before merge, the author and editor must confirm accuracy and the pull request must record [agreement from the responsible maintainers or participants](../../OIPs/oip-1.md#final-and-living).
