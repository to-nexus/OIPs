---
oip: 58
title: Istanbul Validator Suspension RPC
description: An administrative RPC sets or clears validator maintenance by signing a StakeHub transaction with the local node key.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Interface
created: 2026-12-17
requires: 14, 19, 55, 56
---

# OIP-58: Istanbul Validator Suspension RPC

## Abstract

`admin_suspendIstanbulValidator` sets, changes or clears an [OIP-56](oip-56.md) maintenance window.
The node signs a StakeHub transaction with its local key and returns the hash after successful inclusion.

## Motivation

Operators can request maintenance without bringing the staking key onto the validator node.
The node key also signs system transactions, so the RPC must distinguish a nonce conflict from a completed request.

## Specification

### Method

```text
admin_suspendIstanbulValidator(endTime) -> transactionHash
```

The `admin` method takes one positional argument.
`endTime` MUST be an unsigned JSON integer in Unix seconds from `0` through `2^64 - 1`.
Reject missing or extra arguments, `null`, strings, fractions and out-of-range values with `-32602`.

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

Submit through the ordinary transaction pool.
After London, the dynamic-fee transaction falls outside [OIP-19](oip-19.md#classification) even when signed by the block producer.

### Execution Time

`StakeHub.suspendByValidator(uint256)` applies the [OIP-56 maintenance rules](oip-56.md#maintenance) at the execution block timestamp `t`.

- `endTime > t` sets or replaces the deadline, which must fit in `uint48` despite the RPC's `uint64` range.
- `endTime <= t` clears maintenance under the same caller and jail checks.

At `t == T`, a stored deadline `T` still suspends the validator, but a call with `endTime = T` clears it.
A delayed transaction can therefore clear the suspension it was meant to extend.

### Inclusion and Retry

Subscribe to chain heads before sending.
The reference client allows three submissions in total under one 30-second deadline, subject to earlier caller cancellation.

1. Fill, sign and submit.
   Continue on a nonce-too-low error and stop on any other submission error.
2. Read chain state before looking up the signed hash on the canonical chain.
   If present, check the receipt at its transaction index.
   Return the hash only for a successful receipt.
   A missing or failed receipt ends the call.
3. If the hash is absent and the chain nonce exceeds the signed nonce, another transaction took that nonce.
   Read a fresh chain nonce and repeat step 1 with unchanged calldata, failing on the third conflict.
4. Otherwise wait for a new head and repeat step 2.
   Stop on cancellation or timeout.

Pool eviction alone never triggers a retry.
A retry may return a different hash.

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

After inclusion, confirm the deadline and suspension flag with `getValidatorSuspendInfo(operator)`.
Compare `istanbul_nodeAddress` with the latest `istanbul_getValidators` snapshot under [OIP-14](oip-14.md#istanbul-inspection-methods).
Keep signing while the snapshot assigns [OIP-56 duties](oip-56.md#council-updates-and-signing-duties) to the key.

## Rationale

A receipt confirms execution beyond pool acceptance.
A system transaction can consume a nonce while the pool still holds the original request.
Retrying with the chain nonce and original deadline preserves the requested window.

## Backwards Compatibility

go-cross v1.4.2 added this `admin` method without changing [OIP-14](oip-14.md).
Code at the proxy alone cannot establish support for `suspendByValidator`.
The [OIP-21 Breakpoint installation](oip-21.md) lacks that entry point.

## Test Cases

With `endTime = 2000000000`, the signed transaction must carry exactly these 36 input bytes.

```text
0x2649fef20000000000000000000000000000000000000000000000000000000077359400
```

| Case | Expected result |
| --- | --- |
| Supply `"0x77359400"` instead of the integer | Reject with `-32602` before signing. |
| Current validator submits `2^48` with other checks satisfied | The RPC accepts the integer and estimation reports a checked-cast revert. |
| Node address has no operator mapping | Estimation returns code `3` and `data` equal to `0x5926e0c3` for `ValidatorNotExists()`. Nothing enters the pool. |
| Another transaction takes nonce 0, then the retry with nonce 1 succeeds | Preserve calldata and return the second hash. |
| The only other validator suspends earlier in the same block | The receipt fails and replay reports `NotEnoughValidators()`. |
| A suspended validator submits zero | A successful call clears the stored deadline and suspension flag. |
| Inclusion occurs after a timeout | The transaction can still change StakeHub state. |

## Reference Implementation

References to `to-nexus/cross-contracts` are [internal verification sources](../README.md#verification-sources) and require repository access.

- [Admin RPC and retry loop](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/api_admin.go), [namespace registration](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/backend.go) and [console binding](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/web3ext/web3ext.go)
- [Transaction defaults](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/transaction_args.go) and [submission](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/api.go)
- [StakeHub binding](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/latest/stake_hub.go) and [StakeHub v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol)

The [verification record](../assets/oip-58/verification.md) covers the release boundary, RPC responses and local execution checks.

## Implementation and Activation

The go-cross v1.5.0 method requires an enabled administrative endpoint, funds at the node address and a compatible StakeHub.
No network upgrade is scheduled.

## Security Considerations

Access to the method lets a caller spend funds from the node address and change validator availability.
Restrict the administrative endpoint to trusted operators.
A timeout or lost response does not cancel an already submitted transaction.
Check the receipt, pending transactions and current suspension state before submitting another request.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
