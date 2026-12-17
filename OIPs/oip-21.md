---
oip: 21
title: System Contract Upgrades at Fork Boundaries
description: Ordered code, storage, and initialization changes for protocol contracts at execution fork boundaries.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 19
---

# OIP-21: System Contract Upgrades at Fork Boundaries

## Abstract

OIP-21 records how ONEchain mainnet and ZoneZero installed the Prague history contract and upgraded system contracts at Breakpoint.
It also covers ZoneZero's later conversion of two direct deployments to proxies at BreakpointAlpha.

## Motivation

Independent clients must reproduce code and storage changes at the same block and execute initialization calls in the same order.
A proxy address alone does not identify the implementation or its initialization state.

## Specification

### Activation and Ordering

A fork boundary occurs when the child satisfies the fork predicate and its parent does not.
For these forks, London must be active and the timestamp must reach the configured fork time.
If a fork is already active at genesis, its code and storage MUST come from the [genesis allocation](oip-18.md).

Istanbul block assembly and import MUST apply the same historical registry during finalization, after ordinary transactions.
Apply all qualifying entries in order, then execute the Breakpoint initializers before other PoSA system transactions.
The [parent-hash call](oip-31.md) precedes ordinary transactions and therefore precedes installation.

The v1.5.0 registry checks Prague, Breakpoint and BreakpointAlpha in that order.
It selects the chain-specific entry, falls back to chain ID `0` and writes nothing if neither exists.
Without `istanbul.posa`, v1.5.0 skips Breakpoint and BreakpointAlpha entirely, including the CrossEx replacement and initialization calls.
The original ZoneZero Breakpoint registry used the fork predicate alone and required PoSA inputs for initialization.

### Installed State

Prague installs the history runtime at `0x0000F90827F1C53a10cb7A02335B175320002935`.
Breakpoint replaces CrossEx at `0xfeed00000000000000000000000000000000C0DE`, then installs the following contracts in order.
Short addresses are left-padded to 20 bytes.

| Contract | Address | Mainnet at Breakpoint | ZoneZero at Breakpoint |
| --- | --- | --- | --- |
| ValidatorSet | `0x1001` | Proxy to `0xa001` | Direct |
| StakeHub | `0x1002` | Proxy to `0xa002` | Proxy to `0xa002` |
| RewardHub | `0x1003` | Proxy to `0xa003` | Proxy to `0xa003` |
| ValidatorSlash | `0x1004` | Proxy to `0xa004` | Direct |

For each pair, install the implementation first and disable its initializers by writing `0xffffffffffffffff` to the OpenZeppelin `Initializable` slot `0xf0c57e16840df040f15088dc2f81fe391c3923bec73e23a9662efc9c229c6a00`.
Then install the proxy and write the implementation address to ERC-1967 slot `0x360894a13ba1a3210667c828492db98dca3e2076cc3735a920a3ca505d382bbc`.
Use the exact runtimes identified by the [mainnet](../assets/oip-21/mainnet.json) and [ZoneZero](../assets/oip-21/zonezero.json) vectors.

Registry writes preserve balances and unrelated storage.
On mainnet and at ZoneZero BreakpointAlpha, set nonce `1` only for a previously nonexistent account.
The original ZoneZero registry sets nonce `1` for deployments to addresses without code, even when prefunded.
It treats CrossEx as a replacement and preserves its nonce.

### Initialization

Use signed [OIP-19](oip-19.md) system transactions in this order, preserving the configured validator order.

| Order | Contract | Configured inputs |
| --- | --- | --- |
| 1 | ValidatorSet | Mainnet calls `initialize` with the administrator, validator addresses and normalized BLS keys. ZoneZero calls `updateValidators` with only the addresses and normalized keys. |
| 2 | StakeHub | Delegation-pool address, administrator, operators, validators, unmodified BLS keys and validator IDs. |
| 3 | RewardHub | Delegation-pool address, administrator and reward start block. |
| 4 | ValidatorSlash | Mainnet calls `initialize(address)` with the administrator. ZoneZero calls `initialize()`. |

