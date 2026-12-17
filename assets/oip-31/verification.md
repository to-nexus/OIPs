# OIP-31 Implementation Verification

The original [OIP-31](../../OIPs/oip-31.md) inspection used [go-cross revision 4c0838f][baseline] on 2026-10-29.

## Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [core/state_processor.go][core-state-processor-go] | The parent-hash call before ordinary transactions and its error handling. |
| [miner/worker.go][miner-worker-go] | The same call during block assembly. |
| [contracts/upgrade.go][contracts-upgrade-go] | Installation of the history runtime during finalization. |
| [params/protocol_params.go][params-protocol-params-go] | History address, window, and runtime. |
| [params/config.go][params-config-go] | The boundary predicate that is false for a fork active at genesis. |

## Archive Checks

The [OIP-21 archive checks](../oip-21/verification.md#archive-rpc-checks) on 2026-12-17 compared the history runtime and two ring slots on mainnet and ZoneZero.
At the Prague boundary the runtime appeared with both slots empty.
The next block stored the boundary block's hash and left its parent's slot empty.

## Verification Limits

The first Prague block was not reproduced from an actual parent state.
The archive reads did not test transaction-visible queries or ring wraparound.
The source comparison used go-ethereum v1.16.9 and the cited EIP text.
No upstream conformance tests ran, and deployed binaries and minimum releases remain unverified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[core-state-processor-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/state_processor.go
[miner-worker-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/miner/worker.go
[contracts-upgrade-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/contracts/upgrade.go
[params-protocol-params-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/protocol_params.go
[params-config-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/config.go
