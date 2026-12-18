---
oip: 25
title: PoSA Fee Routing and Reward Distribution
description: How Istanbul PoSA collects fees, funds staking rewards and accounts for failed payments.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 2, 11, 19
---

# OIP-25: PoSA Fee Routing and Reward Distribution

## Abstract

Under Istanbul PoSA, the block producer collects transaction fees and forwards them to RewardHub.
RewardHub sends the base and blob fees to the burn address and passes tips to DelegationPool.
CrossReserve funds the scheduled block reward.

## Motivation

A successful system transaction can leave the operator unpaid.
Indexers need the settlement result and the destination of each payment to reconcile balances.

## Specification

### Execution Fee Collection

Apply these rules when [Istanbul PoSA is active](oip-19.md#implementation-and-activation).
Otherwise use [OIP-11](oip-11.md).
[OIP-2](oip-2.md) determines who pays for a fee-delegated transaction.

Credit the block coinbase with the full effective execution fee and any blob fee.
Sum the tip `T` and total fees `F` over all ordinary transactions, including reverted executions.
Each receipt's `gasUsed` already reflects refunds and, from Prague, the [OIP-30 calldata gas floor](oip-30.md).

```text
T = sum(receipt.gasUsed * effectiveGasTip)
F = sum(receipt.gasUsed * (baseFee + effectiveGasTip)
        + receipt.blobGasUsed * receipt.blobGasPrice)
```

Omit the blob term when absent.
Exclude the entire [OIP-19 system transaction suffix](oip-19.md#expected-calls).
After any slash call, execute `RewardHub.distributeReward(coinbase, T)` at `0x1003` with value `F`.
The call is mandatory even when `F = 0`.
A missing, mismatched or reverting call invalidates the block.

### RewardHub at Breakpoint Installation

The [Breakpoint initializer](oip-21.md#initialization) sets the pool, administrator and reward start height `S`.
It sets `lastDistributedBlock` to `max(S - 1, 0)`.
Only the block coinbase can call `distributeReward`, and the gas price must be zero.
Reject a second distribution at the same height.
Report gaps with `RewardDistributionSkipped`, advance the checkpoint and process only the current block.

Cap the supplied tip at the call value and emit `AnomalousTip` if the cap applies.
Let `t` be the capped tip.
Send any remainder to the burn address (initially `0xdead`) with the call's gas parameter set to 30,000.
If the transfer fails, keep that amount in RewardHub, emit `RewardRetained` for the burn and record zero burned.
Continue settlement in either case.

Use the reward `W` from the latest tier starting at or before this block, or zero before the first tier.
The initial table contains ten tiers.

```text
start(i)  = S + i * 31,536,000
reward(i) = floor(9,512,937,600,000,000,000 / 2^i) wei, 0 <= i <= 9
C         = floor(W * commissionRate / 10,000) + t
```

The last tier continues until the table changes.
The total commission `C` includes the tip.
The commission rate starts at 500 basis points and the administrator can set it up to 5,000.

### Producer Eligibility During Maintenance

Resolve the beneficiary with `StakeHub.validatorToActiveOperator(coinbase)`.
Both original deployments return zero for unknown, jailed, suspended or blacklisted operators.
The mainnet implementation also checks revocation.
A producer can still sign while suspended if it remains in the validator snapshot.

### Pool Settlement at Breakpoint

If `W + t = 0`, skip the pool and record an unsuccessful distribution.
Otherwise call the configured pool's `distributeReward(W, C, beneficiary)` with value `t`.

The pool activates at its own nonzero `posaActivation` height.
With positive stake, it first settles outstanding legacy rewards through the current block or, once active, through the block before activation.
This can draw funds from CrossReserve even when the pool rejects the current PoSA reward.

1. If the pool is inactive or has no stake, forward `t` to ProtocolReserve as unpaid and return failure without drawing `W`.
2. Otherwise withdraw positive `W` from CrossReserve and allocate `W + t - C` to existing stake.
3. Credit `C` as operator stake or, for a zero beneficiary, send it to ProtocolReserve as unpaid.
   Return success in either case.

CrossReserve excludes pending transfers from the available balance and reverts on insufficient funds.
If the pool call reverts, RewardHub keeps `t`, reports it as unpaid and emits `RewardRetained` for a positive tip.
A valid failure return preserves the pool's transfers.
An undecodable return reverts the Breakpoint RewardHub call.

`RewardDistributed` identifies the producer and resolved operator and reports pooled reward, base commission, paid tip, burned amount, unpaid amount and success.
Record both commission and tip as zero when the pool paid no commission.

## Rationale

The producer temporarily holds the fees, while the operator receives stake.
Separate burn and distribution results let indexers account for each amount even when only one payment succeeds.

## Backwards Compatibility

`eth_beneficiary` continues to report the [configured beneficiary](oip-11.md#beneficiary-query) under PoSA.
It does not identify the producer or the operator.
Use the implementations and parameters in effect at the execution block.

### Pool Settlement in v2.0.12

This comparison describes a later contract release outside the Breakpoint rules above.
RewardHub resolves `StakeHub.delegationPool()` and uses `validatorToRewardOperator`.
[Suspension alone](oip-56.md#rewards-and-peer-eligibility) permits payment, while revocation, jail and blacklisting still prevent it.

RewardHub calls `distributeToPool` on itself.
A pool revert or undecodable return rolls back that self-call and leaves the tip in RewardHub.
A valid failure return preserves the transfers described in [OIP-57](oip-57.md#block-reward-settlement).

## Test Cases

| Case | Expected result |
| --- | --- |
| Gas 21,000, base fee 10, tip 2 | Forward 252,000 wei with a tip of 42,000 wei. |
| Add 131,072 blob gas at price 3 | Forward 645,216 wei with the same tip. |
| Empty PoSA block | Execute the zero-value call and apply the current reward tier. |
| First halving | At `S + 31,536,000`, use 4,756,468,800,000,000,000 wei. |
| Duplicate distribution | Revert the second call in the same block. |
| Failed burn and successful pool payment | Retain the burn amount and record the commission and tip as paid. |
| Insufficient CrossReserve balance | Catch the withdrawal revert, retain the tip and record failure. |
| Suspended producer, funded active pool | Allocate the pooled reward and send commission and tip to ProtocolReserve. |

## Reference Implementation

The reference client is [go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).
The [verification record](../assets/oip-25/verification.md) identifies the installed contracts, implementation reviews and reproducible tests.

## Implementation and Activation

OIP-25 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archive checks](../assets/oip-25/verification.md#archive-checks) confirmed three distinct heights on each network.

| Network | First reward tier (`S`) | First PoSA distribution call | Pool activation |
| --- | ---: | ---: | ---: |
| ONEchain mainnet | 30,748,187 | 34,808,968 | 34,808,987 |
| ZoneZero | 26,182,221 | 29,365,582 | 29,365,583 |

The first tier predates RewardHub installation on both networks.
Both networks used the same pool implementation and began paying PoSA rewards at their respective pool activation heights.
Later upgrades, including deployment of v2.0.12, and the exact client binaries remain unverified.
Registration schedules no new activation.

## Security Considerations

An unpaid amount may already be in ProtocolReserve.
Reconcile retention events and balance changes before treating any amount as available in RewardHub.
A transfer to the configured burn address credits its balance and does not by itself establish a change in total supply.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
