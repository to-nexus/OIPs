# OIP-12 Implementation Verification

The original [OIP-12](../../OIPs/oip-12.md) checks used [go-cross revision 4c0838f][baseline].
The fork identifier and encoding vectors were computed on 2026-10-28, and the tests below were run on 2026-10-29.

## Implementation Sources

- [Protocol versions, messages, and packets](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/protocols/eth/protocol.go).
- [Status handshake](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/protocols/eth/handshake.go).
- [Message handlers and body serving](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/protocols/eth/handlers.go).
- [Block propagation and fetcher integration](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/handler.go).
- [Synchronization target selection](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/sync.go).
- [Fork identifier](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/forkid/forkid.go).
- [Node record entry and discovery filters](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/protocols/eth/discovery.go).

## Existing Regression Tests

The following tests passed in an isolated source snapshot of the reference revision:

| Package | Tests | Checked behavior |
| --- | --- | --- |
| [eth/protocols/eth][eth-tests] | `TestHandshake68` | Status exchange carrying the local total difficulty, and rejection of a mismatched protocol version, network ID, genesis, or fork identifier. |
| [eth/protocols/eth][eth-tests] | `TestGetBlockBodies68`, `TestHandleNewBlock` | Block body serving and handling of a propagated `NewBlock` message. |
| [core/forkid][forkid-tests] | `TestCreation`, `TestValidation`, `TestEncoding`, `TestTimeBasedForkInGenesis` | EIP-2124 identifier construction, filtering, and encoding with upstream network configurations, including forks at or before the genesis time. |

To repeat these tests from a checkout of the reference revision:

```sh
go test ./eth/protocols/eth ./core/forkid -run '^(TestHandshake68|TestGetBlockBodies68|TestHandleNewBlock|TestCreation|TestValidation|TestEncoding|TestTimeBasedForkInGenesis)$' -count=1
```

## Vectors

The fork identifiers for the mainnet and ZoneZero presets, the filter results, and the body encodings in the proposal were computed with the reference client's fork identifier and RLP code in a temporary program.
The program also confirmed that a decoder with only the three upstream body fields rejects a body carrying the sidecar element.
Because the vectors come from the reference code, they are not an independent implementation check.

The statement that upstream go-ethereum v1.16.9 sends a zero total difficulty was checked against the upstream `StatusPacket68` construction, which leaves the field unset.

## Browser Transaction Checks on 2026-12-17

When offered `eth/68`, `webtx/1` and `istanbul/100` over WebTransport, the [OIP-59 server](../oip-59/verification.md#local-webtransport-checks) selected only `webtx/1` and accepted a signed transaction without `eth` Status.

## Peer Admission on 2026-12-18

The [OIP-28 peer checks](../oip-28/verification.md#local-peer-checks) exercised the go-cross v1.5.0 `eth/68` handshake over local RLPx connections.
Admitted peers exchanged Status, while the rejecting side performed no Status read or write.

## Verification Limits

The original `eth/68` checks did not connect to a live peer, test multi-node propagation or synchronize across forks.
The informative reference values for peer counts, timers, and discovery were inspected in source but not exercised.
No network activation, deployed binary, or minimum release was verified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[eth-tests]: https://github.com/to-nexus/go-cross/tree/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/protocols/eth
[forkid-tests]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/forkid/forkid_test.go
