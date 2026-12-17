---
oip: 25
title: PoSA Fee Routing and Reward Distribution
description: PoSA fee collection, RewardHub settlement, reserve-funded rewards, and retained-payment behavior.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Core
created: 2026-10-29
requires: 2, 11, 19
---

# OIP-25: PoSA Fee Routing and Reward Distribution

## Abstract

Under PoSA, the block producer collects fees and settles them through RewardHub and DelegationPool.
[OIP-11](oip-11.md) continues to govern earlier blocks.

## Motivation

The execution beneficiary alone cannot tell indexers how much went to the burn address, reserve, operator or stakers.
They also need the outcome of finalization.

## Specification

### Execution Fee Collection

Under PoSA, the execution beneficiary is the block coinbase.
OIP-11's `eth_beneficiary` still reports the configured beneficiary.
Credit the full effective execution gas price, including base fee, and any blob fee to that account during transaction execution.
[OIP-2](oip-2.md) determines whether sender or payer funds a fee-delegated transaction.

Compute the tip `T` and total fees `F` from ordinary transaction receipts.

```text
T = sum(receipt.gasUsed * effectiveGasTip)
F = sum(receipt.gasUsed * (baseFee + effectiveGasTip)
        + receipt.blobGasUsed * receipt.blobGasPrice)
```

Omit the blob term when absent.
Do not include the system-transaction suffix in either sum.
After the optional slash call, execute `RewardHub.distributeReward(coinbase, T)` with value `F` through [OIP-19](oip-19.md).
This call is mandatory even for zero fees and aborts finalization on failure.

### RewardHub at Breakpoint Installation

The fork registry identifies RewardHub source revision `373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6`.
RewardHub accepts one distribution per block and checkpoints its height.
Cap the tip at `msg.value` and emit an anomaly event if the cap applies.
Transfer the remainder, including blob fees, to the configured burn address with a 30,000-gas stipend.
A failed transfer leaves the funds in RewardHub and emits a retention event.

Use the latest reward tier whose start height has passed or equals the current height.
Before the first tier, `R = 0`.
The initial schedule starts at `9.5129376 * 10^18` wei per block and halves every 31,536,000 blocks across ten tiers.
Base commission is `floor(R * commissionRate / 10000)`.
The rate starts at 500 and the administrator can set it up to 5000.

If `R + tip = 0`, record failure without calling the pool.
Otherwise pass `R`, base commission plus tip and the beneficiary to the configured pool, sending the tip as value.
The pool draws `R` from the reserve.
RewardHub records the pooled, commission, fee, burned, unpaid and success results.

| Pool outcome | Effect at Breakpoint |
| --- | --- |
| Revert | RewardHub catches the revert and retains the tip. |
| Failure without a revert | The transfer stands. An inactive or empty pool credits the tip to the reserve. |
| Successful settlement | The beneficiary receives the commission and tip, or the reserve receives them for a zero beneficiary. |

### Producer Eligibility During Maintenance

A suspended producer can still sign while in the [OIP-56 snapshot](oip-56.md#rewards-and-peer-eligibility).
The installed StakeHub determines who receives the commission and tip.

| Version | Lookup | Suspended producer with no other restriction |
| --- | --- | --- |
| Breakpoint | `validatorToActiveOperator` | Returns zero. The reserve receives both amounts. |
| cross-contracts v2.0.12 | `validatorToRewardOperator` | Returns the operator. Successful settlement credits both amounts to its stake despite zero election power. |

Both lookups return zero for unknown, revoked, jailed or blacklisted operators.

### Pool Settlement in v2.0.12

RewardHub resolves `StakeHub.delegationPool()` and forwards the tip through a self-call to `distributeToPool`.
[OIP-57](oip-57.md#block-reward-settlement) allocates the remaining reward using stake balances before the commission deposit.

A revert or undecodable response rolls back the self-call and leaves the tip in RewardHub.
A valid `success = false` leaves the transfer intact.
An inactive or empty pool sends the tip to ProtocolReserve without drawing `R`.

## Rationale

The burn transfer can fail independently of fee collection.
Tracking each settlement outcome lets indexers distinguish attempted payments from amounts actually received.

## Backwards Compatibility

OIP-11 rules for rewards and empty blocks apply only outside PoSA.
Use proxy implementations and parameters at the execution block.
The initial schedule alone cannot establish current rates or supply.

## Test Cases

| Case | Expected result |
| --- | --- |
| Gas 21000, base fee 10, tip 2, no blobs | Collect F=252000 and pass T=42000 to RewardHub. |
| Blob fee present | Add it to F, not T. |
| Zero-fee PoSA block | Still execute the reward distribution call. |
| Second distribution in the same block | Reject at RewardHub. |
| Burn-address call fails | Retain that amount and record retention. |
| Pool call reverts | Retain the tip and record the unsuccessful settlement without inventing a refund. |
| Proposer's validator is jailed | Pass a zero operator; the referenced pool sends commission and tip to the reserve. |
| Suspended producer with no other restriction, successful settlement | The Breakpoint lookup returns zero. With v2.0.12 the operator receives the commission and tip as stake. |
| Undecodable pool response in v2.0.12 | Roll back the pool call and retain the tip in RewardHub. |
| Reward tier boundary | Use the entry active at the current block height. |

## Reference Implementation

References to `to-nexus/cross-contracts` are [internal verification sources](../README.md#verification-sources) and require access to the cited repositories.

The reference client is [go-cross at revision 4c0838f](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156).

- [Execution beneficiary and fee credits](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/state_transition.go).
- [Fee sums and mandatory system call](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/consensus.go).
- [Beneficiary query](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/internal/ethapi/api.go).
- [Installation revision](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/contracts/upgrade.go).
- [Existing distribution tests](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/consensus_test.go).
- [Referenced RewardHub source](https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/src/RewardHub.sol).

See the [verification record](../assets/oip-25/verification.md) for tested cases and limits.

## Implementation and Activation

PoSA selects coinbase collection and the RewardHub call.
Read the reward schedule, administrator, pool, burn address and commission from historical configuration and state.
Live pool and reserve versions remain unverified.

This Draft schedules no activation.
Deployed versions and activation history remain unverified.

The following checks remain before advancing beyond Draft.

- Match the embedded RewardHub bytecode to the cited build and pin pool/reserve implementations and their funding rules.
- Run balance-conservation, retained-payment, fee-delegation, and historical reward-tier integration tests.

## Security Considerations

Confusing proposer, payer, operator, pool, and reserve can double-count fees or misassign funds.
Failed contract payments can leave retained balances; source-level distribution success does not establish that every downstream reward was paid.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
