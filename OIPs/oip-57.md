---
oip: 57
title: Delegation Pool Staking and Reward Accounting
description: How the delegation pool credits native stake, allocates rewards and settles withdrawals, transfers and penalties.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Core
created: 2026-12-17
requires: 21, 25, 26, 56
---

# OIP-57: Delegation Pool Staking and Reward Accounting

## Abstract

This proposal specifies how DelegationPool accounts for native stake, earned rewards and unbonding requests.
It defines the order of reward settlement, compounding, transfers and slashing, including the transition to PoSA block rewards.

## Motivation

A staking account can have funds in three states at the same block.
StakeHub uses the staked balance for validator checks, the pool accrues rewards separately, and a withdrawal creates a claim that can still be slashed.
Clients need to know which amounts earn rewards, when they count toward validator requirements and how much is available to claim.

## Specification

### Account Balances

Use integer wei for every amount.
Read all values at the same block.

| Pool view | Amount |
| --- | --- |
| `balanceOf(account)` | Staked balance `B`, including rewards already restaked and commissions credited as stake. |
| `earned(account)` | Rewards accrued under the stored reward index and still held for the account. |
| `getUnbondingInfo(account)` | Ordered pairs of payout amount and maturity timestamp. |
| `totalStaked()` and `totalSupply()` | The sum `S` of all staked balances. Both exclude unbonding payouts and rewards awaiting compounding. |

