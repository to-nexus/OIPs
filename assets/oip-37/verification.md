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
The [OIP-23 header checks](../oip-23/verification.md#archive-checks) verified the ZoneZero digest and parent certificate transition at the configured time.
The [OIP-24 vectors](../oip-24/verification.md#archive-checks) also verified the contract-visible `PREVRANDAO` values.
The [OIP-26 replay](../oip-26/verification.md#historical-replay) reproduced the roots at blocks 44,834,405–44,834,407 and three later mitigation blocks.
The sampled certificates had round zero.
Omission trials and a simultaneous rotation at Bravo, mainnet activation, deployed binaries and minimum releases remain unverified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[params-config-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/config.go
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
