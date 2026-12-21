---
oip: 57
title: Delegation Pool Staking and Reward Accounting
description: How the delegation pool credits native stake, allocates rewards and settles withdrawals, transfers and penalties.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-12-17
requires: 21, 25, 26, 56
---

# OIP-57: Delegation Pool Staking and Reward Accounting

## Abstract

DelegationPool tracks native stake, rewards and unbonding requests separately.
This proposal defines how deposits, rewards, transfers, withdrawals and slashes change those balances across PoSA activation.

## Motivation

Only staked funds count toward validator requirements.
Uncompounded rewards can increase a withdrawal, and even a matured payout can still be slashed.
Clients need all three balances to calculate what an account can claim.

## Specification

### Account Balances

Read all values at the same block in integer wei.

| Pool view | StakeHub view | Amount |
| --- | --- | --- |
| `balanceOf(account)` | `getStakedAmount` | Stake `B`, including restaked rewards and commissions. |
| `earned(account)` | `getEarnedReward` | Uncompounded rewards at the stored index. |
| `getUnbondingInfo(account)` | `getUnbondingInfo` | Ordered payout amounts and maturity timestamps. |
| `totalStaked()` or `totalSupply()` | `getTotalStaked` | Sum `S` of all staked balances, excluding unbonding payouts and uncompounded rewards. |

Only `B` counts toward the stake requirements for validator registration, election, release from jail and peer eligibility.

### Callers and Deposits

The pool checks its immediate caller and authorizes StakeHub (`0x1002`) independently of the router.

| Pool entry point | Authorized callers |
| --- | --- |
| `deposit`, `withdraw`, `cancelUnbonding`, `claim`, `compound` | StakeHub or the router |
| Both `compoundFor` overloads | StakeHub, the router or the configured `compounder` |
| `transferStake` | StakeHub or the configured `stakeTransferor`, subject to the sender restriction below |
| `distributeReward` | The configured `rewardDistributor`, initially RewardHub at `0x1003` |
| `slash` | StakeHub only |

