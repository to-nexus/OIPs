---
oip: 30
title: Calldata Gas Floor
description: Prague calldata token accounting, minimum charged gas, and fee-delegation settlement.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 2, 9
---

# OIP-30: Calldata Gas Floor

## Abstract

From Prague, calldata sets a lower bound on both the gas limit and the gas charged after refunds.
The same floor applies when a separate account pays for execution.

## Motivation

A transaction can carry substantial data while doing little work in the EVM.
A wallet must reserve enough gas for execution, and a sponsor must account for the minimum charge even when execution earns a refund.

## Specification

### Gas Limit

Apply [EIP-7623](https://eips.ethereum.org/EIPS/eip-7623) to ordinary transactions when Prague is active in the executing block.
Count the zero bytes `z` and nonzero bytes `nz` in the transaction input, including initcode for contract creation.
For [OIP-2](oip-2.md) transactions, count only the inner transaction's input.

```text
tokens = z + 4 * nz
floorGas = 21000 + 10 * tokens
minimumGasLimit = max(intrinsicGas, floorGas)
```

Clients MUST reject a transaction if the calculation overflows or its gas limit is below `minimumGasLimit`.
The intrinsic calculation retains the applicable creation, initcode, access list and [authorization costs](oip-29.md#execution-and-gas).
The floor adds no upfront deduction from the gas available to the EVM.

The public pool evaluates the floor at its current head.
Block execution MUST check it independently under the block's own rules.
[OIP-19](oip-19.md) system transactions bypass both calculations.

### Settlement

Let `used` include intrinsic gas and execution gas before refunds.
Apply the [EIP-3529](https://eips.ethereum.org/EIPS/eip-3529) refund cap before enforcing the floor.

```text
refund = min(refundCounter, used // 5)
charged = max(used - refund, floorGas)
unused = gasLimit - charged
```

Clients MUST use `charged` for receipt gas, cumulative block gas and execution fee credits.
Return `unused` gas to the block gas pool and credit `unused * effectiveGasPrice` to the gas buyer.
Under OIP-2 the fee payer buys gas and receives the refund, while the sender remains responsible for the transferred value.

[OIP-9](oip-9.md) governs the base fee and block gas limit.
[OIP-11](oip-11.md) governs fee collection when PoSA is inactive and [OIP-25](oip-25.md) when it is active.

## Rationale

Checking the limit before execution ensures the transaction can pay the floor.
Applying the floor after refunds preserves the minimum charge without reducing the gas available for execution.

## Backwards Compatibility

Before Prague, ordinary intrinsic gas and refund rules apply without this floor.
A previously valid transaction can require a higher gas limit even if the destination has no code.

## Test Cases

| Prague input | Intrinsic gas | Floor | Charged gas |
| --- | ---: | ---: | ---: |
| Empty call to an account without code | 21,000 | 21,000 | 21,000 |
| 100 zero bytes, no code | 21,400 | 22,000 | 22,000 |
| 50 zero and 50 nonzero bytes, no code | 22,000 | 23,500 | 23,500 |
| 100 nonzero bytes, no code | 22,600 | 25,000 | 25,000 |
| 100 nonzero bytes, clear a cold nonzero slot with `PUSH0 PUSH0 SSTORE` | 22,600 | 25,000 | 25,000 |
| Creation with one `STOP` byte | 53,006 | 21,010 | 53,006 |

The storage clear uses 27,604 gas including intrinsic gas, then earns a 4,800 gas refund.
The floor raises the charge from 22,804 to 25,000.
With a 100,000 gas limit the buyer receives the value of 75,000 gas back.

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L772-L801) checks both minimums and [settles gas](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L1144-L1189) after execution.
The [verification record](../assets/oip-30/verification.md) includes signed block imports, archive probes and reproduction steps.

## Implementation and Activation

OIP-30 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archive simulations](../assets/oip-30/verification.md#archive-checks) reproduced the change at mainnet block 34,808,967 and ZoneZero block 29,365,581, matching the configured Prague timestamps.
The sampled ordinary transactions at the boundary used more gas than their floors.
The deployed binaries and minimum compatible releases remain unverified.
Registration schedules no new activation.

## Security Considerations

Gas estimates must cover peak execution needs.
Using the final charge as the gas limit can cause an out-of-gas failure before a refund is earned.
Sponsorship quotes MUST account for the floor and the identity of the gas buyer.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
