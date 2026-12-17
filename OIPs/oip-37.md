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

This profile groups the changes that go-cross v1.5.0 selects at BreakpointBravo.
It connects header verification to offline penalty selection and system transaction checks.

## Motivation

A block producer and every verifier must reconstruct the same parent round, signer participation and expected penalty calls.
The same timestamp also changes the digest used for block identity and randomness.

## Specification

### Activation and Included Rules

BreakpointBravo is active when London is active, `breakpointBravoTime` is configured, and the block timestamp reaches that value.
The predicate is evaluated on the child.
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
The certificate rule changes header validation and the inputs to the existing slash call.
It adds no contract replacement or new system transaction type.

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

These timestamps describe client configuration.
Independent confirmation of the deployed clients, first activated blocks and governance decisions remains outstanding.
Operators and client maintainers must coordinate compatible releases before activation.
Full-state replay should cover activation together with a change of validator set.

## Security Considerations

Partial adoption can produce different block hashes or system transactions at the boundary.
Operators must agree on the activation timestamp, since it changes block hashes, random values, and block validity.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
