---
orc: 40
title: Modular Smart Account Interoperability
description: Deployment, module authorization, execution modes, and signature routing for OneAccount proxies.
author: ONEchain Contributors
status: Final
type: Standards Track
created: 2026-10-29
---

# ORC-40: Modular Smart Account Interoperability

## Abstract

This proposal describes the interfaces and behavior of OneAccount proxies and their factory.
It covers proxy deployment, [ERC-7579](https://eips.ethereum.org/EIPS/eip-7579) modules and execution modes, and validator selection for [ERC-4337](https://eips.ethereum.org/EIPS/eip-4337) UserOperations and [ERC-1271](https://eips.ethereum.org/EIPS/eip-1271) messages.

## Motivation

A wallet needs to predict the proxy address before deployment and identify the installed modules afterwards.
An account can have several validators, so applications need a consistent way to select one for each operation or message.

## Specification

### Proxy Deployment and Upgrades

The reference proxy implementation uses `MCOPY` and EntryPoint v0.9 uses transient storage.
[OIP-17](../OIPs/oip-17.md) enables these instructions on ONEchain.

Anyone can call either overload of `OneAccountFactory.createAccount`.
This differs from the [ERC-4337 factory requirement](https://eips.ethereum.org/EIPS/eip-4337#factory-contracts) to accept calls only from `entryPoint.senderCreator()`.
The factory MUST install the intended validator atomically when it deploys an ERC-1967 proxy.
The reference ECDSA validator reads the owner from `validatorData`, independently of who calls the factory.

Both `createAccount` and `getAddress` take `(uint256 salt, address validator, bytes validatorData)` with an optional fourth argument, `address delegationManager`.
The `CREATE2` address depends on the factory, salt, and proxy creation code, including the implementation address and encoded initializer.
Omitting the trusted DelegationManager or passing the zero address selects `initialize`.
A nonzero manager selects `initializeWithDelegationManager` and changes the predicted address.
`getAddress` returns the address that `createAccount` uses for the same arguments.
If the proxy already exists, `createAccount` returns its address without rerunning initialization.

Each implementation binds to EntryPoint v0.8 or v0.9 at construction.
`entryPoint()` returns the configured EntryPoint address.
The proxy rejects `validateUserOp` calls from any other address.
Changing the EntryPoint requires a UUPS upgrade authorized by the current EntryPoint or the account itself.

### Modules and Authority

OneAccount supports the ERC-7579 validator, executor, fallback, and hook module types.
Only the configured EntryPoint or the account itself can call `installModule` or `uninstallModule`.
The account rejects removal of the last validator and permits only one hook at a time.
Only validators installed on the account can validate operations or messages.

The following differences from ERC-7579 affect integration.

- `uninstallModule` completes even when the module's `onUninstall` call fails, whereas ERC-7579 requires a revert.
- `executeFromExecutor` accepts installed executors and the address returned by `trustedDelegationManager()`. Setting the manager does not install it as a module.
- `supportsExecutionMode` checks only the call type and execution type. It ignores the mode selector and payload.

### Execution Modes

The first byte of the 32-byte mode selects the call type and the second determines how to handle a failed call.
Append 30 zero bytes to each prefix in the table.

| Call type | Default | Try |
| --- | --- | --- |
| Single | `0x0000` | `0x0001` |
| Batch | `0x0100` | `0x0101` |
| Delegatecall | `0xff00` | `0xff01` |

`supportsExecutionMode` returns false for static calls (`0xfe`).
In default mode, a failed call reverts the entire execution.
In try mode, the account emits `ERC7579TryExecuteFail` for a failed call.
In a batch, it continues with the remaining calls and retains earlier successes.
Native value remains the account's obligation even when gas is sponsored.

### Nonce and Operation Signatures

A conforming OneAccount MUST interpret the 32-byte operation nonce as `validatorAddress[20] || key[4] || sequence[8]` in big-endian order and validate the operation with that installed validator.
For a `uint32` key, widen the address before shifting to preserve all 20 bytes.
The 192-bit EntryPoint nonce key is `(uint192(uint160(validator)) << 32) | uint192(key)`.
EntryPoint supplies the 64-bit sequence.
This routing convention is specific to OneAccount.

The operation signature contains only the validator's signature bytes.
The selected installed validator receives the EntryPoint operation digest without an added personal-message prefix.
Reading a nonce does not reserve it against another submission.

### Message Signatures

`isValidSignature(bytes32,bytes)` reads the envelope `validatorAddress[20] || validatorSignature`.
The account MUST use the first 20 bytes as an unpadded validator address.
It calls the installed validator's `isValidSignatureWithSender` with the caller, the supplied digest, and the remaining signature bytes.
The validator defines the inner encoding and the account returns the validator's four-byte result.
An envelope shorter than 20 bytes, an uninstalled validator, or a reverting validator call yields `0xffffffff`.
Only a successful call returning an ABI-encoded `0x1626ba7e` indicates ERC-1271 validity at the queried state.

The reference ECDSA validator verifies the supplied digest directly.
Its 65-byte signature gives an 85-byte envelope.
Personal messages and typed token approvals use the same routing prefix but require different digests.

### Integration Guidance (Non-Normative)

| Stage | What to check |
| --- | --- |
| Predict the proxy address | Call the intended factory's `getAddress` on the target chain with the arguments planned for `createAccount`. |
| Inspect a deployed proxy | Verify the current implementation and `entryPoint()`. Check the validator with `isModuleInstalled` and the trusted manager separately with `trustedDelegationManager()`. |
| Prepare a call | Check `supportsExecutionMode`. Wallets should explain that a try-mode batch can succeed in part. |
| Submit a UserOperation | Use the same EntryPoint across the wallet, bundler, and paymaster. Bundlers can apply [ERC-7562](https://eips.ethereum.org/EIPS/eip-7562) mempool rules even when account validation succeeds. |

For message verification, preserve the complete envelope and call the intended account with the exact digest at the relevant block.
Removing a validator or changing its signer can invalidate a previously accepted signature.
[ORC-41](orc-41.md) covers additional restrictions on session authority.

## Rationale

UserOperations carry a nonce that can identify the validator without changing its signature format.
ERC-1271 messages lack that nonce, so the account reads the validator address from the signature itself.
Each validator can then define its own signature length and encoding.

## Backwards Compatibility

Existing proxies retain their addresses and installed modules.
If a UserOperation includes valid factory `initCode` for an already deployed proxy, EntryPoint v0.8 rejects it with `AA10`.
EntryPoint v0.9 emits `IgnoredInitCode`, skips the factory call, and continues validation against the existing proxy.
Consumers that assume a universal owner getter or a 65-byte account signature need explicit adaptation.
An upgrade can change the expected EntryPoint or signature routing without changing the proxy address.

[ERC-6492](https://eips.ethereum.org/EIPS/eip-6492) counterfactual verification and [ERC-7739](https://eips.ethereum.org/EIPS/eip-7739) defensive rehashing are outside the baseline envelope.
Using either extension requires matching support for its encoding and verification rules on both sides.

## Test Cases

| Case | Expected result |
| --- | --- |
| Call `getAddress` and `createAccount` on the same factory with identical arguments | Return the same proxy address. |
| A caller other than the encoded ECDSA owner calls `createAccount` directly | Deploy the predicted proxy with the encoded owner. |
| Omit the manager or pass the zero address with otherwise identical inputs | Predict the same address. |
| Change validator initialization data | Derive the corresponding different deployment address. |
| Repeat the original deployment after changing the trusted manager | Return the original proxy and preserve the updated manager. |
| Middle call of a three-call batch reverts | Default mode rolls back the batch. Try mode reports the failure and runs the last call. |
| Last installed validator is removed | Reject. |
| Uninstalled executor without trusted-manager status | Reject. |
| Query delegatecall and static-call modes | Report support for both delegatecall modes and reject the static-call mode. |
| Encode a validator with nonzero high bytes, key `0xffffffff`, and sequence zero | Recover all 20 address bytes, the full key, and sequence zero. |
| Second hook installation | Reject. |
| Configure a trusted DelegationManager without installing it as an executor | `isModuleInstalled` returns false for the executor role. `trustedDelegationManager()` returns the manager. |
| Call `validateUserOp` from an address other than `entryPoint()` | Revert. |
| Nonce selects a removed validator | Return signature validation failure. |
| Installed ECDSA validator with a valid 65-byte inner signature | Return `0x1626ba7e` for the 85-byte envelope. |
| ECDSA signature from a different key | Return `0xffffffff`. |
| Envelope shorter than 20 bytes, removed validator, or reverting validator | Return `0xffffffff`. |
| Validator returns `0x01020304` | Return `0x01020304` unchanged. ERC-1271 verification fails. |

## Reference Implementation

The [verification record](../assets/orc-40/verification.md) identifies the factory, proxy implementation, and ECDSA validator used for the checks.

## Implementation and Activation

[ZoneZero checks](../assets/orc-40/verification.md#zonezero-proxy) confirmed proxy creation and a successful UserOperation through EntryPoint v0.9.
[Local tests](../assets/orc-40/verification.md#factory-and-entrypoint-behavior) cover existing proxies on both EntryPoint versions.
Live v0.8 use and mainnet deployment remain unverified.
This proposal schedules no deployment or upgrade.

## Security Considerations

Executors, hooks, validators, and trusted managers can exercise significant account authority.
Anyone with the deployment inputs can deploy the proxy before the wallet submits its first operation.
Deployment alone cannot establish owner approval.
Verify the current implementation, installed modules, and trusted manager even when the address matches the prediction.
Delegatecall targets can write account storage.
Operation validation and successful simulation do not replace explicit user authorization for module changes or upgrades.

The validator prefix selects a module and provides no replay protection.
Accounts sharing a signer can accept the same signature if the digest omits the intended account.
For new message formats, applications should bind the purpose, chain, verifying contract, and intended account, track used nonces, and enforce any expiry.
For existing formats, preserve the specified fields and digest, including the [EIP-712](https://eips.ethereum.org/EIPS/eip-712) domain where applicable.
An off-chain signature alone cannot establish the validation policy of an undeployed account.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
