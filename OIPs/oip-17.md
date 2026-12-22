---
oip: 17
title: Adventure Hardfork
description: Included specifications, activation conditions, and compatibility boundaries of the Adventure hardfork.
author: ONEchain Contributors
status: Final
type: Meta
created: 2026-10-28
requires: 2, 3, 4, 5, 6, 7, 8, 9, 11
---

# OIP-17: Adventure Hardfork

## Abstract

Adventure adds fee-delegated transactions, native coin transfer logs, transient storage, and memory copying to ONEchain's Shanghai execution baseline.
It retains Istanbul consensus, fee accounting, and randomness.

## Motivation

An Ethereum fork name alone cannot tell clients which ONEchain rules to apply.
Adventure combines features with different activation conditions.
For example, Shanghai enables `PUSH0`, while Adventure enables `MCOPY`.

## Specification

### Scope and Dependencies

This profile covers Istanbul networks with the execution forks through London and Shanghai active, until a later fork supersedes the Adventure instruction table.
The linked instruction specifications apply subject to the activation conditions and ONEchain rules below.

| Enabled by Adventure | Behavior |
| --- | --- |
| [OIP-2](oip-2.md) | Type `0x07` fee-delegated dynamic fee transactions, including sender and payer authorization, gas payment, and receipts. Legacy, access-list, and dynamic-fee transactions remain valid. |
| [OIP-3](oip-3.md) | Protocol-generated logs and receipt commitments for qualifying native coin transfers across transaction types. |
| [EIP-1153][eip1153] and [EIP-5656][eip5656] | Transient storage (`TLOAD` and `TSTORE`) and memory copying (`MCOPY`). |

| Inherited rules | Behavior |
| --- | --- |
| Shanghai | [EIP-3651][eip3651] warm coinbase, [EIP-3855][eip3855] `PUSH0`, and [EIP-3860][eip3860] initcode limits and metering. |
| [OIP-9](oip-9.md) and [OIP-11](oip-11.md) | [EIP-3198][eip3198] `BASEFEE`, ONEchain's changes to [EIP-1559][eip1559], block gas limits, and execution fee credits. |
| [OIP-4](oip-4.md) and [OIP-5](oip-5.md) | Istanbul header and execution rules, including the differences from [EIP-4895][eip4895] withdrawals. |
| [OIP-6](oip-6.md) and [OIP-7](oip-7.md) | QBFT validator authorization, seals, voting, proposer selection, consensus messages, timeouts, and round changes. |
| [OIP-8](oip-8.md) | [EIP-4399][eip4399] `PREVRANDAO` with Istanbul's reveal and digest rules. |

### Activation and Fork Ordering

Let `n` and `t` be the executing block's number and timestamp, and let `T` be the configured `AdventureTime`.

```text
AdventureActive(n, t) = LondonActive(n) and T is configured and t >= T
```

An unset `AdventureTime` disables Adventure.
A value of `0` satisfies the timestamp condition from genesis, subject to London activation.
The first block satisfying the predicate uses the new rules.

A valid configuration must activate the prerequisite execution forks and set `ShanghaiTime` no later than `AdventureTime`.
The Adventure predicate itself does not check `ShanghaiTime`.
Clients must preserve Shanghai's instruction table and separate checks for coinbase warming, contract-creation transaction metering, and initcode size.