StakeHub's user-facing staking operations require an unpaused contract and a caller outside the blacklist.
`stake()` credits the caller and `stakeFor(account)` credits the designated account.
Both require `msg.value >= minStake`.
The designated account must also be outside the blacklist.
[OIP-55](oip-55.md#registration) covers the separate registration deposit.

Reject a zero account or amount.
Update the pool and checkpoint the beneficiary before increasing `B` and `S`.
If `S` was zero, repeat the update and checkpoint to settle outstanding pre-PoSA rewards.

### Reward Index and Rounding

Let `P = 10^18` and let `I` be the stored `rewardPerStake()`.
For a positive reward `Q` allocated across `S > 0`, use the supply at allocation time.

```text
delta     = floor(Q * P / S)
I         = I + delta
allocated = ceil(delta * S / P)
dust      = Q - allocated
```

Add only `dust` to `undistributedRewards`.
Rounding down individual accounts' rewards does not increase this counter.
The owner may sweep the counter to ProtocolReserve as unpaid rewards and reset it to zero.

Compute earned rewards from the stored amount `R` and last paid index `J`.

```text
earned = R + floor(B * (I - J) / P)
```

Checkpointing sets `R` to `earned` and `J` to `I`.
Checkpoint an account before changing its stake so its new balance earns only subsequent index increments.

### Transition to PoSA

Let `A` be the pool's `posaActivation()` height.
The pool activates PoSA when `A != 0` and `block.number >= A`, independently of council selection.
The owner can set `A` to a future height only before activation.

Initialize `lastRewardBlock` to `startBlock - 1` if the start block is in the future, otherwise to the initialization block.
For a pool update at height `h`, let `L` be the previous `lastRewardBlock`.

1. Return if `h <= L`.
   Use `E = A - 1` when PoSA is active and `E = h` otherwise.
2. If `E <= L`, set `lastRewardBlock = h` and return.
   If there are blocks to settle but `S == 0`, return without advancing `lastRewardBlock`.
3. With positive supply, request `(E - L) * rewardPerBlock` from CrossReserve.
   Skip a zero request and revert on an incomplete withdrawal.
   Advance `lastRewardBlock` to `h` and allocate the amount received through the reward index.

The initial pre-activation rate is `9.5129376 * 10^18` wei per block.
The owner can set a rate up to `100 * 10^18` wei per block.
A rate change updates the pool before storing the new rate.
Before activation, `previewEarned` includes an estimate for pending blocks when supply is positive.
From activation it returns `earned`, even if the next state update still needs to settle blocks through `A - 1`.

### Block Reward Settlement

[RewardHub](oip-25.md) passes scheduled reward `W` and commission `C`, which includes tip `T` sent as call value.
RewardHub skips the call when `W + T == 0`.

Settle outstanding pre-activation rewards first, then apply these steps in order.

1. If PoSA is inactive or `S == 0`, send `T` to ProtocolReserve as unpaid and return failure without drawing `W`.
2. Withdraw positive `W` from CrossReserve.
   If `W + T == 0` or `C > W + T`, send the available total to ProtocolReserve as unpaid and return failure.
3. For a zero beneficiary, send any positive `C` to ProtocolReserve as unpaid.
4. Allocate `Q = W + T - C` through the index.
   If both `C` and the beneficiary are nonzero, checkpoint the beneficiary at the new index and credit `C` as stake.
   Return success.

Return `(pooled, commissionPaid, unpaid, success)`.
On success the first three values sum to `W + T`, including rounding dust in `pooled`.
If the pool reverts or returns undecodable data, RewardHub rolls back the call and retains the tip.

### Unbonding, Cancellation and Claim

`unstake(x)` calls `withdraw` for the caller.
Require `0 < x <= B` and room for another request.
Read each parameter from StakeHub, falling back to the router if StakeHub has no code or the call reverts.

| Parameter | StakeHub default | Setter range |
| --- | --- | --- |
| `maxUnbondingCount` | 10 requests | 1 to 100. A returned zero disables the pool's count check. |
| `unbondingPeriod` | 14 days | Positive, up to 30 days. |

Update the pool and checkpoint the account.
Realize all of `R` for a full withdrawal or `floor(R * x / B)` for a partial withdrawal, using the original `B`.
Deduct that reward from `R` and `x` from both `B` and `S`.

| Pool state | Queued payout |
| --- | --- |
| Before activation | Queue `x` and forfeit the realized reward to ProtocolReserve. |
| From activation | Queue `x` plus the realized reward. |

Fix `unbondTime = block.timestamp + unbondingPeriod` at withdrawal, regardless of later parameter changes.
Apply the [OIP-56 jail rules](oip-56.md#jail-and-release) to remaining stake.
A jail failure reverts the withdrawal.

- **Before maturity**, `cancelUnstake(index, expectedAmount, expectedUnbondTime)` requires an exact match at the current index.
  Remove the request and redeposit the entire payout under the deposit checkpoint rules.
  Jail status stays unchanged.
- **At or after maturity**, `claimUnstake` pays all matured requests in one transfer without updating the reward index.
  The no-argument call passes the caller as recipient.
  StakeHub checks the supplied recipient against the blacklist before replacing a zero address with the caller.
  Revert for an empty queue, no matured request or a failed transfer.

Both operations preserve the relative order of remaining requests.

### Compounding and Transfers

`restakeReward()` calls `compound` for the caller.
Explicit compounding requires active PoSA and a positive reward after checkpointing.
Clear the reward and redeposit it as stake.

Both `compoundFor` overloads record the supplied `executor` in the event and authorize the immediate caller.
The longer overload can assign up to the full reward as commission.
Deposit the remainder for the account.
For a positive commission, require a nonzero beneficiary and checkpoint it before crediting its stake.
The pool returns the gross reward.
`RestakeManager.restakeReward()` additionally requires the reward to exceed its configured commission.

| Transfer path | Restrictions |
| --- | --- |
| `StakeHub.transferStake(recipient, amount)` | The nonzero `stakeTransferAccount` must be the caller or recipient. The recipient must be outside the blacklist. A registered, unrevoked sender must retain `minValidatorStake` or the call reverts. |
| Pool `stakeTransferor` | Reject senders with a nonzero `StakeHub.getValidatorAddress`, even after revocation. |

Setting either transfer address to zero disables only its own path.
Require distinct nonzero accounts and update the pool.
Checkpoint the sender, compound any sender reward into both `B` and `S`, then checkpoint the recipient.
Before PoSA a positive reward reverts the transfer and zero requires no compounding.
Resolve `type(uint256).max` to the full post-compounding balance.
Move a positive amount up to that balance, preserving the post-compounding `S` and both unbonding queues.
Return the reward compounded, which may differ from the transfer amount.

### Slashing

For an [OIP-26 penalty](oip-26.md), require a nonzero operator and positive request.
Update the pool and checkpoint the operator.
Take stake first, reducing `B` and `S` equally, then consume unclaimed payouts in queue order regardless of maturity.
Remove exhausted requests, preserve the maturity of partial requests and leave `R` intact.

Send positive recoveries to ProtocolReserve as slashed funds.
Return the amount recovered, possibly zero or less than requested.
A subsequent jail failure rolls back the slash even if ValidatorSlash defers the penalty.

## Rationale

Using one index lets the pool distribute rewards without iterating over stakers.
Rounding the allocation up protects fractional rewards that may become payable on a later update.
Matching the stored payout and time on cancellation protects callers when a slash or claim changes queue positions.

## Backwards Compatibility

The [Breakpoint initialization](oip-21.md) supplies a pool address without selecting its implementation.
Use the pool and StakeHub implementations active at the queried block.

At mainnet block 52,350,400, the pool computed `allocated` as `floor(I_new * S / P) - floor(I_old * S / P)`.
Only StakeHub and the router could call `compoundFor`.
Transfers required an explicit amount, with no designated StakeHub transfer account or operator exclusion on the separate pool path.
StakeHub still enforced the minimum stake for unrevoked validators.

## Test Cases

Use `10^18` wei per ONE in the following fixture.
Start after pool activation with no pending rewards and no other stakers.

| Operation | Expected result in ONE |
| --- | --- |
| Alice stakes 80 and Bob stakes 20. Distribute `W = 10`, `T = 1` and `C = 1.5` to Bob. | Allocate 9.5 to stakers. Alice earns 7.6 and Bob earns 1.9. Bob's stake becomes 21.5. |
| Alice withdraws 20. | Queue 21.9. Alice retains 60 staked and 5.7 earned. Total stake is 81.5. |
| Alice cancels before maturity. | Alice has 81.9 staked and 5.7 earned. |
| Alice transfers the maximum to Bob, the designated transfer account. | Compound 5.7 and move 87.6. Bob has 109.1 staked and 1.9 earned. |
| Bob restakes. | His stake and the pool's total stake both equal 111. |

In a separate fixture, withdraw 40 and then 30 from a balance of 100 with no rewards.
Shorten the period before the second request so it matures first.
At its maturity, a slash of 85 takes 30 staked, the first 40 and 15 from the second request.
The account can claim the remaining 15 immediately.

For rounding, distribute 2 wei twice to a single staker with 1.5 ONE and no intervening checkpoint.
Each allocation raises the index by 1 and adds zero dust.
The staker earns 1 wei after the first allocation and 3 wei in total after the second.

## Reference Implementation

The [reference implementations](../assets/oip-57/verification.md#source-revisions) are the ZoneZero pool and system contracts with go-cross v1.5.0.
The [accounting tests](../assets/oip-57/verification.md#additional-accounting-checks) reproduce the examples above.

## Implementation and Activation

OIP-57 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
The [ZoneZero pool](../assets/oip-57/verification.md#deployed-contracts) began rounding up each allocation and accepting `type(uint256).max` for full transfers at block 44,747,824.
StakeHub added its designated transfer account check at block 44,747,849.
[Archived transactions](../assets/oip-57/verification.md#accounting-on-chain) show deposits and delegated restaking before block reward settlement.
At block 48,373,287 the StakeHub transfer path was disabled and the pool had a separate transferor.

At the sampled heights, both networks allowed 100 outstanding requests per account, with a three-hour wait on ZoneZero and 14 days on mainnet.
Activation of the later rules on mainnet remains unverified.
This registration schedules no upgrade.

## Security Considerations

The router can act for accounts and direct withdrawals to a recipient.
The pool trusts authorized callers to enforce their own account permissions, including commission limits.
StakeHub pause and blacklist checks apply at its entry points.
Review separately authorized pool callers when assessing access to a balance.

A request remains exposed to slashing until claimed.
Refresh the queue before submitting a claim or cancellation, especially after a penalty or a change to another request.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
