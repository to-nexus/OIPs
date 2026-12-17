# OIP-36 Implementation Verification

This record supports [OIP-36](../../OIPs/oip-36.md).

## BreakpointBravo Checks on 2026-12-17

The [v1.5.0 finalization path](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go) skips the slash call when the signer filter leaves no targets.
The [OIP-53 checks](../oip-53/verification.md) exercise target filtering and optional-call omission in separate tests.

## Original Inspection

The 2026-10-29 inspection used [go-cross revision 4c0838f][baseline].

### Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [consensus/istanbul/engine/engine.go][consensus-istanbul-engine-engine-go] | Optional system call handling, the BreakpointBravo condition, and trial execution with snapshot revert. |
| [consensus/istanbul/engine/consensus_test.go][consensus-istanbul-engine-consensus-test-go] | Existing omission cases. |

## Verification Limits

No omission or trial-rollback case was replayed at an activation boundary.
The original inspection did not run Go or Solidity tests.
No historical replay, network activation, deployed binary, or minimum release was verified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
[consensus-istanbul-engine-consensus-test-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/consensus_test.go
