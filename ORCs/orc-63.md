---
orc: 63
title: OneAccount7702 Delegation and Initialization
description: Authority, initialization, and execution rules for externally owned accounts that delegate to OneAccount7702.
author: ONEchain Contributors
status: Draft
type: Standards Track
created: 2026-12-21
requires: 40
---

# ORC-63: OneAccount7702 Delegation and Initialization

## Abstract

This proposal defines how an externally owned account (EOA) delegates to OneAccount7702 and approves its initial validator and trusted manager.
It specifies how wallets handle the EOA key, persistent module state, and execution restrictions.

## Motivation

An EOA can authorize a delegate while choosing a different key or module to validate UserOperations.
The delegation signature identifies the implementation but leaves the initial module settings unspecified.
Wallets and accounts need a way to establish who approved those settings and which permissions remain after delegation changes.

## Specification

### Delegation and Submission

OneAccount7702 runs at the EOA address under [OIP-29](../OIPs/oip-29.md) and uses [ERC-4337](https://eips.ethereum.org/EIPS/eip-4337) EntryPoint v0.9.
The EOA retains its address, balance, and storage.
Clients MUST identify the chain, EOA, delegate implementation, EntryPoint, and installed validator.
The account and EntryPoint use instructions enabled by [OIP-17](../OIPs/oip-17.md).

When a UserOperation requires delegation, the bundler MUST include the required `eip7702Auth` tuple in the authorization list of a type `0x04` transaction.
[OIP-2](../OIPs/oip-2.md) fee delegation cannot carry that list.
The EOA signs the chain ID, delegate address, and nonce.
An accepted delegation remains in effect if initialization reverts.
Wallets MUST check the resulting delegate and module state before retrying initialization.

### Initialization Authority

For initialization through EntryPoint, `initCode` starts with `0x7702` followed by 18 zero bytes and then the initialization calldata.
EntryPoint forwards that calldata through its `senderCreator`.
The account MUST accept initialization only from that caller and MUST reject repeated initialization.

Before installing any module, the account MUST verify that the EOA key authorized the initial validator, its exact installation data, and the optional trusted DelegationManager.
The approval MUST bind the chain, EOA, and delegate implementation and prevent replay.
The account MUST reject missing or invalid approval without changing the module configuration.
The UserOperation validator can represent a different principal, so its signature alone cannot establish the EOA's approval.
The approval encoding and replay protection mechanism remain open for review.

### Modules and Execution

The [ORC-40](orc-40.md) rules for modules, nonce routing, operation signatures, and ERC-1271 messages apply.
The account uses the same default and try modes for single and batch calls.
It MUST report delegatecall and static-call modes as unsupported and reject them through both `execute` and `executeFromExecutor`.
This restriction also applies to the trusted DelegationManager.

### Continuing EOA Authority

Wallets MUST present the EOA key as full account authority even after a validator is removed.
The EOA can send a transaction to itself and exercise account permissions available to self-calls.
Recovering the EOA signer and checking an ERC-1271 signature through an installed validator can therefore yield different results.

Changing or clearing the delegation leaves storage intact.
Wallets MUST inspect existing module state before delegation or redelegation.
Earlier validators, executors, and sessions can become active again when the account returns to an implementation that recognizes the stored configuration.

## Rationale

The delegation tuple selects code, the initializer sets permissions, and the UserOperation authorizes an action.
Verifying each decision separately lets the EOA select a validator with its own signing policy.
Restricting delegatecall protects the EOA's storage from writes by execution targets.

## Backwards Compatibility

Existing proxy accounts keep their deployment and upgrade rules.
An implementation that checks only the initialization caller does not meet the EOA approval requirement.
Any new initialization format needs coordinated support from wallets and the delegate implementation.

## Test Cases

| Case | Expected result |
| --- | --- |
| Valid delegation and EOA-approved settings delivered by the configured sender creator | Initialize once with the approved validator, data, and manager. |
| Missing approval or a different validator, installation payload, or manager | Reject initialization without installing modules. |
| Incorrect caller or repeated initialization | Reject. |
| Initialization reverts after the protocol accepts delegation | Retain the delegation and roll back initialization writes. |
| Request delegatecall in default or try mode | Return false for discovery and reject execution through both `execute` and `executeFromExecutor`. |
| Switch delegates and return to the earlier implementation | Recheck stored module state before reporting active permissions. |

## Reference Implementation

The [inspected initializers](../assets/orc-63/verification.md#initialization) verify the sender creator and install the selected validator and trusted manager.
They omit the required check that the EOA approved those settings.

## Implementation and Activation

[ZoneZero queries](../assets/orc-63/verification.md#zonezero-implementation) confirmed the implementation's EntryPoint and advertised execution modes.
Initialization and use through a live delegated account remain unverified.
Before Review, specify the approval format and verify initialization through EntryPoint with a wallet that uses it.
This draft schedules no deployment or protocol activation.

## Security Considerations

The [EIP-7702 initialization guidance](https://eips.ethereum.org/EIPS/eip-7702#front-running-initialization) addresses the risk of installing settings the EOA never approved.
An incorrect validator or trusted manager can grant unintended execution authority.
Revoking a session or removing a validator leaves the EOA key's authority intact.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
