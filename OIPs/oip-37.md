---
oip: 37
title: BreakpointBravo Hardfork
description: Istanbul digest version 2, parent commit certificates, recent signer filtering and optional system call checks.
author: ONEchain Contributors
status: Draft
type: Meta
created: 2026-10-29
requires: 26, 34, 35, 36, 53
---

# OIP-37: BreakpointBravo Hardfork

## Abstract

BreakpointBravo changes the Istanbul digest and uses parent commit certificates to determine which offline penalties a block must include.

## Motivation

Producers and verifiers need the same parent round and signer set to derive identical penalty calls.
They must also switch the digest used for block identity and randomness at the same height.

## Specification

### Activation and Included Rules

For a child block, BreakpointBravo requires London and a timestamp at or above the configured `breakpointBravoTime`.
The following values come from the [v1.5.0 network presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go).

| Network | Chain ID | `breakpointBravoTime` | UTC |
| --- | --- | --- | --- |
| ZoneZero | 612044 | 1794286800 | 2026-11-10 05:00 |
| ONEchain mainnet | 612055 | 1797919200 | 2026-12-22 06:00 |

This profile extends [OIP-34](oip-34.md).

| Specification | Change |
| --- | --- |
| [OIP-35](oip-35.md) | Select digest version 2 on non-genesis blocks and commit to epoch signer keys. |
| [OIP-53](oip-53.md) | Require a parent commit certificate exactly when the parent was PoSA. Preserve it in both filtered hashes. |
| [OIP-26](oip-26.md) | Use the certified round and exclude recent commit signers from the offline targets. |
| [OIP-36](oip-36.md) | Reject omission of an expected slash or mitigation transaction whose trial succeeds. |

The timestamp enters the EIP-2124 fork identifier of [OIP-12](oip-12.md).
The certificate changes the inputs to the existing slash call without replacing contracts or adding a transaction type.

## Rationale

The child hash binds the round and signer set used to reconstruct penalties.
The omission check then tests the exact call derived from that data against the current execution state.

## Backwards Compatibility

The [earlier client at `4c0838f`](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) implemented digest version 2 and the omission check without the parent certificate.
It cannot validate this profile at the same activation boundary.
Retain the pre-fork hashing and penalty rules before the configured time.

## Test Cases

| Case | Expected result |
| --- | --- |
| Last block before Bravo | Omit the certificate and use the pre-fork rules. |
| First Bravo child of a PoSA parent with the old digest | Verify the parent with its old digest and the child with version 2. |
| Bravo child of a non-PoSA parent | Forbid a certificate. |
| Every missed proposer signed within the lookback window | Expect no slash call. |
| A slash call with the filtered targets would succeed | Reject omission. |

## Reference Implementation

The reference is [go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).

- [Fork predicates](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go)
- [Certificate validation and finalization](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go)
- [Penalty selection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go)

See the [verification record](../assets/oip-37/verification.md) for the scope of the checks.

## Implementation and Activation

[Archived ZoneZero headers](../assets/oip-35/verification.md#archive-checks) show the version 2 digest and parent certificate starting at block 44,834,406.
At epoch block 44,834,700, both the block hash and the commit-signing hash covered the signer keys.
[Block replay](../assets/oip-36/verification.md#historical-replay) reproduced the roots across this boundary and rejected local copies of three later blocks with successful mitigation removed.
A [local import test](../assets/oip-53/verification.md#validator-rotation) covered Bravo activation at a validator rotation and one block later.
The full profile, mainnet activation, deployed versions and governance decisions remain unverified.
Operators and client maintainers must coordinate compatible releases before activation.

## Security Considerations

Disagreement over activation can split consensus by changing block hashes, random values and expected system transactions.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
