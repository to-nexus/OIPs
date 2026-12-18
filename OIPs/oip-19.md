---
oip: 19
title: Deterministic Istanbul System Transactions
description: Identification, ordering, execution, receipts, and omission rules for signed consensus system transactions.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-28
---

# OIP-19: Deterministic Istanbul System Transactions

## Abstract

This proposal specifies the signed transactions used by Istanbul consensus to initialize contracts, distribute rewards, update councils, and apply penalties.
These transactions form a deterministic suffix of a block and use a dedicated execution path.

## Motivation

A zero gas price is insufficient to identify a consensus operation.
Clients must reconstruct the expected calls and distinguish mandatory operations from calls whose failure can be tolerated.

## Specification

### Classification

A system transaction is a legacy transaction with a non-null destination in `0x1001` through `0x1004`, zero gas price, and a recovered sender equal to the block coinbase.
The reference engine uses its local signer as a fallback while constructing a block whose coinbase is not yet set.
Published-block checks MUST use the authenticated block author.
All ordinary transactions MUST precede the system transaction suffix.
Finalization MUST independently reconstruct each expected call.

An [OIP-58 suspension request](oip-58.md#inclusion-and-retry) with dynamic fees remains an ordinary transaction even if the producer signs it.
A system transaction can consume the same nonce first.

### Expected Calls

Apply the following operations in order, skipping those whose conditions are false.
Use the contract registry and call inputs applicable to the network and block being processed.

| Order | Operation | Condition |
| --- | --- | --- |
| 1 | Initialize contracts in registry order | The fork upgrade specifies initialization calls. |
| 2 | [Report missed proposers](oip-26.md#client-target-selection) at `0x1004` | PoSA is active and the target set is nonempty. |
| 3 | [Distribute rewards](oip-25.md#execution-fee-collection) at `0x1003` | Every PoSA block, including blocks without ordinary transactions. |
| 4 | [Reduce offline counts](oip-26.md#mitigation-and-failure) at `0x1004` | Both blocks use PoSA, the council period changes and the parent query returns a nonempty list. |
| 5 | Update the council at `0x1001` | Both parent and child use PoSA and the council period changes. |

For each call, construct a legacy transaction with the author's current state nonce, the expected destination, value and calldata, gas price `0` and gas limit `2^63 - 1`.
On import, compare its chain-aware signing hash with that of the next classified transaction.
Consume that transaction only on a match.
Any unconsumed transaction at the end of finalization invalidates the block.

### Execution and Receipts

Execute the expected call directly through the EVM, without intrinsic gas, the [OIP-30](oip-30.md) calldata floor or gas purchase.
Value transfer still requires the sender's balance.
Warm the destination and, from Cancun, prepare the transaction access state using the active rules and precompiles.

On success, increment the sender nonce once and add the gas consumed by the call to cumulative block gas.
Compute consumption as the call limit minus remaining gas, without a refund or calldata floor.
Append a success receipt with the resulting cumulative gas, logs and bloom.
Total gas used by ordinary and system transactions MUST equal the header's `gasUsed` and MUST NOT exceed `gasLimit`.

Historical reconstruction and tracing re-execute validated system transactions through the same EVM path.
A replay of one call reports its own gas usage without reconstructing the block's cumulative gas.

### Failure and Omission

Initialization, reward distribution and council updates are mandatory when their conditions hold.
An absent, mismatched or reverting mandatory call invalidates the block.
Assembly MUST abort if a mandatory call fails.

A producer can omit a failed slash or mitigation call without consuming a nonce, charging gas or appending a receipt.
Before BreakpointBravo, import permits omission even if the call would succeed.
From BreakpointBravo, [OIP-36](oip-36.md) permits omission only if the expected call would fail.

When an optional call is omitted, leave the next transaction available for the following operation.
A matching optional transaction that reverts produces no receipt.
Such a block is invalid because every transaction in the body MUST have a receipt.

These rules do not apply to unsigned EVM system calls such as the history-storage update.

## Rationale

Reconstructing the expected call prevents a block author from using the privileged classification for arbitrary protocol state changes.
Separating mandatory from optional calls lets penalty bookkeeping fail without stopping block production.

## Backwards Compatibility

These rules retain the existing legacy transaction encoding.
Ordinary zero-price transactions do not gain privileged execution merely by targeting a system address.
The ordinary transaction gas cap in [OIP-38](oip-38.md) does not govern this dedicated execution path.
Historical replay must use the original initialization calldata.
At the ZoneZero Breakpoint boundary, the ValidatorSet and ValidatorSlash calls [differed from the v1.5.0 registry](../assets/oip-19/verification.md#historical-initializers).

## Test Cases

| Case | Expected result |
| --- | --- |
| Ordinary transaction after a classified system transaction | Reject. |
| Expected call with changed nonce, value, or calldata | Reject the block, for mandatory and optional calls alike. |
| Successful system call | Increment nonce once and include actual call gas and logs in the receipt. |
| Reverting mandatory call | Reject the block. |
| Missing optional call before BreakpointBravo | Continue with the next expected call. |
| Missing optional call from BreakpointBravo | Reject if the expected call would succeed. |
| Included optional call reverts | Reject the block. The transaction has no receipt. |
| Unknown or duplicated suffix transaction | Reject leftover system transactions. |
| Ordinary and system gas together exceed the block limit | Abort assembly or reject the block. |
| Replay and trace the same accepted block | Reproduce the final state root on replay and the per-call gas in the trace. |

## Reference Implementation

The reference client is [go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).
The [verification record](../assets/oip-19/verification.md) links the execution paths, [reproducible tests](../assets/oip-19/verification.md#reproducing-the-tests) and their limits.

## Implementation and Activation

OIP-19 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
With PoSA configured, the Breakpoint initializers run on the first block crossing the fork boundary.
The [PoSA predicate](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L810-L818) requires a non-genesis block, active Breakpoint rules and a timestamp at least one second after the configured Breakpoint time.

[Archive checks](../assets/oip-19/verification.md#archive-rpc-checks) on 2026-12-17 found the four initialization transactions in ONEchain mainnet block 34,808,967 and ZoneZero block 29,365,581.
On each network the next block included reward distribution.
The deployed binaries and minimum compatible releases remain unverified.
Registration schedules no new activation.

## Security Considerations

Incorrect classification can bypass fees and normal transaction checks.
Inconsistent nonce handling, gas accounting, or replay semantics can change the state root.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
