# OIP-39 Implementation Verification

The original [OIP-39](../../OIPs/oip-39.md) inspection used [go-cross revision 4c0838f][baseline] on 2026-10-29.

## Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [params/config.go][params-config-go] | The Osaka predicate, fork order, and preset values. |
| [core/vm/jump_table.go][core-vm-jump-table-go] | Osaka instruction table inheritance. |
| [core/vm/eips.go][core-vm-eips-go] | CLZ definition. |
| [core/vm/contracts.go][core-vm-contracts-go] | MODEXP bounds and pricing, P-256, the Osaka precompile map with `0xc0`, and map precedence. |
| [params/protocol_params.go][params-protocol-params-go] | Gas constants and the block size limit. |
| [core/block_validator.go][core-block-validator-go] | The EIP-7934 block size check. |
| [consensus/misc/eip4844/eip4844.go][consensus-misc-eip4844-eip4844-go] | The Osaka blob schedule entry and the Istanbul EIP-7918 exclusion. |
| [internal/ethapi/api.go][internal-ethapi-api-go] | Sidecar version selection after Osaka. |

## Validator Registration Checks on 2026-12-17

With both forks active, the [go-cross v1.5.0 Osaka map](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go) took precedence.
[OIP-55 tests](../oip-55/verification.md#local-evm-integration) checked registration, signer rotation and the `154000` gas cost for 176 bytes.

## Precompile Checks on 2026-12-18

The [OIP-27 EVM tests](../oip-27/verification.md#local-evm-tests) checked the complete active and warm address sets with and without Breakpoint.
The [archive calls](../oip-27/verification.md#archive-checks) confirmed that ZoneZero switched to the Osaka prices for one and two keys at block 44,834,406.
The [v1.5.0 presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L33-L89) set both Osaka timestamps that were unset at `4c0838f`.

## Blob Checks on 2026-12-18

Revision `4c0838f` had a separate Osaka blob entry with the same defaults as Prague.
In v1.5.0, both public presets continue to select Prague at Osaka.
The [OIP-32 tests](../oip-32/verification.md#local-tests) checked the unchanged excess formula, the transaction limit and the different sidecar versions produced by filling and signing.
The [archive probes](../oip-32/verification.md#archive-checks) returned a blob base fee of 1 wei per blob gas immediately before and at ZoneZero block 44,834,406.

## Transaction Gas Limit Checks on 2026-12-21

The [OIP-38 tests](../oip-38/verification.md#block-assembly-and-import) checked all six ordinary transaction types immediately before and at Osaka.
[Archive calls and replay](../oip-38/verification.md#archive-checks) showed the estimation cap at ZoneZero block 44,834,406 and preserved the reward transaction on both sides of activation.

## Verification Limits

The original inspection at `4c0838f` did not run Go or Solidity tests.
The EIP comparison used go-ethereum v1.16.9 source and the cited EIPs without running upstream conformance tests.
The two replayed blocks contained no ordinary transaction above the cap.
Activation of the other Osaka changes, deployed binaries and minimum releases remain unverified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[params-config-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/config.go
[core-vm-jump-table-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/vm/jump_table.go
[core-vm-eips-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/vm/eips.go
[core-vm-contracts-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/vm/contracts.go
[params-protocol-params-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/protocol_params.go
[core-block-validator-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/block_validator.go
[consensus-misc-eip4844-eip4844-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/misc/eip4844/eip4844.go
[internal-ethapi-api-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/internal/ethapi/api.go
