---
oip: 36
title: Optional System Call Omission Check
description: Rejection of blocks that omit a slash or mitigation system call that would succeed, from BreakpointBravo.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Core
created: 2026-10-29
requires: 19, 26
---

# OIP-36: Optional System Call Omission Check

## Abstract

From BreakpointBravo, a block can omit an expected optional slash or mitigation system transaction only if that call would fail.
Clients decide this by executing the expected call on trial state that is then reverted.

## Motivation

[OIP-19](oip-19.md) allows a block to omit slash and mitigation calls so that a failed call cannot halt processing.
BreakpointBravo keeps that tolerance for failures while making successful calls mandatory.

## Specification

### Activation

This rule applies to a block when London is active, `breakpointBravoTime` is configured, and the block timestamp is at least that value.
It does not apply to earlier blocks.

### Omission Rule

Apply this rule to the offline penalty and mitigation calls in [OIP-26](oip-26.md).
For penalties, filter missed proposers using the [OIP-53](oip-53.md) certificates first.
An empty target set requires neither a slash call nor a trial.

If the next system transaction is absent or mismatched, the client MUST try the expected optional call against current state and revert every trial change.
Reject the block if the trial succeeds.
On failure, skip the expected call without consuming a mismatched transaction.
A batch that catches a [penalty failure](oip-26.md#penalties-and-recovery) and returns successfully still requires a transaction.

The trial MUST NOT change accepted state, logs, receipts, nonces, cumulative gas or transaction order.
OIP-19 still governs mandatory calls, matching and leftover transactions.

## Rationale

A trial against the same state gives every client the same answer without adding data to the block.

## Backwards Compatibility

Blocks before activation keep the omission rule of OIP-19.
From activation, a block that omits an optional call that would succeed becomes invalid.

## Test Cases

| Case | Expected result |
| --- | --- |
| All missed proposers signed within the OIP-53 window | No slash call or omission trial is required. |
| Missing optional call that succeeds in the trial | Reject the block. |
| Missing optional call that reverts in the trial | Permit omission. |
| Trial changes storage, logs, or nonce before completing | Leave none of those changes in the accepted result. |
| Optional call with changed calldata, trial succeeds | Reject the block. |
| Same missing call one block before activation | Permit omission under OIP-19. |

## Reference Implementation

The reference client is [go-cross v1.5.0 at 496548228](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).

- [Optional system call and trial execution](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go).
- [Existing omission cases](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus_test.go).

See the [verification record](../assets/oip-36/verification.md) for tested cases and limits.

## Implementation and Activation

The check follows `IsBreakpointBravo`, independently of the ordinary transaction checks.
[OIP-37](oip-37.md) lists the configured timestamps.
The [ZoneZero replay](../assets/oip-26/verification.md#historical-replay) included successful mitigation after Bravo.
No sampled block tested omission of a required call.
Mainnet activation remains unverified.

The following checks remain before advancing beyond Draft.

- Run omission, mismatch, revert, and trial-rollback cases on both sides of the activation boundary.
- Verify that import, block assembly, and replay reach the same decision for identical blocks.

## Security Considerations

Running the trial at a different point in block execution can split consensus.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
