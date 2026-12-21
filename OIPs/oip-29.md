---
oip: 29
title: EOA Code Delegation Transactions
description: EIP-7702 transaction authorization, delegated execution, and ONEchain sponsorship boundaries.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
---

# OIP-29: EOA Code Delegation Transactions

## Abstract

From Prague, a type `0x04` transaction can install, replace or clear an externally owned account's code delegation.
The transaction sender pays for execution.
Each authority signs its own delegation.

## Motivation

The sender can submit an authorization on behalf of another account.
A wallet needs to distinguish the permission granted by that account from the call the sender chooses to execute.
It also needs to report a delegation that survives a failed call.

## Specification

### Transaction and Authorization

ONEchain adopts [EIP-7702](https://eips.ethereum.org/EIPS/eip-7702) for transaction encoding, signing, execution and gas accounting.
A set-code transaction MUST have a destination and a nonempty authorization list.
A network with Breakpoint MUST activate Prague no later than Breakpoint.

Each tuple contains `[chainId, target, nonce, yParity, r, s]`.
The authority signs `keccak256(0x05 || rlp([chainId, target, nonce]))`.
The outer transaction signature covers the ordered list and the call.

Increment the sender nonce before processing the tuples in order.
For each tuple, apply the following checks and skip the tuple on failure.

1. Require chain ID zero or the current chain ID and a nonce below `2^64 - 1`.
2. Recover the authority from the signature and add its address to the warm access set.
3. Require empty code or an existing delegation indicator at the authority and a matching account nonce.

Each accepted tuple increments the authority nonce.
A nonzero target installs the 23-byte indicator `0xef0100 || target` at the authority.
The zero address clears the code.
Later tuples see the updated nonce and code.

### Execution and Gas

Apply authorizations before calling the destination.
If the destination is then delegated, add its target to the warm access set.
An execution failure reverts the call's state changes and preserves the accepted authorizations, including their nonce increments.
A successful receipt alone does not establish which tuples were accepted.

For a call to a delegated account, resolve one indicator and execute the target code in the account's context.
Storage belongs to the account.
The `EXTCODE*` instructions inspect its indicator, while `CODESIZE` measures the executing code.
An account with a delegation indicator can still originate transactions.

Intrinsic gas includes 25,000 gas for every tuple, even if skipped.
Each accepted tuple for an existing authority adds 12,500 gas to the refund counter.
The refund cap and [OIP-30 calldata gas floor](oip-30.md) determine the final charge.

### ONEchain Sponsorship and Pool Policy

[OIP-2](oip-2.md) wraps a type `0x02` transaction in type `0x07`.
Neither that wrapper nor [OIP-16 GasAbs](oip-16.md) provides a fee-payer signature for type `0x04`.
[ORC-63](../ORCs/orc-63.md#delegation-and-submission) describes how a bundler carries a OneAccount7702 authorization.

The reference pool rejects set-code transactions before Prague.
It limits a delegated sender or an account with a pending authorization to one executable transaction at a time.
It permits a qualifying replacement at the same nonce and rejects nonce gaps.
These limits apply to the sender independently of fee-payer budget checks.

## Rationale

Separate signatures let a sender pay for delegation while each authority controls its target and nonce.
Checking the resulting account state lets a wallet distinguish authorization effects from call effects.

## Backwards Compatibility

Existing transaction encodings are unchanged.
The Breakpoint signer can recover a type `0x04` sender independently of the Prague predicate.
Pool admission, execution checks and code resolution in the reference release require Prague.

## Test Cases

| Case | Expected result |
| --- | --- |
| Missing destination or empty list | Reject the transaction. |
| Wrong chain, stale nonce, invalid signature or ordinary contract code | Skip the tuple and continue. |
| Sender at nonce 4 authorizes itself in the same transaction | Accept authority nonce 5 and leave account nonce 6. |
| Two valid updates followed by a stale tuple | Keep the second update and both nonce increments. |
| Target contains another indicator | Stop after the first lookup. |
| Delegated call writes storage then reverts | Preserve the delegation and restore the prior storage value. |
| Valid tuple targeting zero | Clear the code and increment the authority nonce. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L1193-L1318) validates and applies authorizations.
The [verification record](../assets/oip-29/verification.md) covers signed block imports, pool replacement, RPC construction and gas estimation.

## Implementation and Activation

OIP-29 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archive simulations](../assets/oip-29/verification.md#archive-checks) reproduced delegated execution starting at mainnet block 34,808,967 and ZoneZero block 29,365,581.
The timestamps of these blocks match the [Prague and Breakpoint presets](oip-34.md#reference-source-presets).
The first mined set-code transactions and deployed client versions remain unverified.
Registration schedules no new activation.

## Security Considerations

A delegation lets the target code act on the authority's storage and balance.
An authorization with chain ID zero can be used on other chains where the nonce matches.
The signed tuple does not bind the outer sender or initialization calldata.
Wallets should authenticate initialization and check the resulting code and nonce even after a failed receipt.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
