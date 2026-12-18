# OIP-57 Implementation Verification

Checks for [OIP-57](../../OIPs/oip-57.md) ran on 2026-12-17.
References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require repository access.

## Source Revisions

| Source | Behavior checked |
| --- | --- |
| [go-cross v1.5.0 registry](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go) and [Istanbul system calls](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go) | The Breakpoint initialization passes the configured pool address to StakeHub and RewardHub. Finalization calls RewardHub with fees and the computed tip. |
| [DelegationPool at 373dfdd](https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/src/DelegationPool.sol) | Earlier interface, router-authorized slash and reward rounding based on the change in the aggregate index value. |
| [DelegationPool v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/DelegationPool.sol) and [interface](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/interfaces/IDelegationPool.sol) | Caller checks, index updates, deposit and withdrawal accounting, queue operations, compounding, transfers and slashing. |
| [StakeHub](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol) and [RewardHub](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/RewardHub.sol) | Balance and validator checks, transfer permissions, pool lookup and rollback on failed settlement. |
| [CrossReserve](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/CrossReserve.sol) and [ProtocolReserve](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ProtocolReserve.sol) | Reward funding from available reserves and separate accounting for forfeitures, slashed funds and unpaid rewards. |

## Release Tests

Run in cross-contracts v2.0.12 with its locked dependencies installed.

```sh
forge test --offline \
  --match-contract '^(DelegationPoolTest|StakeHubTest|RewardHubTest|ProtocolReserveTest|CrossReserveTest|StakeValidatorRewardIntegrationTest|RestakeManagerTest)$'
```

All 239 executed tests passed with Foundry 1.9.0 and Solidity 0.8.30.
The [fork integration suite](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/Integration.t.sol) skipped setup because `TEST_FORK_URL` was unset.

| Suite | Passed | Relevant checks |
| --- | ---: | --- |
| [DelegationPool](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/DelegationPool.t.sol) | 53 | Pre-activation accrual, rounding, unbonding, commission, transfers and slashing. |
| [StakeHub](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/StakeHub.t.sol) | 71 | Operator minimums, cancellation, transfer permissions and jail. |
| [RewardHub](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/RewardHub.t.sol) | 35 | Pool failures, malformed responses and retained tips. |
| [CrossReserve](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/CrossReserve.t.sol) | 30 | Withdrawer permissions and available balance. |
| [ProtocolReserve](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/ProtocolReserve.t.sol) | 28 | Deposit permissions and balances by source. |
| [RestakeManager](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/RestakeManager.t.sol) | 22 | Delegated restaking and commissions. |

Run in go-cross v1.5.0.

```sh
go test -mod=readonly -count=1 ./contracts ./consensus/istanbul/engine \
  -run '^Test(InitSystemContract|DistributeRewards|ComputeNextCouncil|Engine_QueryEligibleValidator|SlashValidators|SlashValidatorsRevert)$'
```

All six Go tests passed with Go 1.27.1 on darwin/arm64.
The [registry test](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade_test.go) checked the initialization arguments.
The [engine tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus_test.go) covered reward and slash calls, council selection and peer eligibility.

## Additional Accounting Checks

Six temporary Foundry tests passed in a separate v2.0.12 source export using the [StakeHub fixture](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/StakeHub.t.sol).
The fixture used the StakeHub, DelegationPool, CrossReserve and ProtocolReserve implementations with local balances.
Amounts below are in ONE unless a row specifies wei.

| Case | Inputs and observed results |
| --- | --- |
| Commission, withdrawal and transfer | The [two-account example](../../OIPs/oip-57.md#test-cases) returned `(9.5, 1.5, 0, true)`. Cancelling the 21.9 payout restored Alice's stake to 81.9. Her maximum transfer compounded 5.7 and moved 87.6. After Bob restaked, total stake and the pool's native balance both equaled 111. |
| Activation boundary | At height `h` set the rate to 1 and activation to `h + 5`. A first deposit of 20 at `h + 2` earned 2. Withdrawing 10 queued 10 and forfeited 1. At activation `previewEarned` still showed 1. Restaking settled two outstanding blocks and credited 3, bringing stake to 13. |
| Maturity and slashing | Starting from 100, queue 40 for 14 days and 30 for one day. At day one cancellation of the second request reverted. A slash of 85 consumed the 30 staked and 55 from the queue. ProtocolReserve received 85 and the account claimed 15 at the original second maturity. |
| Rounding and sweep | Deposit `3 * 10^18` wei directly through the StakeHub address and distribute 10 wei. The index rose by 3. The account earned 9 wei and the owner swept 1 wei to the unpaid reward balance. |
| Compounding commission | With 10 staked and 1 earned, an authorized compounder assigned the full 1 to another account. The pool returned 1 and total stake became 11. The [RestakeManager suite](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/RestakeManager.t.sol) separately confirmed that its smart account path rejects a commission equal to the reward. |
| Validator checks | With three validators each staking 1,000,000, allocate 30 evenly. Withdrawing 100 queued 100.001 and removed the current address's peer eligibility. Cancellation restored stake to 1,000,000.001 and restored eligibility. Election power stayed zero until explicit unjailing. After revocation, the separate pool transferor was still blocked. The StakeHub transfer to the designated recipient compounded 9.999 and moved 1,000,010. |

## Verification Limits

The release commands exclude the six temporary tests.
Local fixtures supplied the authorized callers for reward distribution and slashing.
The validator test used ValidatorSet with a BLS stand-in.
Client and contract tests ran separately.
These tests do not establish a deployment of v2.0.12.
[OIP-25's archive checks](../oip-25/verification.md#archive-checks) cover the earlier pool, its activation and reserve flows at Breakpoint.
The [OIP-26 tests](../oip-26/verification.md#contract-tests) followed a penalty through StakeHub to the pool and ProtocolReserve, including a matured payout and rollback on jail failure.
The [later ZoneZero pool](../oip-26/verification.md#contract-versions) matched two revisions with the same runtime.