ValidatorSet takes the last 48 bytes of each BLS key or left-pads shorter keys with zeros.
Initialization trusts configured identities and skips both [OIP-55](oip-55.md) registration proofs.
The registry neither deploys the pool nor sets its [OIP-57 activation height](oip-57.md#transition-to-posa).

The administrator and pool addresses MUST be nonzero and the reward start block MUST be configured.
Operators SHOULD check these inputs before the boundary.
Clients MUST NOT produce or accept a block if they cannot construct or execute all initializers successfully.

### ZoneZero BreakpointAlpha

Replace ValidatorSet and ValidatorSlash with the mainnet proxy pairs in that order, using the same implementation and initializer slots.
Write the ZoneZero administrator `0x1b1154b25435bb1de06c6fc8ca8df79050ca33c1` to slot `0x86f0e39a3c4d21deb4b9249c3b1ec8d10355c59608a22092a826f5aa57331300` on both proxies.
Set ValidatorSlash slots `4` and `5` to decimal `4` and `50`, respectively.
This entry leaves StakeHub and RewardHub unchanged and adds no initialization transactions.

## Rationale

Pinning the registry makes historical execution reproducible even after newer contracts exist.
Code installation and contract initialization are separate state transitions, so their ordering is explicit.

## Backwards Compatibility

The v1.5.0 fallback registry contains the mainnet Breakpoint contracts.
Replaying ZoneZero from genesis requires its earlier Breakpoint registry.
The v1.5.0 registry assumes an existing ZoneZero database already contains that transition.
Later upgrades cannot substitute for the original runtimes, even where proxy addresses match.
The mainnet Breakpoint StakeHub supports operator `suspend` but lacks `suspendByValidator` for [OIP-58](oip-58.md).

## Test Cases

| Case | Expected result |
| --- | --- |
| Parent before the boundary and child at or after it | Apply the corresponding registry exactly on that transition. |
| Prague and Breakpoint activate together | Apply Prague, then the configured Breakpoint entries. |
| v1.5.0 without PoSA configuration | Apply Prague independently and skip Breakpoint, including CrossEx and the four calls. |
| Prefunded address without code | Preserve the balance and apply the network's nonce rule. |
| Existing proxy with unrelated storage | Preserve unrelated slots while writing the declared implementation slot. |
| Missing, reordered, or reverting initialization transaction | Reject the block or fail block assembly. |
| Breakpoint active at genesis | Take code and storage from genesis without repeating initialization in block 1. |
| ZoneZero BreakpointAlpha | Update both proxy pairs and the specified slots without rerunning Breakpoint initialization. |
| Replay from the same parent state | Match code hashes, storage, receipts, and the final state root. |

## Reference Implementation

The reference registries are [go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go) for mainnet and ZoneZero BreakpointAlpha, and [revision `bbfcdb4`](https://github.com/to-nexus/go-cross/blob/bbfcdb49559801ed8a5bcefa3a312359897489aa/contracts/upgrade.go) for ZoneZero's original Breakpoint.
The [verification record](../assets/oip-21/verification.md) includes build settings, archive observations and [reproducible tests](../assets/oip-21/verification.md#reproducing-the-tests).

## Implementation and Activation

OIP-21 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archive checks](../assets/oip-21/verification.md#archive-rpc-checks) on 2026-12-17 confirmed Prague and Breakpoint together at ONEchain mainnet block 34,808,967 and ZoneZero block 29,365,581.
ZoneZero switched ValidatorSet and ValidatorSlash to proxies at block 31,791,033.
The deployed client binaries and minimum compatible releases remain unverified.
Registration schedules no new activation.

## Security Considerations

A wrong implementation slot or administrator changes authority over protocol state.
A registry update must preserve deterministic replay and avoid exposing an uninitialized proxy to transactions at an unintended point.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
