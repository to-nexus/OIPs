# OIP-24 Implementation Verification

This record describes source inspection performed against [go-cross revision 4c0838f][baseline].
It is supporting evidence for [OIP-24](../../OIPs/oip-24.md), not a definition of protocol requirements or proof of network activation.
The source was inspected on 2026-10-29.

## Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [consensus/istanbul/engine/engine.go][consensus-istanbul-engine-engine-go] | Reveal payload, BLS reveal verification, and parent mixing. |
| [core/types/istanbul.go][core-types-istanbul-go] | The original digest prefix. |
| [core/evm.go][core-evm-go] | The EVM random value derived from the mix digest. |

## Calculation Checks

The signed payload `0x010956d7`, the prefix bytes, and the XOR mixing example in the proposal were checked by hand.
These are arithmetic checks, not output from running the reference client.

## Verification Limits

The original inspection did not run Go or Solidity tests.
The [OIP-23 archive checks](../oip-23/verification.md#archive-checks) verified the ECDSA and BLS proposer reveals and mix digests on either side of PoSA activation.
They did not execute `PREVRANDAO` or identify deployed binaries or minimum releases.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
[core-types-istanbul-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/types/istanbul.go
[core-evm-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/evm.go
