---
oip: 4
title: Istanbul Chains Without the Merge Transition
description: ONEchain activates execution upgrades while retaining Istanbul header validation, block production and finality.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-28
---

# OIP-4: Istanbul Chains Without the Merge Transition

## Abstract

ONEchain adopts Shanghai and later execution upgrades without the proof-of-stake transition defined by [EIP-3675](https://eips.ethereum.org/EIPS/eip-3675).
Istanbul validators continue to produce and finalize blocks with difficulty `1`.
The EVM uses post-merge instruction semantics, including `PREVRANDAO`.

## Motivation

Ethereum execution clients normally rely on a separate consensus layer to authorize post-merge blocks.
ONEchain has no beacon chain.
Using the Ethereum header checks after Shanghai could admit a block without Istanbul seals, while waiting for the Merge to enable Shanghai could leave execution features disabled.

## Specification

### Conventions and Scope

An *Istanbul chain* has an `istanbul` consensus section in its chain configuration.
The ONEchain networks covered here have London active from genesis.
`TD(B)` is the sum of header difficulties from genesis through block `B`.
`TTD` is the configured `terminalTotalDifficulty`.

This specification covers consensus engine selection, execution fork activation and the EVM block context.
Individual upgrades define their header fields and system operations.
Validator selection, seal formats, the derivation of `mixDigest` and the peer synchronization protocol are outside this scope.

### No Proof-of-Stake Transition

An Istanbul chain MUST NOT perform the transition defined by EIP-3675.
There is no terminal proof-of-work block.
Istanbul consensus determines block validity, finality and the canonical chain.

Every header, including genesis, MUST have difficulty `1`.
Consequently, `TD(B) = number(B) + 1`.
The chain configuration MUST define `TTD` above the total difficulty of any block the network can produce.
Both ONEchain presets use `2^63 - 1` (`9223372036854775807`).

### Header Validation

Clients MUST apply Istanbul header validation on every import path, including announcements, header and body synchronization, and direct block insertion.
They MUST reject a header with difficulty other than `1`, including `0`, before accepting or executing the block.
A header's difficulty, timestamp or total difficulty MUST NOT select Ethereum proof-of-stake validation.

Clients MUST finalize blocks under Istanbul rules.
They MUST NOT substitute Ethereum post-merge finalization.
The active execution upgrades determine the required base fee, withdrawals root, blob gas fields, parent beacon block root and requests hash.

### Upgrade Activation

An execution upgrade scheduled by timestamp activates when its block-number and timestamp conditions are met.
An unset activation time disables that upgrade.
Istanbul chains do not need a Merge transition to satisfy these predicates.

For example, Shanghai is active at block `n` with timestamp `t` exactly when London is active at `n`, `shanghaiTime` is configured and `t >= shanghaiTime`.
Cancun, Prague and Osaka use their respective timestamps with the same London prerequisite.

### Execution Context

The EVM MUST use post-merge instruction semantics on every block in this profile.
Opcode `0x44` executes `PREVRANDAO` and returns `keccak256(mixDigest)` over the header's 32-byte digest.
[EIP-4399](https://eips.ethereum.org/EIPS/eip-4399) returns the field directly on Ethereum.

### Block Production

Producers MUST prepare and seal Istanbul headers with difficulty `1` across execution upgrades.
They MUST NOT switch to Ethereum post-merge block production when Shanghai activates.
The Istanbul consensus configuration selects the engine independently of Adventure activation.

## Rationale

Constant difficulty makes total difficulty predictable and keeps Istanbul headers distinct from Ethereum's zero-difficulty headers.
An unreachable `TTD` satisfies the client's configuration check and keeps its mining and synchronization paths below the transition threshold.

Separate engine and execution predicates let validators enforce Istanbul seals while contracts use the scheduled instruction set.
Hashing the entire `mixDigest` prevents its fixed 16-byte prefix from appearing unchanged in the high half of `PREVRANDAO`.

## Backwards Compatibility

At [go-cross revision `4c0838f`](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/beacon/consensus.go), Shanghai without Adventure selected Ethereum post-merge preparation.
Both network presets activate Shanghai and Adventure together, avoiding that interval.
The [v1.4.2 wrapper](https://github.com/to-nexus/go-cross/blob/68428b46ce976235eef9000a1b84f7ed1e03e43e/consensus/beacon/consensus.go) and v1.5.0 select Istanbul directly.

Enforcing Istanbul validation on every import path preserves blocks already finalized by Istanbul validators.
Tools must account for increasing total difficulty and the hash applied to `mixDigest`.
Introducing a reachable `TTD`, removing Istanbul or adopting a consensus transition would require a separate proposal.

## Test Cases

| Case | Expected result |
| --- | --- |
| Genesis and valid Istanbul blocks | Difficulty `1` and total difficulty equal to height plus one. |
| Difficulty `0` or `2` on an otherwise valid header | Reject the header and block. |
| Ethereum post-merge header alone or after a valid Istanbul header | Reject it even if it passes Ethereum post-merge checks. |
| Shanghai active from genesis | Shanghai instructions, including `PUSH0`, are available from genesis. |
| Before, at and after Shanghai with Adventure simultaneous, delayed or disabled | Keep Istanbul preparation and validation. Enable `PUSH0` at Shanghai. |
| Cancun time unset | Cancun remains inactive. |

The following vector isolates the EVM conversion of a digest with the original `Cross Istanbul. ` prefix.

```text
mixDigest  = 0x43726f737320497374616e62756c2e200123456789abcdef0123456789abcdef
PREVRANDAO = 0x8a0657ff121883007437d73266604532ec282b3434f6719c66eb914f8ed66fff
```

The [additional tests](../assets/oip-4/istanbul_test.go) run alongside the release tests using the [reproduction instructions](../assets/oip-4/verification.md#reproducing-the-tests).

## Reference Implementation

The reference client is [go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).

- [Engine construction](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/ethconfig/config.go) and [Istanbul routing](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/beacon/consensus.go)
- [Header validation and preparation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go) and [block import](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/blockchain.go)
- [Execution fork predicates](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go) and [network presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go)
- [Block context](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/evm.go) and [instruction selection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/evm.go)

## Implementation and Activation

OIP-4 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
The ONEchain mainnet (`612055`) and ZoneZero (`612044`) presets set `londonBlock`, `shanghaiTime` and `adventureTime` to zero.
On 2026-12-17, [live checks](../assets/oip-4/verification.md#live-rpc-checks) confirmed the expected difficulty and total difficulty at sampled heights on both networks and the `PREVRANDAO` result at one height per network.

The [verification record](../assets/oip-4/verification.md) covers implementation review, release tests and their limits.
The first deployment of each client change and the historical activation schedule remain unverified.
Registration schedules no fork.

## Security Considerations

An Ethereum post-merge header can pass checks that assume an external consensus layer has authorized the block.
Istanbul clients must verify the header and seals before handing a block to storage routines that trust their callers.

A reachable `TTD` could halt sealing and interrupt synchronization.
Peers can advertise arbitrary total difficulty, so clients must verify the underlying headers before trusting a claimed chain.

The unpredictability and bias resistance of `PREVRANDAO` depend on Istanbul's digest construction.
Contracts cannot assume the security properties of beacon chain RANDAO.

## References

- [EIP-650: Istanbul Byzantine Fault Tolerance](https://eips.ethereum.org/EIPS/eip-650).
- [EIP-3675: Upgrade consensus to Proof-of-Stake](https://eips.ethereum.org/EIPS/eip-3675).
- [EIP-4399: Supplant DIFFICULTY opcode with PREVRANDAO](https://eips.ethereum.org/EIPS/eip-4399).

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