StakeHub exposes these values through `getStakedAmount`, `getEarnedReward`, `getUnbondingInfo` and `getTotalStaked`.
Only `B` counts for [registration](oip-55.md#registration), [election power](oip-22.md#activation-and-state-inputs), [unjailing](oip-56.md#jail-and-release) and the [peer stake check](oip-28.md#identity-and-eligibility).

### Callers and Deposits

StakeHub at `0x1002` can call the pool independently of the configured router.
The pool checks its immediate caller.

| Pool entry point | Authorized callers |
| --- | --- |
| `deposit`, `withdraw`, `cancelUnbonding`, `claim`, `compound` | StakeHub or the router |
| Both `compoundFor` overloads | StakeHub, the router or the configured `compounder` |
| `transferStake` | StakeHub or the configured `stakeTransferor`, subject to the sender restriction below |
| `distributeReward` | The configured `rewardDistributor`, initially RewardHub at `0x1003` |
| `slash` | StakeHub only |

StakeHub's user-facing staking calls require an unpaused contract and a caller outside the blacklist.
`stake()` credits the caller and `stakeFor(account)` credits the specified account, which must also be outside the blacklist.
Both require `msg.value >= minStake`.
The pool requires a nonzero account and a positive deposit.
[OIP-55](oip-55.md#registration) specifies the separate registration deposit and resulting minimum balance check.

Update the pool and checkpoint the beneficiary before increasing its balance and `S` by the deposit.
If `S` was zero, repeat the update and checkpoint after the deposit to account for any outstanding rewards from before PoSA.

### Reward Index and Rounding

Let `P = 10^18` and let `I` be the stored `rewardPerStake()`.
For a positive reward `Q` allocated across `S > 0`, use the supply at allocation time.

```text
delta     = floor(Q * P / S)
I         = I + delta
allocated = ceil(delta * S / P)
dust      = Q - allocated
```

Add `dust` to `undistributedRewards`.
The owner may sweep that counter to ProtocolReserve as unpaid rewards, resetting the counter to zero.
A fraction that can contribute to a later account payout must remain in the pool.

For an account with stored reward `R` and last paid index `J`, the earned amount includes the change in the index since the last checkpoint.

```text
earned = R + floor(B * (I - J) / P)
```

Checkpointing sets `R` to `earned` and `J` to `I`.
Checkpoint an account before changing its stake so its new balance earns only subsequent index increments.

### Transition to PoSA

The pool uses its own activation height `A`.
PoSA is active in the pool when `A != 0` and `block.number >= A`.
The owner can set a future height until activation.
This height is separate from the client predicate in [OIP-22](oip-22.md#activation-and-state-inputs).

Initialize `lastRewardBlock` to `startBlock - 1` if the start block is in the future, otherwise to the initialization block.
For a pool update at height `h`, let `L` be the previous `lastRewardBlock`.

1. Return if `h <= L`.
   Use `E = A - 1` when PoSA is active and `E = h` otherwise.
2. If `E <= L`, set `lastRewardBlock = h` and return.
   If there are blocks to settle but `S == 0`, return without advancing `lastRewardBlock`.
3. With positive supply, request `(E - L) * rewardPerBlock` from CrossReserve.
   Skip a zero request and revert on an incomplete withdrawal.
   Advance `lastRewardBlock` to `h` and allocate the amount received through the reward index.

The initial rate is `9.5129376 * 10^18` wei per block.
The owner can set a rate up to `100 * 10^18` wei per block.
A rate change updates the pool before storing the new rate.
Before activation, `previewEarned` includes an estimate for pending blocks when supply is positive.
From activation it returns `earned`, even if the next state update still needs to settle blocks through `A - 1`.

### Block Reward Settlement

Let `W` denote the scheduled reward and `T` the tip passed to the pool under [OIP-25](oip-25.md).
RewardHub supplies `T` as call value and includes it in the pool commission `C`.
RewardHub skips this call when `W + T == 0`.
On entry, the pool settles any outstanding rewards from before activation.

- If PoSA is inactive or `S == 0`, send the tip to ProtocolReserve as unpaid, skip the withdrawal of `W` and return failure.
- Otherwise withdraw `W` from CrossReserve when positive.
  If `W + T == 0` or `C > W + T`, send the available total to ProtocolReserve as unpaid and return failure.
- Allocate `Q = W + T - C` through the index before crediting commission.
  When `C > 0`, checkpoint a nonzero beneficiary at the updated index and deposit `C` as stake.
  If the beneficiary is zero, send the commission to ProtocolReserve as unpaid.
  A zero commission requires no beneficiary checkpoint.
  Return success.

The result is `(pooled, commissionPaid, unpaid, success)`.
On success the first three values sum to `W + T`, with rounding dust included in `pooled`.
[OIP-25](oip-25.md#pool-settlement-in-v2012) covers how RewardHub handles a revert or malformed result.

### Unbonding, Cancellation and Claim

`unstake(x)` calls `withdraw` for the caller.
Require `0 < x <= B` and space for one more request under `maxUnbondingCount`.
For each of `maxUnbondingCount` and `unbondingPeriod`, the pool queries StakeHub first.
It uses the router if StakeHub has no code or the call reverts.
A zero count limit disables the pool's count check.
The v2.0.12 StakeHub initializes the limit to 10 and the period to 14 days.
Its setters require positive values and cap them at 100 requests and 30 days respectively.

Update the pool and checkpoint the account.
Realize all of `R` for a full withdrawal or `floor(R * x / B)` for a partial withdrawal, using the balance before withdrawal.
Subtract the realized reward from `R` and subtract `x` from both `B` and `S`.

- Before pool activation, deposit the realized reward in ProtocolReserve as a forfeiture and queue `x`.
- From activation, queue `x` plus the realized reward.

Store the payout with `unbondTime = block.timestamp + unbondingPeriod`.
Later period changes leave the stored time intact.
Apply the [OIP-56 jail rules](oip-56.md#jail-and-release) to the remaining stake.
If jail reverts, the withdrawal also reverts.

Before maturity, `cancelUnstake(index, expectedAmount, expectedUnbondTime)` requires an exact match at the current index.
Remove that request, preserve the order of the rest and deposit the entire payout back as stake using the deposit checkpoint rules.
Cancellation leaves jail status unchanged.

At or after maturity, `claimUnstake` pays all matured requests in one transfer and preserves the relative order of the others.
StakeHub checks the recipient against the blacklist.
An omitted or zero recipient selects the caller.
Revert if the queue is empty, no request has matured or the transfer fails.

### Compounding and Transfers

`restakeReward()` calls `compound` for the caller.
Explicit compounding requires active PoSA and a positive reward after checkpointing.
Clear the accrued reward and deposit it as stake.
The longer `compoundFor` overload may assign up to the full reward to a commission beneficiary.
Deposit the remainder for the account and checkpoint the beneficiary before crediting any positive commission to its stake.
A positive commission requires a nonzero beneficiary.
The pool returns the full reward before commission.
The smart account path in `RestakeManager.restakeReward()` also requires the reward to exceed its configured commission.

StakeHub permits `transferStake(recipient, amount)` only when its configured `stakeTransferAccount` is nonzero and is either the caller or recipient.
The recipient must be outside the blacklist.
A separate pool `stakeTransferor` cannot transfer from an account for which `StakeHub.getValidatorAddress` returns a nonzero address, even after revocation.

Require distinct, nonzero accounts.
Update the pool, checkpoint the sender, compound any sender reward and checkpoint the recipient.
Before PoSA, a positive reward makes this transfer revert, while a zero reward requires no compounding.
Resolve `type(uint256).max` to the sender's entire balance after compounding.
Move a positive amount up to that balance without changing `S` or moving unbonding requests.
Return the reward compounded, which can differ from the amount transferred.
StakeHub reverts the whole call if a registered, unrevoked sender would fall below `minValidatorStake`.

### Slashing

For an [OIP-26 penalty](oip-26.md), require a nonzero operator and a positive requested amount.
Update the pool and checkpoint the operator.
Take the requested amount first from `B`, reducing `S` by the same amount.
Then consume unclaimed payouts in array order, including matured requests.
Remove exhausted requests and retain the original maturity of any reduced request.
The separate reward balance `R` remains intact.

Send any positive amount recovered to ProtocolReserve as slashed funds.
Return the amount recovered, which can be zero or less than requested.
A subsequent jail failure rolls back the pool changes even when ValidatorSlash records a deferred penalty.

## Rationale

Using one index lets the pool distribute rewards without iterating over stakers.
Rounding the allocation up protects fractional rewards that may become payable on a later update.
Matching the stored payout and time on cancellation protects callers when a slash or claim changes queue positions.

## Backwards Compatibility

The [Breakpoint initialization](oip-21.md) supplies a pool address to the system contracts.
It does not select a DelegationPool implementation.
The pool source at `373dfdd` used a different dust calculation, allowed the router to slash and lacked `cancelUnbonding`, `transferStake` and `compoundFor`.
Use the ABI and accounting rules of the implementation active at the queried block.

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

## Reference Implementation

References to `to-nexus/cross-contracts` are [internal verification sources](../README.md#verification-sources) and require repository access.

- [DelegationPool](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/DelegationPool.sol) and [StakeHub](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol)
- [Delegated restaking and commission checks](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/utils/RestakeManager.sol)
- [RewardHub](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/RewardHub.sol), [CrossReserve](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/CrossReserve.sol) and [ProtocolReserve](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ProtocolReserve.sol)
- [Breakpoint initialization](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go) and [client reward calls](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go)

The [verification record](../assets/oip-57/verification.md) includes release tests and additional accounting examples.

## Implementation and Activation

This Draft describes cross-contracts v2.0.12 alongside the system calls in go-cross v1.5.0.
It schedules no network upgrade.
Verify the pool address, implementation, activation height, reward distributor and reserve permissions at the execution block before applying these rules to a network.

## Security Considerations

The router can act for accounts and direct withdrawals to a recipient.
The pool trusts authorized callers to enforce their own account permissions, including commission limits.
StakeHub pause and blacklist checks apply at its entry points.
Review separately authorized pool callers when assessing access to a balance.

A request remains exposed to slashing until claimed.
Refresh the queue before submitting a claim or cancellation, especially after a penalty or a change to another request.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
