# OIP-57 Implementation Verification

The 2026-12-21 checks cover [OIP-57](../../OIPs/oip-57.md) on ZoneZero and compare it with mainnet.
References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require repository access.

## Source Revisions

| Source | Behavior checked |
| --- | --- |
| [go-cross v1.5.0 registry][registry] and [Istanbul system calls][engine] | Breakpoint passes the pool address to StakeHub and RewardHub. Finalization calls RewardHub with the fees and tip. |
| [DelegationPool][pool] and [RestakeManager][manager] | Index updates, unbonding, transfers, slashing and the distinction between the pool's commission limit and the manager's stricter limit. |
| [StakeHub][hub] and [RewardHub][reward] | User permissions, operator minimums, beneficiary lookup and rollback on failed settlement. |
| [CrossReserve][cross] and [ProtocolReserve][protocol] | Funding and separate balances for forfeitures, slashed funds and unpaid rewards. |

The reference contracts match [`2b51dea`][zone].
The [Breakpoint pool][initial] used aggregate index rounding, allowed router slashing and lacked cancellation, transfers and delegated compounding.
The [later mainnet pool][old] added those operations and restricted slashing to StakeHub, while retaining aggregate rounding.

## Deployed Contracts

At the heights below, `StakeHub.delegationPool()` and `RewardHub.delegationPool()` returned the same [pool proxy used at Breakpoint](../oip-25/verification.md#installed-contracts) on each network.
Read the ERC-1967 implementation slot with `eth_getStorageAt` and fetch the full runtime with `eth_getCode` at the same height using the [archive endpoints](../oip-32/verification.md#archive-checks).
Build with Solidity 0.8.30, Prague, via IR, 200 optimizer runs and each revision's metadata settings.
Compare all bytes after [inserting the UUPS immutable addresses](../oip-21/verification.md#runtime-builds).

| Read or comparison | ZoneZero (612044) | Mainnet (612055) |
| --- | --- | --- |
| Block | 48,373,287 | 52,350,400 |
| DelegationPool implementation | `0x111111100433f51b53001a65f113ff81660e3aef` | `0x1111111ce67040afedcc6bf5f3e93b06e710f823` |
| Pool runtime | [`2b51dea`][zone] and [v2.0.12][release] | [v2.0.8][old] |
| StakeHub and RewardHub | [`2b51dea`][zone] | [v2.0.8][old] |
| CrossReserve and ProtocolReserve | [`2b51dea`][zone] and [v2.0.12][release] | [`373dfdd`][initial] |
| `posaActivation()` | 29,365,583 | 34,808,987 |
| `minStake()` | 5 ONE | 10 ONE |
| `unbondingPeriod()` | 10,800 seconds | 1,209,600 seconds |
| `router()` | StakeHub (`0x1002`) | `0x78d755d5ab1ac6d6aa75f6d4de46f3927a8add91` |
| `stakeTransferor()` | `0x14eeeff58d32d4d016e2fc1421ffe34de5cd44a8` | `0x93bfe74051ba3bf02eb301e5e71893115fa7854e` |
| StakeHub `stakeTransferAccount()` | Zero address | Getter unavailable |
| Pool `compounder()` | `0xfbf2a08e39fc1707833b53c8c3c00052de1a63fe` | Getter unavailable |

Both pools were active, authorized RewardHub (`0x1003`) as distributor and returned equal `totalStaked()` and `totalSupply()`.
CrossReserve returned true for `isWithdrawer(pool)` and ProtocolReserve returned true for `isDepositor(pool)`.
Both StakeHub instances required 1,000,000 ONE for validators and allowed 100 unbonding requests per account.
The ZoneZero compounder matched RestakeManager in both pool builds and pointed back to the same pool.
Both unavailable getters reverted with empty data on mainnet.

### ZoneZero Upgrades

For each pool upgrade, the `Upgraded(address)` log agreed with the proxy slot, block hash and transaction position.
The adjacent blocks gave these full runtime matches.

| Upgrade block | Previous block | Upgrade block result |
| ---: | --- | --- |
| 44,747,824 | [v2.0.8][old] | [v2.0.10][ten] and [v2.0.11][eleven]. The pool rounds each allocation up, accepts a maximum transfer amount and rejects operator transfers through the separate transferor. |
| 47,500,966 | [v2.0.10][ten] and [v2.0.11][eleven] | [`2b51dea`][zone] and [v2.0.12][release]. The accounting rules above remain in effect. |

The [StakeHub upgrade](../oip-56/verification.md#upgrade-boundaries) occurred separately.
Its runtime matched v2.0.8 at 44,747,848 and v2.0.10 at 44,747,849.
Calling `stakeTransferAccount()` reverted at the first height and returned zero at the second, disabling the StakeHub transfer path.

## Accounting on Chain

For each block, read the pool and RewardHub logs with `eth_getLogs`.
Check the block hash and transaction position against `eth_getBlockByNumber` and compare the pool implementation, balances, queue, supply, index and dust with the parent block.
Amounts are in wei unless marked ONE.

| Network and block | Pool activity before reward settlement | Index increase | Dust added |
| --- | --- | ---: | ---: |
| ZoneZero 48,116,164 | Deposit of 5,000 ONE. | 33,868,723,368 | 45,993,716 |
| ZoneZero 48,368,367 | Delegated restake split between owner and commission beneficiary. | 33,846,342,509 | 78,826,803 |
| Mainnet 52,348,445 | Cancellation restored 866373745741996143971 to stake before maturity. | 18,021,236,825 | 387,292,093 |
| Mainnet 52,348,523 | The same account compounded 1217821016321604 and transferred 20 ONE. The block also included 17 delegated restakes. | 18,021,179,629 | 481,491,979 |
| Mainnet 52,349,011 | A claim paid 12002059794247778195999 and preserved the seven remaining requests in order. | 18,021,025,244 | 147,325,267 |

In each block, add deposits, cancelled payouts and gross compounded rewards to the parent supply.
Use this supply to compute the index increase from the pooled amount in `RewardDistributed`.
Apply [the pool's rounding rule](../../OIPs/oip-57.md#reward-index-and-rounding) on ZoneZero and [aggregate rounding](../../OIPs/oip-57.md#backwards-compatibility) on mainnet.
Adding the producer commission and tip then reproduced the closing supply.
CrossReserve funded 9.5129376 ONE per block.
The pool's native balance changed by that amount plus the tip and deposits, less claims.

For example, ZoneZero transaction `0xb269c3bd096329c2fdad09ec38723871e1a292dee06475caee0b4e4f0662f5b7` compounded the owner's entire parent-block reward.
The `CompoundedFor` event and account balances agreed on the split.

```text
gross reward    = 10723719752320925906 + 1000000000000000 = 10724719752320925906
supply at index = 267009363109929850722830906 + 10724719752320925906
index increase  = floor(9037290720000000000 * 10^18 / supply at index)
                = 33846342509
closing supply  = supply at index + 475646880000000000 + 816372000000000
                = 267009374311112855043756812
owner earned    = floor(2112443284774543544276847 * 33846342509 / 10^18)
                = 71498478947316225
```

## Release Tests

Run in each cross-contracts source export with locked dependencies, Foundry 1.9.0 and Solidity 0.8.30.

```sh
forge test --offline \
  --match-contract '^(DelegationPoolTest|StakeHubTest|RewardHubTest|ProtocolReserveTest|CrossReserveTest|RestakeManagerTest)$'
```

| Revision | Passed with default isolation |
| --- | ---: |
| [v2.0.8][old] | 167/167 |
| [v2.0.10][ten] | 219/220 |
| [v2.0.11][eleven] | 233/233 |
| [`2b51dea`][zone] | 238/238 |
| [v2.0.12][release] | 239/239 |

In v2.0.10, `RestakeManagerTest.test_restakeReward_usesContextForEveryAccountInBatch` set a transient beneficiary and restaked in separate top-level calls.
With isolation enabled the first restake passed a zero beneficiary and a positive commission to `compoundFor`, reverting with `InvalidAccount()`.
Rerunning the same command with `FOUNDRY_ISOLATE=false` passed 220/220.
The [v2.0.11 test][batch] sets the context and restakes within one call.

Run in go-cross v1.5.0.

```sh
go test -mod=readonly -count=1 ./contracts ./consensus/istanbul/engine \
  -run '^Test(InitSystemContract|DistributeRewards|ComputeNextCouncil|Engine_QueryEligibleValidator|SlashValidators|SlashValidatorsRevert)$'
```

All six Go tests passed with Go 1.27.1 on darwin/arm64.
The [registry test](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade_test.go) checked the initialization arguments.
The [engine tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus_test.go) covered reward and slash calls, council selection and peer eligibility.

## Fork Tests

The [integration suite][integration] passed both tests on each archive fork.
Run the first command from `2b51dea` and the second from v2.0.12.
Both use the same test source.

```sh
TEST_FORK_URL=testnet_archive TEST_FORK_BLOCK=48373287 \
  forge test --offline --match-contract '^StakeValidatorRewardIntegrationTest$' -vv
TEST_FORK_URL=mainnet_archive TEST_FORK_BLOCK=52350400 \
  forge test --offline --match-contract '^StakeValidatorRewardIntegrationTest$' -vv
```

The staking test cancelled an unbonding, simulated seven reward blocks, restaked, transferred stake and claimed a partial withdrawal after maturity.
The validator test exercised registration, penalties and changes to the active set.
The suite impersonated authorities and producers and used a BLS stand-in.
It set the transfer account locally where the setter existed.

## Additional Accounting Checks

Copy [PoolAccounting.t.sol](PoolAccounting.t.sol) into `test/` in each of the `2b51dea` and v2.0.12 exports.

```sh
forge test --offline --match-contract '^PoolAccountingTest$' -vv
```

All seven additional cases passed on each revision.
With inherited [StakeHub tests][fixture], the totals were 77/77 and 78/78 respectively.

| Case | Result |
| --- | --- |
| [Two-account example](../../OIPs/oip-57.md#test-cases) | Allocation preceded commission. After cancellation, maximum transfer and restaking, total stake and native balance both equaled 111 ONE. |
| Activation | At 1 ONE per block, a first deposit of 20 earned 2. Withdrawing half forfeited 1. At activation the preview showed 1 and restaking settled 3, including two pending blocks. |
| Slash and claim | A slash of 85 ONE took 30 staked and 55 from the queue in request order. Cancellation at maturity reverted and 15 remained claimable. |
| Sweep | On 3 ONE, distributing 10 wei credited 9 wei and left 1 wei for the owner to sweep to ProtocolReserve. |
| Fractional allocation | On 1.5 ONE, two distributions of 2 wei accrued 3 wei without increasing the sweepable counter. |
| Commission | The pool accepted a commission equal to the full reward. The separate RestakeManager tests rejected it on the smart account path. |
| Validator | Cancellation restored peer eligibility. Election power returned only after unjailing. Revocation allowed a full exit through the configured StakeHub path while the pool transferor remained blocked. |

## Verification Limits

The runtime matches identify compatible builds, and some implementations match more than one revision.
ZoneZero StakeHub and RewardHub differed from v2.0.12.
The sampled mainnet deployment retained the earlier rules.
The archive reads cover selected transactions and heights only.
The local tests supplied authorized callers and did not submit network transactions or run a live consensus round.

[registry]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go
[engine]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go
[initial]: https://github.com/to-nexus/cross-contracts/tree/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6
[old]: https://github.com/to-nexus/cross-contracts/tree/b93e2c5102dc793bdc1bced34554e98e66cb9ed7
[ten]: https://github.com/to-nexus/cross-contracts/tree/37c49824b3e990344fe8bb83b23d153e934c851c
[eleven]: https://github.com/to-nexus/cross-contracts/tree/f5fddd0a87dd24405ccfd660df704c858a9c0604
[zone]: https://github.com/to-nexus/cross-contracts/tree/2b51dea00aa92fd51e921ebf18171dd522aa7d7d
[release]: https://github.com/to-nexus/cross-contracts/tree/180efbbbf54838097759aa245c21b1a15451bfa9
[pool]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/DelegationPool.sol
[manager]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/utils/RestakeManager.sol
[hub]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/StakeHub.sol#L173-L288
[reward]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/RewardHub.sol#L123-L201
[cross]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/CrossReserve.sol
[protocol]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/ProtocolReserve.sol
[batch]: https://github.com/to-nexus/cross-contracts/blob/f5fddd0a87dd24405ccfd660df704c858a9c0604/test/RestakeManager.t.sol
[integration]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/test/Integration.t.sol
[fixture]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/test/StakeHub.t.sol
