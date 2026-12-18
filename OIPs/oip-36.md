---
oip: 36
title: Optional System Call Omission Check
description: From BreakpointBravo, an expected slash or mitigation transaction may be omitted only if the call would fail.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 19, 26
---

# OIP-36: Optional System Call Omission Check

## Abstract

From BreakpointBravo, validators must reject a block that omits a slash or mitigation call that would succeed.
They determine the outcome by executing the expected call at its place in finalization and discarding the result.

## Motivation

[OIP-19](oip-19.md#failure-and-omission) lets block production continue when a penalty call fails.
Before BreakpointBravo, a producer could also skip a successful call.
The omission check preserves failure handling while requiring producers to include successful calls.

## Specification

### Activation

Apply the check when London is active, `breakpointBravoTime` is set and the block timestamp is at least that value.
Only expected PoSA calls to ValidatorSlash at `0x1004` qualify.

### Expected Calls

| Operation | Condition | Execution point |
| --- | --- | --- |
| `slashOffline` | [OIP-26 target selection](oip-26.md#client-target-selection) leaves at least one address after filtering recent signers. | After any initializers and before reward distribution. |
| `mitigate` | The parent and child use PoSA, the council period changes and the [parent-state query](oip-26.md#mitigation-and-failure) returns a nonempty list. | After reward distribution and before the council update. |

If the condition is false, skip the operation without a trial.
The parent query determines whether mitigation is due.
The call itself uses the current block's execution state.

### Omission Rule

Reconstruct the expected transaction and compare its signing hash with the next system transaction under [OIP-19](oip-19.md#expected-calls).
On a match, consume and execute the transaction normally.
A matching transaction that reverts produces no receipt and invalidates the block.

If the next transaction is missing or mismatched, leave the queue unchanged and perform the following steps.

1. Snapshot the current state at the operation's execution point.
2. Run the expected call with the block author as sender, the reconstructed calldata, zero value, zero gas price and a gas limit of `2^63 - 1`.
   Use the block's EVM context and [system call execution rules](oip-19.md#execution-and-receipts).
3. Revert the snapshot on both success and failure.
   The trial MUST NOT change committed state, nonces, logs, receipts, cumulative gas or transaction order.
4. If the outer EVM call succeeds, reject the block.
   Otherwise continue with the next expected operation.

A batch that catches a penalty failure and returns successfully still requires a transaction.
A permitted omission leaves all subsequent matching and receipt checks in force.

## Rationale

Executing the expected call at its original position accounts for earlier state changes and preserves the existing transaction format.
A parent-state simulation alone can give a different result.

## Backwards Compatibility

Before activation, an absent or mismatched optional transaction skips the operation without a trial.
The same omission can invalidate a block from activation onward.
Mandatory calls retain the OIP-19 rules.

## Test Cases

| Case | Expected result |
| --- | --- |
| Every missed proposer signed recently | Skip the slash call and trial. |
| Omit a successful call just before activation | Continue with the next operation. |
| Omit the same call at activation or change its calldata | Reject the block. |
| Expected call reverts with a different transaction pending | Permit omission and leave the pending transaction for the next operation. |
| Trial writes storage, creates an account and emits a log | Discard all three effects on either outcome. |
| Include a matching call that reverts | Reject the block for the missing receipt. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L1630-L1662) checks omissions during import.
The [verification record](../assets/oip-36/verification.md) includes boundary tests and replay instructions.

## Implementation and Activation

OIP-36 records existing ZoneZero behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
ZoneZero reached BreakpointBravo at block 44,834,406 (timestamp `1794286800`).
In [historical replay](../assets/oip-36/verification.md#historical-replay), the reference client accepted three later blocks with successful mitigation and rejected local copies that omitted it.

The mainnet preset sets `breakpointBravoTime` to `1797919200`.
Mainnet activation and deployed binaries remain unverified.
Operators and implementers must coordinate the fork time with the other BreakpointBravo rules.

## Security Considerations

Using a different call order, sender or gas limit can change the trial outcome and split consensus.
A local signing failure gives no evidence that the EVM call would fail.
Producers must ensure the assembled block satisfies the same omission rule as an imported block.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
