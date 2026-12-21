# OIP-37 Implementation Verification

This record supports [OIP-37](../../OIPs/oip-37.md).

## BreakpointBravo Checks on 2026-12-17

The [v1.5.0 presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go) set `breakpointBravoTime` to `1794286800` on ZoneZero and `1797919200` on mainnet.
[OIP-53](../oip-53/verification.md) tested certificates, recent signers and optional calls with synthetic inputs.

## Original Inspection

The 2026-10-29 inspection used [go-cross revision 4c0838f][baseline].

### Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [params/config.go][params-config-go] | The BreakpointBravo predicate, preset values, fork identifier inputs, and blob schedule mapping. |
| [consensus/istanbul/engine/engine.go][consensus-istanbul-engine-engine-go] | Digest selection and the omission check. |

## Verification Limits

The original inspection did not run Go or Solidity tests.
The [OIP-35 checks](../oip-35/verification.md#archive-checks) verified the ZoneZero digest transition, parent certificate and contract-visible `PREVRANDAO`.
Swapping epoch keys preserved both hashes at block 44,834,400 and changed both at 44,834,700.
Mainnet block 52,108,200 still used the original filter.
The [OIP-26 replay](../oip-26/verification.md#historical-replay) reproduced the roots at blocks 44,834,405–44,834,407 and three later mitigation blocks.
The sampled certificates had round zero.
The [OIP-36 checks](../oip-36/verification.md#historical-replay) removed mitigation from copies of those three later blocks.
All three failed the omission check before the council update.
The [OIP-53 import test](../oip-53/verification.md#validator-rotation) covered a simultaneous rotation on a synthetic chain.
The ZoneZero transition fell between epochs.
Mainnet activation, deployed binaries and minimum releases remain unverified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[params-config-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/config.go
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
