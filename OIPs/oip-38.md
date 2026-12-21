---
oip: 38
title: Transaction Gas Limit Cap
description: Osaka limits each ordinary transaction to 16,777,216 gas while preserving the separate execution rules for system transactions.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 19
---

# OIP-38: Transaction Gas Limit Cap

## Abstract

Under Osaka, an ordinary transaction that declares more than `2^24` gas invalidates its block.
The cap applies even if execution would consume less gas.

## Motivation

The block gas limit alone allows a single transaction to reserve the entire block budget.
ONEchain also needs to preserve the call allowance used for validator rewards and penalties.

## Specification

### Ordinary Transaction Rule

The [EIP-7825](https://eips.ethereum.org/EIPS/eip-7825) cap applies while Osaka is active and Amsterdam is inactive.
Osaka requires London and a block timestamp at or above the configured `osakaTime`.

Block processors MUST reject any ordinary transaction whose declared gas limit exceeds `16,777,216`, regardless of pool admission.
The limit is inclusive and applies to legacy, access-list, dynamic-fee, blob, set-code and fee-delegated transactions.
For type `0x07`, check the sender transaction's gas limit.
For type `0x03`, account for blob gas separately.
Intrinsic gas, the [calldata floor](oip-30.md), available block gas and balance checks still apply.

### Separate Execution Paths

[OIP-19](oip-19.md#classification) system transactions execute during finalization with a call allowance of `2^63 - 1`.
The client MUST validate the signer and expected transaction contents and count actual gas used toward the block limit.
A zero gas price alone grants no exemption.
Unsigned protocol calls such as history storage have no ordinary transaction gas limit to check.

### Pool, Assembly and RPC Behavior

The reference pool checks the current head and removes over-limit transactions when the head crosses into Osaka.
The miner filters pending transactions using the candidate block's timestamp, so the first Osaka block already observes the cap.
The [Istanbul pool restriction](oip-10.md#public-transaction-admission) on blob transactions applies independently.

`eth_estimateGas` limits its search to the cap under Osaka.
`eth_call` skips the transaction gas limit check but remains subject to RPC limits.
A successful call does not establish transaction validity.

## Rationale

Checking the declared limit lets a client reject an oversized transaction before execution.
Applying the same check to the system suffix would invalidate required reward transactions.

## Backwards Compatibility

Pre-Osaka historical transactions retain their prior rules.
After activation, callers declaring more than the cap must reduce the declared limit or split execution where possible.

## Test Cases

| Case | Expected result |
| --- | --- |
| Ordinary transaction declaring 16,777,215 or 16,777,216 gas | Pass the cap check on both sides of activation. |
| Ordinary transaction declaring 16,777,217 gas in a larger block | Pass the cap check before Osaka. Reject at activation, including on direct import. |
| Over-limit transaction pending at the last pre-Osaka head | Exclude it from the first Osaka block and remove it when the pool resets. |
| Expected reward signed by the block author | Execute with the system allowance and charge actual gas. |
| Same destination and allowance with a different sender | Apply the ordinary cap. |
| Call requiring 16,777,217 gas | With sufficient RPC gas, simulation can succeed while estimation fails. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L639-L647) enforces the cap during the ordinary state transition.
The [verification record](../assets/oip-38/verification.md) covers all six transaction types, system calls and RPC behavior.

## Implementation and Activation

OIP-38 records existing ZoneZero behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archive checks](../assets/oip-38/verification.md#archive-checks) found the estimation cap starting at ZoneZero block 44,834,406 (timestamp `1794286800`).
The block included a reward transaction with the system allowance.

The [Osaka preset](oip-39.md#activation) for ONEchain mainnet sets `osakaTime` to `1797919200`.
Mainnet activation and deployed client versions remain unverified.
Registration schedules no activation.

## Security Considerations

Applying the cap only at the public pool leaves an import gap.
Broadening the system exception beyond verified consensus calls can bypass the intended resource bound.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