The reference client selects Istanbul block preparation independently of Adventure.
An [earlier client](oip-4.md#backwards-compatibility) required simultaneous Shanghai and Adventure activation to keep producing blocks.
Historical execution must evaluate the complete chain configuration.

### ONEchain Compatibility Rules

`SELFDESTRUCT` retains its legacy behavior until the [OIP-34 Cancun execution rules](oip-34.md#execution-rules) apply.

#### Fees and Gas Limits

OIP-9 governs the base fee parameters, bounds, and gas limit transitions.
An Istanbul header takes its gas limit from the configured transition or, if none specifies a limit, from its parent.

Under OIP-11, the configured beneficiary receives the full execution fee, including the base fee.
The execution coinbase receives it when no override is configured.
Fee delegation changes the payer and leaves the recipient and base fee calculation unchanged.

#### Randomness and Consensus

Opcode `0x44` returns `PREVRANDAO`, the Keccak-256 hash of the Istanbul header's `mixDigest`.
Adventure uses the authorized validator's ECDSA reveal under OIP-8.
[OIP-24](oip-24.md) later changes the reveal and digest derivation under PoSA.
The opcode provides no assurance of Beacon randomness or Beacon validator behavior.

#### Shanghai and Beacon Withdrawals

Adventure does not enable Beacon withdrawals.
In the Adventure-only profile, non-genesis Istanbul blocks must omit both the header's `withdrawalsRoot` and the body's withdrawals list.
When Shanghai is active at genesis, the reference client includes an empty withdrawal commitment and an empty list in the genesis block.
The empty list returns at Cancun under [OIP-33](oip-33.md).

#### Precompiles and Predeployed Contracts

Adventure retains the Berlin precompiles at `0x01` through `0x09`.
[OIP-18](oip-18.md) describes the genesis predeploys and reserved addresses.
OIP-3 uses the reserved CrossEx address for logs without requiring code there.
The reference client performs no Adventure-specific system-contract replacement or initialization.

### Related Interfaces

[OIP-13](oip-13.md) describes fee delegation over JSON-RPC and [OIP-16](oip-16.md) covers optional sponsorship.
Block validity depends on neither service availability nor sponsorship policy.

## Rationale

Following the [hardfork Meta document][eip7568] convention keeps each rule independently reviewable.
Separating Adventure's additions from inherited rules lets clients reproduce blocks where Shanghai and Adventure activate at different times.

## Backwards Compatibility

Adventure changes accepted transaction types, opcode execution, and receipt logs at activation.
Clients using different rules can disagree on block validity, state roots, receipt roots, and blooms.

Wallets and sponsoring services need OIP-2 support to construct sponsored transactions, and receipt consumers need OIP-3 support to interpret the additional logs.
Existing contracts can continue to use previously available instructions, subject to the adopted Shanghai gas and initcode rules.
Contracts targeting additional instructions or different execution semantics may be incompatible with Adventure.

## Test Cases

The [verification record](../assets/oip-17/verification.md#reproducing-the-tests) identifies the cases exercised with the [OIP-2 vector](../assets/oip-2/fee-delegation.json) and the release tests.
Boundary tests must use a configuration limited to the execution rules listed in this profile.

| Case | Expected result |
| --- | --- |
| `AdventureTime` unset, or `t < T`, with Shanghai active | Shanghai remains active. Type `0x07`, native transfer logs, `TLOAD`, `TSTORE`, and `MCOPY` remain disabled. |
| `t = T`, with all prerequisites active | Type `0x07`, qualifying native transfer logs, transient storage, and memory copying are active in that block. |
| London inactive | Adventure predicate is false, regardless of its timestamp setting. |
| Missing Shanghai configuration or `ShanghaiTime > AdventureTime` | Fork-order validation rejects the configuration for this profile. |
| Shanghai active before Adventure | Coinbase warming, `PUSH0` and initcode checks use Shanghai's predicate. The OIP-4 reference client continues to prepare Istanbul headers. |
| Reference-client block preparation at simultaneous Shanghai/Adventure activation | Keep Istanbul block preparation and nonzero difficulty. |
| Transient writes, nested reverts, static calls, and consecutive transactions | EIP-1153 ownership, rollback, write restrictions, gas, and transaction-scoped lifetime are preserved. |
| Overlapping and zero-length memory copies, with memory expansion | EIP-5656 results and gas agree with the upstream specification. |
| Same successful execution paid by sender or separate payer | Apply OIP-2 payment rules and the same fee recipient policy, without base fee burning. |
| Istanbul `PREVRANDAO` execution | Value agrees with the specified header-derived random value and the validated reveal path. |
| Genesis versus ordinary Adventure block | Preserve the genesis exception. Reject a withdrawals root or list in an ordinary Adventure-only block. |
| Replay across the activation boundary | Independent executions agree on state, receipts, logs, blooms, and block commitments. |

## Reference Implementation

The reference client is [go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).
The [implementation review](../assets/oip-17/verification.md#implementation-review) traces the activation predicates, instruction selection, transaction handling and Istanbul rules.

## Implementation and Activation

The [go-cross presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go) for ONEchain mainnet (`612055`) and ZoneZero (`612044`) set `londonBlock`, `shanghaiTime` and `adventureTime` to zero.
These settings enable Adventure from genesis in both presets.

On 2026-12-17, [archive RPC checks](../assets/oip-17/verification.md#archive-rpc-checks) confirmed a native transfer log in a mainnet legacy receipt and a ZoneZero type `0x07` receipt with a separate payer.
Calls at block 100 on both networks returned the expected result for `TSTORE`, `TLOAD` and `MCOPY`.
Local Istanbul tests checked these features immediately before and at activation.

The first activation block, minimum compatible release and deployed binaries remain unverified.

For future activations and historical deployment records, maintainers must identify the network, genesis hash, and authoritative chain configuration.
They must also record the activation decision, compatible client release, and boundary checks.
Node operators, validators, RPC providers, wallets and receipt consumers must coordinate any activation on a network where Adventure is inactive.

## Security Considerations

Different timestamp predicates, partial opcode adoption, or inconsistent execution configuration can produce consensus divergence.
Fee collection must preserve the distinction between the transaction sender, fee payer, execution coinbase, and configured beneficiary.
Assuming Ethereum base fee burning would change balances and state commitments.

Istanbul-derived `PREVRANDAO` must not be treated as an unbiased Beacon randomness source without examining its own threat model.
Shanghai-compatible execution must not enable unintended Beacon withdrawal credits or bypass Istanbul header validation.
Native transfer logs affect receipt commitments, so they must follow OIP-3's activation and rollback rules.

Changes to historical configuration require replay and compatibility checks before use with an existing chain database.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).

[eip1559]: https://eips.ethereum.org/EIPS/eip-1559
[eip3198]: https://eips.ethereum.org/EIPS/eip-3198
[eip3651]: https://eips.ethereum.org/EIPS/eip-3651
[eip3855]: https://eips.ethereum.org/EIPS/eip-3855
[eip3860]: https://eips.ethereum.org/EIPS/eip-3860
[eip1153]: https://eips.ethereum.org/EIPS/eip-1153
[eip5656]: https://eips.ethereum.org/EIPS/eip-5656
[eip4399]: https://eips.ethereum.org/EIPS/eip-4399
[eip4895]: https://eips.ethereum.org/EIPS/eip-4895
[eip7568]: https://eips.ethereum.org/EIPS/eip-7568
