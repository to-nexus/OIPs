# OIP-37 Implementation Verification

This record supports [OIP-37](../../OIPs/oip-37.md).

## BreakpointBravo Checks on 2026-12-17

The [v1.5.0 presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go) configure `breakpointBravoTime` as `1794286800` for ZoneZero and `1797919200` for mainnet.
The [OIP-53 checks](../oip-53/verification.md) cover the new certificate, recent signer filter and optional-call checks with synthetic inputs.
The preset values establish only the configured times.

## Original Inspection

The 2026-10-29 inspection used [go-cross revision 4c0838f][baseline].

### Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [params/config.go][params-config-go] | The BreakpointBravo predicate, preset values, fork identifier inputs, and blob schedule mapping. |
| [consensus/istanbul/engine/engine.go][consensus-istanbul-engine-engine-go] | Digest selection and the omission check. |

## Verification Limits

No combined boundary replay was performed.
The original inspection did not run Go or Solidity tests.
No historical replay, network activation, deployed binary, or minimum release was verified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[params-config-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/config.go
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
