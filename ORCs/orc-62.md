---
orc: 62
title: Post-Quantum Smart Account Validator
description: A OneAccount validator requires ECDSA and ML-DSA-65 signatures over the same UserOperation hash.
author: ONEchain Contributors
status: Draft
type: Standards Track
created: 2026-12-17
requires: 40
---

# ORC-62: Post-Quantum Smart Account Validator

## Abstract

This proposal defines a hybrid validator for the OneAccount Proxy.
It accepts a UserOperation only when the registered ECDSA and ML-DSA-65 keys both authorize the same operation.
It also defines when a wallet can extend that assurance to the whole account, including key changes and recovery.

## Motivation

Two independently installed validators usually give the sender a choice of signing methods.
A user who wants both signatures to be mandatory needs a single validation decision and assurance that another account permission cannot bypass it.
Wallets, bundlers, and Paymasters also need a common encoding to estimate the cost of carrying and verifying a post-quantum signature.

## Specification

### Scope and dependencies

This profile targets the [ORC-40](orc-40.md) OneAccount Proxy with [ERC-4337](https://eips.ethereum.org/EIPS/eip-4337) EntryPoint v0.9 for the Phase 2 pilot in [OIP-60](../OIPs/oip-60.md#phase-2--pilot-sponsored-smart-account-transfers).
It requires the active ML-DSA-65 verifier specified by [OIP-61](../OIPs/oip-61.md).
The validator implements the [ERC-7579](https://eips.ethereum.org/EIPS/eip-7579) validator interface, module type `1`.
The encodings and lifecycle below are proposed for this module.

Pin the chain ID, proxy and implementation, factory and initialization data where applicable, EntryPoint, validator address and version, and OIP-61 activation and address for the target network.
The wallet, bundler, and Paymaster must agree on this configuration.
An operation cannot select a different precompile.

### Key registration and storage

The wallet generates independent secp256k1 and ML-DSA-65 key pairs, protects both private keys and their backups, and checks that each key can sign and verify a local challenge before enrollment.
Only public material goes on chain.
Let `P` be the 1,952-byte raw ML-DSA-65 public key and `K` be Keccak-256.
The module receives exactly 52 packed bytes in `onInstall(bytes)`.

```text
installData = ecdsaSigner[20] || K(P)[32]
```

Here `||` denotes concatenation and `ecdsaSigner` is the Ethereum address derived from the secp256k1 key.
Reject a wrong length, zero address, zero commitment, or an already active registration.
The module stores the signer, commitment, and a 32-bit generation per calling proxy.
Expose `keyConfig(address account)` returning `(bool active, uint32 generation, address signer, bytes32 keyHash)`.
The first installation uses generation zero.

For a new proxy, initialize the intended validator atomically through the factory and derive the account address with the exact initialization data.
For an existing proxy, authenticate installation under its current policy and check for remaining authority as described below.
The wallet must compare the installed configuration with both intended keys before funding the account.
The commitment binds the supplied public key but cannot prove possession of its private key.

### Validator selection and replay protection

Use the ORC-40 nonce layout with the four-byte index reserved for the current key generation.
All integers are unsigned and big-endian.

```text
nonceKey = (uint192(uint160(validator)) << 32) | generation
nonce    = validator[20] || generation[4] || sequence[8]
```

Obtain the full nonce from `EntryPoint.getNonce(proxy, nonceKey)`.
The proxy MUST accept account validation only from its configured EntryPoint and route by the high 20 bytes of the nonce to an installed validator.
The module's `validateUserOp(PackedUserOperation,bytes32)` must use the calling proxy's registration and require `userOp.sender == msg.sender`, this module's address in the nonce, and the active generation.
EntryPoint checks and advances the sequence for that sender and nonce key.
Reading the nonce does not reserve it.

### Signed digest

Let `H` be the 32 bytes returned by [EntryPoint v0.9.0 getUserOpHash](https://github.com/eth-infinitism/account-abstraction/blob/b36a1ed52ae00da6f8a4c8d50181e2877e4fa410/contracts/core/EntryPoint.sol) for the final packed operation.
The proxy passes that hash unchanged to the validator.
Both keys MUST sign `H` directly, without a personal-message prefix or another application hash.

The EIP-712 domain uses name `ERC4337`, version `1`, the chain ID, and the EntryPoint as verifying contract.
The [packed operation hash](https://github.com/eth-infinitism/account-abstraction/blob/b36a1ed52ae00da6f8a4c8d50181e2877e4fa410/contracts/core/UserOperationLib.sol) binds the sender, full nonce, initialization and call data, gas limits, pre-verification gas, fees, and signed Paymaster data.
It excludes the account signature.
For a recognized nonempty v0.9 Paymaster signature suffix, [paymasterDataKeccak](https://github.com/eth-infinitism/account-abstraction/blob/b36a1ed52ae00da6f8a4c8d50181e2877e4fa410/contracts/core/Helpers.sol) excludes that signature and its two-byte length while retaining the magic bytes.
The Paymaster independently checks its own authorization.

### Operation signature

The `signature` field contains exactly **5,326 bytes**.
Offsets start at zero and exclude the end.
There is no validator prefix, selector, length word, or padding inside this field.

| Bytes | Length | Contents |
| --- | --- | --- |
| `[0, 32)` | 32 | ECDSA `r` |
| `[32, 64)` | 32 | ECDSA `s` |
| `[64, 65)` | 1 | Recovery value `v`, either 27 or 28 |
| `[65, 2017)` | 1,952 | Raw public key `P` |
| `[2017, 5326)` | 3,309 | Raw ML-DSA-65 signature `S` |

1. Check the exact length before reading the fields. Reject trailing bytes and alternate encodings.
2. Require `0 < r < n` and `0 < s <= floor(n / 2)` for the secp256k1 group order `n`. Recover the address from `H, v, r, s` and require the registered nonzero signer.
3. Require `K(P)` to equal the registered commitment. Verify `S` in pure ML-DSA-65 mode with an empty context using the OIP-61 call below.

```text
input = P[1952] || H[32] || S[3309]
(ok, result) = STATICCALL(A_ML, input)
mlValid = ok AND returndataSize == 32 AND uint256be(result) == 1
```

For a well-formed signature field, the validator SHOULD run both checks even if one signature is invalid so gas estimation covers both verification costs.
Send exactly 5,293 bytes to the network's active `A_ML`.
Use the actual return data size before interpreting the result.
An inactive verifier, failed call, out-of-gas error, empty or malformed response, or any word other than one MUST prevent authorization.
Never retry with ECDSA alone.

Return validation data `0` only when all configuration, routing, key, and signature checks pass.
Return `SIG_VALIDATION_FAILED` (`1`) for malformed signatures, mismatched keys, or invalid signatures, including an OIP-61 zero word.
For other errors such as invalid caller, stale configuration, or an unavailable or malfunctioning verifier, revert validation.
The proxy must preserve the result and meet its ERC-4337 funding obligations separately.

### Application signatures

The [ERC-1271](https://eips.ethereum.org/EIPS/eip-1271) message route in ORC-40 uses `validator[20] || validatorSignature`.
The proxy strips that prefix and forwards the original caller, message hash, and inner signature to `isValidSignatureWithSender`.
This operation-only profile returns `0xffffffff` without changing state for every such request, even if the message hash equals `H`.
Only `0x1626ba7e` would indicate ERC-1271 success.
Wallets MUST NOT present this module as supporting [ORC-42](orc-42.md) contract permits or authorize a message by adding a prefix to an operation signature.

### Rotation and recovery

To rotate, verify possession and backup of the replacement pair first.
Use a UserOperation signed by both current keys to have the proxy call `rotateKeys(uint32 expectedGeneration, address newSigner, bytes32 newKeyHash)` on the validator with zero value and standard ABI encoding.
The module updates only the calling proxy's active registration.
Require the expected generation to match and both new values to be nonzero and fresh for this proxy.
Reject reuse of either current or retired credential.
Atomically retire the old pair, install the new pair, and increment the generation without wrapping.
On failure revert the change.
After confirmed execution, read the new configuration and fetch the new nonce before signing again.

When the proxy calls `onUninstall(bytes)`, deactivate its keys and retain enough history to prevent reuse of credentials and generations.
Reinstallation requires fresh keys and the next generation.
Reject stale active state left by a failed uninstall callback.
Under ORC-40, module removal can succeed even when that callback fails, so check installation independently of module storage.

The pilot recovery procedure restores both signing capabilities from protected backups and rotates to fresh keys.
There is no single-key reset.
If either capability is permanently lost, this procedure cannot recover the account.

### Account-wide protection

Module conformance covers only operations routed to this validator.
An account may claim both signatures are required for asset transfers only if it enforces that policy on every path that can move assets, grant spending authority, or change the policy.
At minimum, check the following conditions on chain.

- Other validators, [ORC-41](orc-41.md) sessions, executors, and the separately trusted DelegationManager cannot act with weaker authorization. Inspect `trustedDelegationManager()` as well as installed modules.
- Hooks, fallback handlers, nested calls, batches, self-calls, and delegatecalls cannot bypass the checks or rewrite authority.
- Module installation and removal, key changes, recovery, manager changes, and proxy upgrades require equivalent protection. A guardian or administrator able to install a single-key validator breaks this assurance.

Disable uncovered paths or limit the claim to the selected validator.
Reassess the account after each configuration change and disclose outstanding token allowances and other external spending rights.

EntryPoint v0.9 validates a bundle before executing its operations.
Rotation invalidates subsequent validations under the old generation, but an already validated operation can still execute later in the same bundle.
An account promising immediate revocation must also check the signed generation at execution and reject a stale operation before any effects.
A bundler's ordering policy alone cannot enforce that guarantee.

### Wallet, bundler, and Paymaster

1. The SDK checks installation, generation, key commitment, network, and verifier availability. Prepare the exact calls and nonce. For sponsored operations, follow the [ORC-44](orc-44.md) preparation and confirmation flow.
2. Estimate using a full-size signature with realistic calldata costs and both verification paths. A short placeholder or an early return on a bad ECDSA signature can understate the cost. Include the [OIP-30](../OIPs/oip-30.md) calldata floor where applicable.
3. Obtain final sponsorship terms, confirm all calls, value, fees, and authority changes with the user, then sign the same `H` with both keys. Reconfirm changed terms and regenerate both signatures whenever `H` changes.
4. The bundler simulates the final signed operation against the configured EntryPoint and rechecks it before inclusion. Check the full ABI-encoded size, validation gas, storage access, and precompile policy under [ERC-7562](https://eips.ethereum.org/EIPS/eip-7562). Its 8,192-byte size limit applies to the packed and ABI-encoded operation. An OIP-61 fork does not automatically admit the new verifier under rule OP-062.
5. The Paymaster independently checks its deposit, policy, quote validity, and maximum charge. If sponsorship is required and denied, stop without submitting an account-funded replacement. Reconcile the operation receipt, transfer, and actual charges before retrying.

Gas sponsorship covers eligible gas costs only.
The proxy supplies the transferred value.
Any token payment under [ORC-43](orc-43.md) needs separate approval and settlement checks.
This policy leaves the bundler's submission key and the Paymaster's authorization keys outside the two-signature requirement.

## Rationale

Using the nonce to select both module and generation lets the standard operation hash bind the key configuration without an extra signing prefix.
Storing a commitment keeps the 1,952-byte public key out of persistent storage at the cost of transmitting it with each operation.
Requiring both signatures avoids a downgrade if either credential is compromised, at the cost of losing access if either signing capability cannot be restored.

## Backwards Compatibility

The profile requires an SDK and bundler that can handle the proposed signature size and nonce index.
Existing validators keep their formats, and installing this module does not revoke their authority.
The OneAccount7702 variant is outside the pilot because the original EOA key can replace or clear the delegation under [OIP-29](../OIPs/oip-29.md).
Retiring that authority requires separate migration work.

## Test Cases

### Digest example

Use these synthetic inputs for a hash check only.
Addresses are 20 repetitions of the indicated byte.
The gas and fee fields are arbitrary test data.

```text
chainId = 31337
sender = 0x11 repeated 20 times
entryPoint = 0x22 repeated 20 times
validator = 0x33 repeated 20 times
generation = 0
sequence = 7
nonce = 0x3333333333333333333333333333333333333333000000000000000000000007
initCode = callData = paymasterAndData = signature = 0x
accountGasLimits = bytes32((200000 << 128) | 100000)
preVerificationGas = 250000
gasFees = bytes32((1 << 128) | 2)
H = 0xa7ef761bdeeba500be4374c1b56bd71d61f38c7b601e5085865e2ecaad5cc07e
```

Filling in the account signature must preserve `H`.
Changing the chain, EntryPoint, sender, nonce, call, or gas fields must change it.

### Conformance scenarios

Start with an initialized proxy, an active verifier, sufficient gas, and a funded, approving Paymaster.
Use the current nonce and two signatures over a transfer, then vary one condition at a time.

| Case | Expected result |
| --- | --- |
| Correct pair, approved sponsorship, successful execution | Validation returns zero, transfer occurs once, sequence advances, and the Paymaster covers the measured gas charge. |
| Missing signature, extra byte, high `s`, or invalid `v` | Signature validation returns one. No transfer executes. |
| Replace the ML-DSA key and sign with its matching private key | Commitment mismatch rejects the operation even with valid ECDSA. |
| Corrupt either signature or sign a different operation with one key | Signature validation returns one. |
| Wrong proxy, unavailable module, or stale generation | Reject validation without trying another validator. |
| OIP-61 returns zero, empty data, a one-byte success value, or fails | No authorization. Only a successful 32-byte one can pass the ML-DSA check. |
| Replay an included operation | EntryPoint rejects the consumed sequence. No second transfer occurs. |
| Submit an operation signature as an ERC-1271 message with the routing prefix | Return `0xffffffff`. |
| Rotate, then sign with the old pair or reuse its generation | Reject both cases. The fresh pair succeeds on the new nonce key. |
| Validate a rotation and a transfer with the old pair in one bundle, then execute the rotation first | Validation alone permits the transfer. An account claiming immediate revocation must reject it at execution. |
| Restore both backups and rotate, then attempt a single-key reset | Recovery succeeds with both keys and the reset fails. |
| A session, executor, recovery module, or upgrade can replace the validator alone | The account fails the account-wide protection test even if this module passes. |
| Paymaster denies the quote | Stop the sponsored flow before submission. No transfer or automatic self-payment occurs. |
| Validation succeeds but the transfer reverts | Report execution failure and reconcile gas and the consumed nonce separately from asset movement. |

## Implementation and Activation

The Q1 2027 ZoneZero pilot is a target under OIP-60.
This Draft establishes no deployment, implementation status, address, gas budget, or activation date.
Before the pilot, pin contract and tool revisions, confirm OIP-61 activation and bundler support, and exercise the scenarios through a real EntryPoint v0.9 `handleOps` flow.
Record key restoration, same-bundle rotation behavior, alternate authority checks, actual bundle sizes, and quoted versus settled costs.
The expected results above do not establish deployed conformance.

## Security Considerations

A compromised enrollment flow can register an attacker's keys before either signature is checked.
Verify the factory, implementation, validator, and enrolled keys through a trusted channel.
Protect backups independently and ensure that recovery cannot restore retired authority.
The two algorithms offer limited protection against compromise of a device or service controlling both keys.

Large signatures increase calldata, simulation, and sponsorship costs.
Bound input lengths before copying, allow enough gas for the entire validation path, and reject unsupported networks even if an unrelated contract at the proposed verifier address returns one.
Successful simulation cannot guarantee inclusion or execution under a later account configuration.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
