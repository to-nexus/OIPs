---
oip: 37
title: BreakpointBravo Hardfork
description: Istanbul digest version 2, parent commit certificates, recent signer filtering and optional system call checks.
author: ONEchain Contributors
status: Final
type: Meta
created: 2026-10-29
requires: 26, 34, 35, 36, 53
---

# OIP-37: BreakpointBravo Hardfork

## Abstract

BreakpointBravo changes the Istanbul digest and uses parent commit certificates to select offline penalty targets.
A block must include each expected slash or mitigation call that would succeed.

## Motivation

Producers and verifiers need the same parent round and signer set to derive identical penalty calls.
They must also switch the digest used for block identity and randomness at the same height.

## Specification

### Activation and Included Rules

BreakpointBravo extends [Breakpoint](oip-34.md).
It applies when London is active, `breakpointBravoTime` is set and the child's timestamp is at least that value.
The reference client uses these network presets.

| Network | Chain ID | `breakpointBravoTime` | UTC |
| --- | --- | --- | --- |
| ZoneZero | 612044 | 1794286800 | 2026-11-10 05:00 |
| ONEchain mainnet | 612055 | 1797919200 | 2026-12-22 06:00 |

The following rules take effect together.

| Specification | Change |
| --- | --- |
| [OIP-35](oip-35.md) | Use digest version 2 on non-genesis blocks. Include epoch signer keys in the block hash and commit-signing hash. |
| [OIP-53](oip-53.md) | Require a certificate exactly when the parent was PoSA. Preserve it in both hashes and verify it with the parent's digest version and signing set. |
| [OIP-26](oip-26.md) | Derive missed proposers from the certified round and exclude recent signers by address. |
| [OIP-36](oip-36.md) | Reject a missing or mismatched `slashOffline` or `mitigate` transaction if the expected call succeeds in a trial. |

Both presets schedule [Osaka](oip-39.md#activation) at the same time.
The two forks have separate activation checks, but their shared timestamp enters the [fork identifier](oip-12.md#fork-identifier) only once.

## Rationale

Nodes can store different valid commits for the same parent hash.
The child certificate gives them the same evidence for reconstructing the slash call.
Testing each expected call at its execution point accounts for state changes earlier in the block.

## Backwards Compatibility

Replay earlier blocks with their original hashing and penalty rules.
Clients need both digest version 2 and certificate verification to validate the first Bravo child of a PoSA parent.
Bravo requires no contract replacement or new transaction type.

## Test Cases

| Case | Expected result |
| --- | --- |
| Last block before Bravo | Omit the certificate and use the pre-fork rules. |
| Bravo starts one block after a PoSA epoch | Verify the certificate with the original digest and outgoing keys. Verify the child with version 2 and the new keys. |
| Bravo child of a non-PoSA parent | Forbid a certificate. |
| Every missed proposer signed within the lookback window | Expect no slash call. |
| Expected slash or mitigation call is missing | Reject if its trial succeeds. Discard trial effects on either outcome. |
| Bravo and Osaka share a timestamp | Update the fork checksum once. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L13-L89) defines both presets.
The [verification record](../assets/oip-37/verification.md) covers block replay, validator rotation and fork identifiers.

## Implementation and Activation

OIP-37 records the ZoneZero upgrade under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archived blocks](../assets/oip-37/verification.md#zonezero-activation) show the first version 2 digest and parent certificate at block 44,834,406 (timestamp `1794286800`).
The first subsequent epoch, block 44,834,700, committed to its signer keys.

The mainnet timestamp above is a client preset.
Mainnet activation, deployed binaries and minimum compatible releases remain unverified.
Registration schedules no activation.

## Security Considerations

Disagreement over activation can split consensus by changing block hashes, random values and expected system transactions.
A matching fork identifier cannot establish that a peer implements both forks scheduled at the same timestamp.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
