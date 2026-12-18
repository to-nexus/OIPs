---
oip: 34
title: Breakpoint Hardfork
description: Cancun and Prague execution, system contract installation and the transition to Istanbul PoSA.
author: ONEchain Contributors
status: Final
type: Meta
created: 2026-10-29
requires: 4, 10, 17, 19, 21, 22, 23, 24, 25, 26, 27, 29, 30, 31, 32, 33
---

# OIP-34: Breakpoint Hardfork

## Abstract

Breakpoint combines Cancun and Prague execution with the transition to Istanbul PoSA.
On ONEchain mainnet and ZoneZero, the last ECDSA block installed the protocol contracts.
Its child used BLS seals and reveals and began PoSA fee settlement.

## Motivation

A client replaying Breakpoint must select the execution rules, the original network contracts and the validators authorized to sign each block.
The installation block and the first PoSA block have different activation conditions.

## Specification

### Included Specifications

Breakpoint extends [Adventure](oip-17.md) on [Istanbul chains without the Merge](oip-4.md).
The profile adopts EIP-6780 and EIP-2537 by reference.

| Execution rules | Scope |
| --- | --- |
| [OIP-10](oip-10.md) and [OIP-32](oip-32.md) | Blob transactions, `BLOBHASH`, `BLOBBASEFEE` and the Prague blob schedule. |
| [EIP-6780](https://eips.ethereum.org/EIPS/eip-6780) | `SELFDESTRUCT` deletes an account only if the transaction also created it. |
| [EIP-2537](https://eips.ethereum.org/EIPS/eip-2537) | BLS12-381 operations at `0x0b` through `0x11` with uncompressed field and point encodings. |
| [OIP-27](oip-27.md) | ONEchain BLS signature verification at `0xc0` with compressed keys and signatures. |
| [OIP-29](oip-29.md) and [OIP-30](oip-30.md) | EOA code delegation transactions and the calldata gas floor. |
| [OIP-31](oip-31.md) and [OIP-33](oip-33.md) | Historical block hashes, withdrawals, parent beacon roots and execution requests. |

| Consensus and contracts | Scope |
| --- | --- |
| [OIP-19](oip-19.md) and [OIP-21](oip-21.md) | System transactions, contract installation and ordered initialization. |
| [OIP-22](oip-22.md) | Council selection and validator snapshots. |
| [OIP-23](oip-23.md) and [OIP-24](oip-24.md) | BLS commit seals and proposer reveals. |
| [OIP-25](oip-25.md) and [OIP-26](oip-26.md) | Reward settlement, offline penalties and mitigation. |

[OIP-28](oip-28.md) governs local peer admission independently of block validity.
[BreakpointBravo](oip-37.md) separately changes the digest, parent certificates, penalty selection and optional system call checks.

### Execution Rules

Cancun, Prague and Breakpoint each require active London rules and a configured timestamp that the block has reached.
The schedule MUST activate Cancun by Prague and Prague by Breakpoint under [OIP-33](oip-33.md) and [OIP-29](oip-29.md).

The Breakpoint predicate selects a Prague-derived instruction table, the precompile map with `0xc0`, a signer accepting types `0x03` and `0x04`, the Prague blob schedule and an active contract list including history storage.
This selection leaves the separate Cancun and Prague predicates unchanged.
Header fields, transaction pool admission, the calldata floor and history installation still follow their own rules.

Adventure already includes EIP-1153 and EIP-5656.
It retains legacy `SELFDESTRUCT` until the Cancun-derived rules apply.
Under either rule, the balance movement from `SELFDESTRUCT` emits no [OIP-3 transfer log](oip-3.md).

### Activation Conditions

Let `T` be `breakpointTime`.
The boundary is the first block where Breakpoint is active for the child and inactive for the parent.
PoSA additionally requires a non-genesis block, an `istanbul.posa` section and a timestamp of at least `T + 1`.
The predicate checks the presence of that section without validating its contents.

| Stage | go-cross v1.5.0 behavior with PoSA configured |
| --- | --- |
| Boundary at `T` | Execute ordinary transactions under the new rules. Retain ECDSA and the earlier fee rules. Install and initialize the network's contracts during finalization. |
| Applying the boundary snapshot | The outgoing set authorizes the block. Clear pending votes and install the configured pairs as specified in [OIP-22](oip-22.md#breakpoint-boundary). This takes precedence over epoch replacement. |
| First PoSA block | Verify the BLS reveal and commits against the parent snapshot. Apply PoSA settlement. A council rollover requires a PoSA parent. |

If the boundary lands after `T`, the same block can satisfy both predicates.
Its proposer still needs a BLS key in the parent snapshot.
With an ECDSA-only snapshot, [header verification fails](../assets/oip-34/verification.md#boundary-tests) before the new keys can take effect.

Without `istanbul.posa`, go-cross v1.5.0 skips the Breakpoint registry entry, including CrossEx, and retains pre-PoSA consensus.
The boundary still clears pending votes, and block assembly reserves system transaction gas from Breakpoint onward.
Prague history installation remains independent.

### Reference Source Presets

The [v1.5.0 presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L13-L88) set Cancun, Prague and Breakpoint to the same timestamp on each network.

| Network | Chain ID | Timestamp `T` | UTC |
| --- | ---: | ---: | --- |
| ONEchain mainnet | 612055 | 1780282800 | 2026-06-01 03:00 |
| ZoneZero | 612044 | 1778814000 | 2026-05-15 03:00 |

## Rationale

Separating execution from signing authority explains how the outgoing validators could authorize the block that installed their successors' keys.
The profile links each component to its own specification so clients can reproduce the network-specific installation and later upgrades.

## Backwards Compatibility

Replay requires the [historical registry](oip-21.md#installed-state).
Mainnet installed four proxies, while ZoneZero initially installed ValidatorSet and ValidatorSlash directly.
The original ZoneZero client also predates [explicit vote clearing at Breakpoint](../assets/oip-34/verification.md#historical-replay).
A [custom Breakpoint genesis](../assets/oip-34/verification.md#boundary-tests) starts with initialized contracts and has no installation block to replay.

## Test Cases

| Case | Expected result |
| --- | --- |
| Persistent contract executes `SELFDESTRUCT` to itself | Legacy execution clears its balance. Under EIP-6780 the contract and balance survive. |
| EIP-2537 fixtures under Breakpoint | Calls reach all seven addresses and match the expected state roots and gas usage. |
| Boundary at an epoch and a council period change | The outgoing snapshot authorizes the block. A pre-PoSA parent excludes a council election. |
| First PoSA epoch on each public network | The published pairs match the active set read from the parent. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9) defines the reference predicates and execution tables.
The [verification record](../assets/oip-34/verification.md) identifies the revisions used for historical replay and provides reproducible tests.

## Implementation and Activation

OIP-34 records the existing upgrade under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
On both networks, the [archived boundary](../assets/oip-34/verification.md#historical-replay) landed at `T` and its child at `T + 1`.

| Network | Breakpoint block | First PoSA block | First PoSA epoch |
| --- | ---: | ---: | ---: |
| ONEchain mainnet | 34,808,967 | 34,808,968 | 34,809,000 |
| ZoneZero | 29,365,581 | 29,365,582 | 29,365,800 |

The exact deployed binaries and minimum compatible releases remain unverified.
Registration schedules no activation.

## Security Considerations

Replay with the wrong contract revision can change the initializers and resulting state root.
Applications cannot rely on `SELFDESTRUCT` to revoke permissions across transactions.
A successful EIP-2537 operation alone does not establish signature validity.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
