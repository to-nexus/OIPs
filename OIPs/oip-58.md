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

`admin_suspendIstanbulValidator` lets an authorized node administrator request, change or clear a validator's maintenance window.
The node signs a transaction with its local key and returns the transaction hash after successful inclusion.
[OIP-56](oip-56.md) determines the effect on validator activity and signing duties.

## Motivation

A validator operator may keep its staking account separate from the machine that signs blocks.
The current validator address can request maintenance through StakeHub using the key already on that machine.
The same address may also sign system transactions as a block producer.
An administrative client needs to know which transaction took the nonce and whether the maintenance request actually executed.

## Specification

### Method

```text
admin_suspendIstanbulValidator(endTime) -> transactionHash
```

The method belongs to the `admin` namespace and takes one positional argument.
`endTime` MUST be an unsigned JSON integer in Unix seconds from `0` through `2^64 - 1`.
Omitting the argument, passing `null`, supplying extra arguments or sending a string, fraction, negative value or out-of-range integer produces an invalid-parameters error (`-32602`).

For example, the following request sets an absolute deadline when the execution block timestamp is below `2000000000`.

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

Submit the signed transaction through the ordinary transaction pool.
On a London-active chain the reference client constructs a dynamic-fee transaction.
It falls outside the [OIP-19 system transaction classification](oip-19.md#classification) even when the sender is the block producer.

### Execution Time

The call executes `StakeHub.suspendByValidator(uint256)` under the [OIP-56 maintenance rules](oip-56.md#maintenance).
Let `t` be the timestamp of the block executing the transaction.

- If `endTime > t`, set or replace the suspension deadline.
  The contract requires the future deadline to fit in `uint48` even though the RPC accepts `uint64`.
- If `endTime <= t`, clear the suspension immediately, subject to the same caller and jail checks.

A stored deadline remains effective through the block timestamp equal to that deadline.
A new call supplying that same timestamp at execution clears it.
A request delayed in the pool can therefore clear maintenance even if the deadline was in the future at submission.

### Inclusion and Retry

Subscribe to chain head changes before sending.
The reference client uses one 30-second context for all attempts, subject to earlier cancellation by the caller.
It allows at most three submissions, including the initial one.

1. Fill, sign and submit the transaction.
   A nonce-too-low submission error proceeds to the inclusion check.
   Other submission errors end the call.
2. Read the current state, then look up the signed hash on the canonical chain.
   If found, inspect the receipt at its transaction index.
   Return the hash only on success.
   A missing receipt or failed execution ends the call with an error.
3. If the hash is absent and the chain nonce exceeds the signed nonce, another transaction has consumed that nonce.
   Read the sender's nonce again from chain state, refill the transaction with the same calldata and sign again if an attempt remains.
   Report failure after the third such conflict.
4. Otherwise wait for a new head and repeat the inclusion check.
   End the wait on cancellation or timeout.

A transaction disappearing from the local pool alone does not trigger a retry.
The successful hash can differ from the first signed hash.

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

After inclusion, read `getValidatorSuspendInfo(operator)` on StakeHub to confirm the stored deadline and current suspension flag.
Use [OIP-14's Istanbul inspection methods](oip-14.md#istanbul-inspection-methods) to compare `istanbul_nodeAddress` with the latest snapshot returned by `istanbul_getValidators`.
Keep signing while the current snapshot still assigns duties to the key, as specified in [OIP-56](oip-56.md#council-updates-and-signing-duties).

## Rationale

Waiting for the receipt distinguishes pool acceptance from successful execution.
A proposer can consume the node's nonce with a system transaction, so a retry uses chain state even if the old transaction remains in the pool.
Keeping the original absolute deadline prevents retries from extending the requested maintenance window.

## Backwards Compatibility

go-cross v1.4.2 introduced this method in the `admin` namespace.
It leaves the [OIP-14](oip-14.md) inspection and voting methods unchanged.
The StakeHub implementation recorded for the [OIP-21 Breakpoint installation](oip-21.md) lacks `suspendByValidator`.
A code-size check at the proxy cannot establish support for that selector.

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

This Draft describes the go-cross v1.5.0 implementation.
The node needs an enabled administrative endpoint, funds at the node address and a compatible StakeHub implementation.
This proposal schedules no network upgrade.

## Security Considerations

Access to the method lets a caller spend funds from the node address and change validator availability.
Restrict the administrative endpoint to trusted operators.
A timeout or lost response does not cancel an already submitted transaction.
Check the receipt, pending transactions and current suspension state before submitting another request.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
