# OIP-35 Implementation Verification

This record supports [OIP-35](../../OIPs/oip-35.md).

## BreakpointBravo Checks on 2026-12-17

The [v1.5.0 filter](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go) retains the nested certificate when clearing the current header's seals and bitset.
The [OIP-53 vector](../oip-53/verification.md#signed-test-vector) checks an original-prefix parent and a version 2 child with nine filtered elements.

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

Full digest and PREVRANDAO vectors across the activation boundary remain outstanding.
The original inspection did not run Go or Solidity tests.
No historical replay, network activation, deployed binary, or minimum release was verified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[core-types-istanbul-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/types/istanbul.go
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
[params-config-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/config.go
