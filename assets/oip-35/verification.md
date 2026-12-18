# OIP-35 Implementation Verification

This record supports [OIP-35](../../OIPs/oip-35.md).

## BreakpointBravo Checks on 2026-12-17

The [OIP-53 vector](../oip-53/verification.md#signed-test-vector) paired an original-prefix parent with a version 2 child.
The [v1.5.0 filter](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go) cleared the child's seals and bitset while retaining the certificate in position nine.

## Original Inspection

The 2026-10-29 inspection used [go-cross revision 4c0838f][baseline].

### Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [core/types/istanbul.go][core-types-istanbul-go] | Digest prefixes and filtered-header hashing under both digest versions. |
| [consensus/istanbul/engine/engine.go][consensus-istanbul-engine-engine-go] | Digest selection by the BreakpointBravo predicate and the genesis prefix. |
| [params/config.go][params-config-go] | The BreakpointBravo predicate and fork identifier inputs. |

### Calculation Checks

The prefix bytes `Cross Istanbul. ` and `Cross Istanbul.2` were checked by hand.
These are arithmetic checks, not output from running the reference client.

## Verification Limits

The original inspection did not run Go or Solidity tests.
The [OIP-23 checks](../oip-23/verification.md#archive-checks) verified the original prefix on ZoneZero block 44,834,405 and version 2 on its child.
The [OIP-24 vectors](../oip-24/verification.md#archive-checks) reproduce the PoSA digests and `PREVRANDAO` at ZoneZero blocks 44,834,405–44,834,407.
The [OIP-26 replay](../oip-26/verification.md#historical-replay) reproduced the state and receipt roots of those three blocks.
Non-PoSA vectors, mainnet activation and replay, deployed binaries and minimum releases remain unverified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[core-types-istanbul-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/types/istanbul.go
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
[params-config-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/config.go
