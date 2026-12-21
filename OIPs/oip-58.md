---
oip: 58
title: Istanbul Validator Suspension RPC
description: An administrative RPC sets or clears validator maintenance by signing a StakeHub transaction with the local node key.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Interface
created: 2026-12-17
requires: 14, 19, 55, 56
---

# OIP-58: Istanbul Validator Suspension RPC

## Abstract

`admin_suspendIstanbulValidator` sets, changes or clears a validator's maintenance window.
The node signs a StakeHub transaction with its local key and returns the hash once the transaction succeeds on the canonical chain.

## Motivation

Operators can request maintenance without bringing the staking key onto the validator node.
The node key also signs system transactions, so the RPC must distinguish a nonce conflict from a completed request.

## Specification

### Method

```text
admin_suspendIstanbulValidator(endTime) -> transactionHash
```

Callers MUST supply one positional argument, an unsigned JSON integer in Unix seconds from `0` through `2^64 - 1`.
Missing or extra arguments, strings, fractions and out-of-range values return `-32602`.
[Older clients](#backwards-compatibility) can interpret `null` as a request to clear maintenance.

This request sets a deadline if executed before `2000000000`.

```json
{"jsonrpc":"2.0","id":1,"method":"admin_suspendIstanbulValidator","params":[2000000000]}
```

To clear maintenance, pass zero.

```json
{"jsonrpc":"2.0","id":2,"method":"admin_suspendIstanbulValidator","params":[0]}
```

On success, return the hash of the included transaction as a `0x`-prefixed 32-byte hexadecimal string.
On failure, return a JSON-RPC error without a `result` field.
An error after submission may include the transaction hash in `error.message`.
The caller supplies no validator address, private key, transaction nonce or fee fields.

### Transaction Construction

Read the current chain state and fail before signing if there is no code at the StakeHub proxy.
Derive the sender from the local secp256k1 node key described in [OIP-55](oip-55.md).
The address must be the operator's current validator address and must be able to pay the transaction fees.

| Field | Value |
| --- | --- |
| Destination | `0x0000000000000000000000000000000000001002` |
| Value | Zero |
| Input | `0x2649fef2` followed by `endTime` encoded as a 32-byte big-endian `uint256` |
| Initial nonce | The transaction pool's next nonce for the sender |
| Gas and fees | Estimate gas against the latest block and use the node's fee defaults |
| Signature | Sign for the local chain ID with the node key |

After London, the node submits a dynamic-fee transaction (`0x02`) through the transaction pool.
[OIP-19](oip-19.md#classification) classifies it as an ordinary transaction even when the block producer signs it.

### Execution Time

`StakeHub.suspendByValidator(uint256)` applies the [OIP-56 maintenance rules](oip-56.md#maintenance) at the execution block timestamp `t`.

- `endTime > t` sets or replaces the deadline, which must fit in `uint48` despite the RPC's `uint64` range.
- `endTime <= t` clears maintenance under the same caller and jail checks.

At `t == T`, a stored deadline `T` still suspends the validator, but a call with `endTime = T` clears it.
A delayed transaction can therefore clear the suspension it was meant to extend.

### Inclusion and Retry

Subscribe to chain heads before sending.
Allow up to three attempts under one 30-second deadline, subject to earlier caller cancellation.

1. Fill the fee fields, estimate gas, sign and submit the transaction.
   On acceptance or a nonce-too-low error, proceed to step 2.
   Stop on any other error.
2. Read chain state before looking up the signed hash on the canonical chain.
   If present, check the receipt at its transaction index.
   Return the hash only for a successful receipt.
   A missing or failed receipt ends the call.
3. If the hash is absent and the chain nonce exceeds the signed nonce, another transaction took that nonce.
   After the third conflict, return an error.
   Otherwise read a fresh chain nonce and repeat step 1 with unchanged calldata.
4. If the hash is absent and the chain nonce is at most the signed nonce, wait for a new head and repeat step 2.
   Stop on cancellation or timeout.

Pool eviction alone never triggers a retry.
Only the hash of the successful attempt appears in `result`.

### Errors

| Condition | Reference behavior |
| --- | --- |
| No StakeHub code | Return `stake hub is not deployed` before sending. |
| Gas estimation reverts | Preserve the RPC error code and revert data. Include the decoded reason when available. |
| Three consecutive nonce conflicts | Return `suspend tx is dropped 3 times`. |
| Canonical transaction has no receipt at its index | Report the transaction hash and missing receipt. |
| Receipt indicates failure | Report the hash and attempt to recover the reason by replaying the call against the state immediately before the transaction. |
| Inclusion wait reaches its deadline | Report the outstanding hash and the context error if the method can deliver a response. |

For example, an unregistered node address causes gas estimation to fail before submission.

```json
{"jsonrpc":"2.0","id":1,"error":{"code":3,"message":"execution reverted: ValidatorNotExists()","data":"0x5926e0c3"}}
```

The reference client returns `-32000` for missing StakeHub code, exhausted retries, receipt failures and inclusion timeouts.
It recognizes `EnforcedPause()`, `InBlackList(address)`, `ValidatorNotExists()`, `InvalidValidator()`, `JailedValidator()`, `NotEnoughValidators()` and `SafeCastOverflowedUintDowncast(uint8,uint256)`.
It also decodes Solidity `Error(string)` and `Panic(uint256)` and uses hexadecimal data for unknown revert payloads.
A failed receipt remains a failure even when replay cannot reconstruct the reason.

### Operator Checks

After inclusion, read the deadline and suspension flag with `getValidatorSuspendInfo(operator)` on StakeHub.
Compare `istanbul_nodeAddress` with the latest [`istanbul_getValidators` snapshot](oip-14.md#istanbul-inspection-methods).
Keep signing while the key remains in that snapshot.

## Rationale

A receipt confirms execution beyond pool acceptance.
A system transaction can consume a nonce while the pool still holds the original request.
Using the chain nonce avoids relying on a stale pool entry.
Keeping the original deadline prevents a retry from extending the requested window.

## Backwards Compatibility

go-cross v1.4.2 added the method to `admin`.
In v1.4.2 and v1.4.3, `"params":[null]` decodes to zero and can submit a signed transaction that clears maintenance.
In v1.5.0 the same input returns `-32602` before signing.
An omitted argument fails on all three versions.

The [Breakpoint installation](oip-21.md) lacks `suspendByValidator`.
Both StakeHub and ValidatorSet must support the maintenance call even when code is already present at the proxy.

## Test Cases

With `endTime = 2000000000`, the signed transaction must carry exactly these 36 input bytes.

```text
0x2649fef20000000000000000000000000000000000000000000000000000000077359400
```

| Case | Expected result |
| --- | --- |
| Supply `"0x77359400"` instead of the integer | Reject with `-32602` before signing. |
| Pass `[null]` during maintenance | The older decoder submits a clear. The v1.5.0 decoder rejects the request and leaves the deadline unchanged. |
| Current validator submits `2^48` with other checks satisfied | The RPC accepts the integer and estimation reports a checked-cast revert. |
| Node address has no operator mapping | Estimation returns code `3` and `data` equal to `0x5926e0c3` for `ValidatorNotExists()`. Nothing enters the pool. |
| Another transaction takes nonce 0, then the retry with nonce 1 succeeds | Preserve calldata and return the second hash. |
| The only other validator suspends earlier in the same block | The receipt fails and replay reports `NotEnoughValidators()`. |
| A suspended validator submits zero | A successful call clears the stored deadline and suspension flag. |
| Inclusion occurs after a timeout | The transaction can still change StakeHub state. |

## Reference Implementation

The [reference implementations](../assets/oip-58/verification.md#release-boundary) are go-cross v1.4.3 and v1.5.0.
The [local RPC tests](../assets/oip-58/verification.md#local-rpc-checks) exercise the node's registered method over IPC.

## Implementation and Activation

OIP-58 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
The [archive endpoints](../assets/oip-58/verification.md#network-support) reported go-cross v1.4.3.
On ZoneZero, simulated requests succeeded at block 44,747,899 after the ValidatorSet upgrade.
[Validator transactions](../assets/oip-58/verification.md#validator-transactions) later set, extended and cleared maintenance using the RPC's transaction format.
The submitting tool is unknown.

Mainnet StakeHub still lacked the entry point at block 52,350,400.
Access to the method depends on local `admin` configuration.
This registration schedules no upgrade.

## Security Considerations

Access to the method lets a caller spend funds from the node address and change validator availability.
Restrict the administrative endpoint to trusted operators.
A timeout or lost response does not cancel an already submitted transaction.
Check the receipt, pending transactions and current suspension state before submitting another request.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
