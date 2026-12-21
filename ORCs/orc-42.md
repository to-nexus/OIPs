---
orc: 42
title: Signed Token Approvals
description: Signed allowances for externally owned accounts and contract wallets on ONEchain.
author: ONEchain Contributors
status: Draft
type: Standards Track
created: 2026-10-29
requires: 20, 40
---

# ORC-42: Signed Token Approvals

## Abstract

This proposal extends [ORC-20](orc-20.md) with two signed approval interfaces.
It specifies how a token verifies a permit from an externally owned account (EOA) or a contract wallet and how both interfaces share the owner's nonce.

## Motivation

A wallet needs to know which signature format a token accepts before it asks the owner to sign.
A valid contract signature is useful only when the token calls the owner's verification method.

## Specification

### Permit Interfaces

An ORC-42 token MUST satisfy ORC-20, implement at least one of the following interfaces, and declare which it supports.
Both `permit` overloads take `address owner`, `address spender`, `uint256 value`, and `uint256 deadline` as their first four arguments.

| Profile | Selector | Remaining arguments | Verification |
| --- | --- | --- | --- |
| [ERC-2612](https://eips.ethereum.org/EIPS/eip-2612) | `0xd505accf` | `uint8 v, bytes32 r, bytes32 s` | Recover the owner's ECDSA address. |
| [ERC-7597](https://eips.ethereum.org/EIPS/eip-7597) | `0x9fd5a6cf` | `bytes signature` | Verify `abi.encodePacked(r, s, v)` for an EOA or call [ERC-1271](https://eips.ethereum.org/EIPS/eip-1271) for a contract owner. |

Both profiles expose `nonces(address)` returning `uint256` and `DOMAIN_SEPARATOR()` returning `bytes32`.

Contract-wallet permits require the byte-signature interface.
For a contract owner, the token MUST pass the permit digest and the complete signature to the owner's `isValidSignature(bytes32,bytes)`.
The signature is valid only if the call succeeds and returns the ABI-encoded value `0x1626ba7e`.

### Signed Data and State Changes

Both interfaces verify signatures over the same [EIP-712](https://eips.ethereum.org/EIPS/eip-712) type.

```text
Permit(address owner,address spender,uint256 value,uint256 nonce,uint256 deadline)
```

The token MUST include the chain ID and its own address as `chainId` and `verifyingContract` in the domain.
Its [ERC-5267](https://eips.ethereum.org/EIPS/eip-5267) `eip712Domain()` fields MUST describe the separator returned by `DOMAIN_SEPARATOR()`.
The digest is `keccak256(0x1901 || DOMAIN_SEPARATOR() || hashStruct(permit))`.
The token reads the current `nonces(owner)` when constructing the digest.

Any caller can submit the permit.
The owner MUST be nonzero, the signature MUST be valid for the digest, and `block.timestamp` MUST be at most `deadline`.
Success replaces `allowance(owner, spender)` with the signed value in raw token units, increments the owner's nonce once, and emits `Approval(owner, spender, value)`.
An invalid, expired, or consumed permit MUST revert without changing the nonce or allowance.

A token that implements both interfaces MUST share one nonce sequence per owner across the two selectors.
Consuming a permit through either selector invalidates the same signed approval through both.

### OneAccount Signatures

For an initialized OneAccount proxy, the signed `owner` is the proxy address.
The signature uses the [ORC-40](orc-40.md) envelope `validatorAddress[20] || validatorSignature`.
The installed ECDSA validator verifies the permit digest directly, without a personal-message prefix.
Its 65-byte signature produces an 85-byte envelope.
Other validators can use different lengths.
Counterfactual verification and defensive rehashing are outside this profile.

### Integration Guidance (Non-Normative)

Confirm the supported selector and owner type using the deployment's documented interface and tested behavior.
The presence of `nonces(address)` alone cannot identify a permit profile.
Rebuild the separator from the published domain fields, check the chain and token address, and stop if the separator differs from `DOMAIN_SEPARATOR()`.

Show the owner, spender, exact allowance, and deadline before signing.
A buffered approval can exceed the estimated gas charge.
If the nonce changes, request a fresh signature.
If the token lacks a compatible permit, offer a separate `approve` call with explicit consent.

## Rationale

Both interfaces authorize the same allowance change.
A shared nonce prevents a second submission through a different selector.
The byte-signature interface lets the owner contract choose its validator and signature encoding.

## Backwards Compatibility

Existing ORC-20 tokens can continue to use `approve`.
The byte-signature call used by the token paymaster cannot be sent to a token that exposes only ERC-2612.
A pre-operation charge needs sufficient allowance or a compatible permit before account execution.

An [OIP-29](../OIPs/oip-29.md) delegation preserves the EOA key and installs a 23-byte code indicator.
A byte-signature verifier that checks code length calls ERC-1271 for that address, while ERC-2612 still recovers the EOA signer.
The two paths can recognize different signers.

## Test Cases

| Case | Expected result |
| --- | --- |
| Valid permit submitted by a third party at the deadline | Replace the allowance, increment the nonce once, and emit `Approval`. Token balances stay unchanged. |
| Change the spender, amount, chain ID, or verifying contract | Revert and preserve the allowance and nonce. |
| Submit after the deadline or repeat a consumed permit | Revert and preserve the allowance and nonce. |
| Use the other selector after one succeeds on a dual-interface token | Reject the consumed approval in either order. |
| Submit the complete OneAccount ECDSA envelope to a compatible token | Verify the digest through the proxy and set the proxy's allowance. |
| Omit the validator prefix or sign a personal message instead | Reject the OneAccount permit. |

## Reference Implementation

The [verification record](../assets/orc-42/verification.md#source-revisions) identifies the ERC-7597 draft revision, contract sources, and test configurations.

## Implementation and Activation

[Local forks](../assets/orc-42/verification.md#deployed-token-forks) confirmed ERC-2612 approvals on mainnet USDTx and GHUBx and ZoneZero ONEUSD.
All three rejected the tested byte-signature calls.
[Local integration tests](../assets/orc-42/verification.md#oneaccount-and-paymaster) exercised ERC-7597 with a test token, OneAccount, and TokenPaymaster.
Live use of a signed permit remains unverified.
This proposal schedules no token upgrade or network activation.

## Security Considerations

A permit changes spending authority and moves no tokens by itself.
The deadline limits when the permit can be submitted.
An allowance established before the deadline can persist after it expires or after a later operation fails.
A change to the owner's validator configuration can invalidate an outstanding signature.
A validator prefix alone provides no replay protection.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
