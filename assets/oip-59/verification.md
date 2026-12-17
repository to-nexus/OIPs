# OIP-59 Implementation Verification

These checks support [OIP-59](../../OIPs/oip-59.md) and were performed on 2026-12-17.

## Source Revisions

The checks used go-cross [1c8d07292](https://github.com/to-nexus/go-cross/commit/1c8d072921ba5b1b12e88857f20f2d95926fa9a3) on the local `feature/upstream-v1.17.11` branch.
No local release tag or remote-tracking branch contained this commit at verification time.
The source links identify the checked Git objects and may require access to that development history.
[go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9) has neither `eth/protocols/webtx` nor the WebTransport listener.

| Sources at the development revision | Finding |
| --- | --- |
| [Flags](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/cmd/utils/flags.go), [node defaults](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/node/defaults.go), [P2P configuration](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/config.go) and [server](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/server.go) | Explicit QUIC listener configuration, separate connection budgets, inbound attempt history and source-IP cooldown. |
| [Certificates](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/quic/cert.go), [listener](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/quic.go), [transport](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/transport_quic.go) and [stream](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/quic/conn.go) | Certificate hashes in `qh`, unrestricted origin check, capability selection, random browser ID, unframed RLP handshake and Snappy frames. |
| [Protocol filtering](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/protocol.go), [peer](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/peer.go) and [disconnect reasons](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/peer_error.go) | Browser sessions select browser-enabled handlers only. A normal handler return maps to `DiscQuitting`. |
| [Handler setup](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/eth/handler.go), [permission checker](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/eth/protocols/eth/permission.go), [Istanbul backend](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/consensus/istanbul/backend/backend.go) and [eligibility cache](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/consensus/istanbul/engine/consensus.go) | The adapter queries the current header. A nil header yields `(false, nil)`. Snapshot members qualify directly. PoSA lookups for nonmembers can reuse a positive or negative result for one minute across heads. |
| [Protocol registration](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/eth/backend.go) and [webtx handler](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/eth/protocols/webtx/webtx.go) | The first denial returns `DiscUselessPeer`. A denial at submission returns `ErrNotAccepted` for every item without calling the underlying pool. |
| [Raw lists](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/rlp/raw.go), [transaction encoding](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/core/types/transaction.go), [pool](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/core/txpool/txpool.go) and [validation](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/core/txpool/validation.go) | The handler decodes all transactions before calling `Add(txs, false)`. The pool preserves input order when collecting errors from subpools. Type and fee payer checks still apply. |

The [preceding handler](https://github.com/to-nexus/go-cross/blob/aa3bc8d01d8d204dee05658d92a5a9e3733f177a/eth/protocols/webtx/webtx.go) treated a submission-time policy refusal as an unmapped error, code `8`.
Revision `1c8d07292` maps that refusal to `7` and exempts it from the longer cooldown.
Ordinary pool errors with code `7` and already-known transactions still trigger the subprotocol error path.

## Reference Tests

Run from the go-cross development revision with its Go modules available and loopback UDP permitted.

```sh
go test -mod=readonly -count=1 -v \
  ./eth/protocols/webtx ./eth/protocols/eth ./eth \
  ./consensus/istanbul/backend ./consensus/istanbul/engine ./p2p \
  -run '^Test(Browser.*|TxResultCodeFeePayerFunds|Backend_IsValidatorAt|Engine_QueryEligibleValidator|QUICListenerAccept|ServerQUICListen|QUICTransport|ENRBrowserID|PenalizeBrowser)$'
```

All 13 top-level tests passed with Go 1.27.1 on darwin/arm64.
The first run could not bind UDP for the three QUIC tests in the sandbox.
The unchanged command passed with loopback access.

| Tests | Coverage |
| --- | --- |
| Four [webtx tests](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/eth/protocols/webtx/webtx_test.go) | Successful and invalid transactions, wrapped payer errors and refusal without a penalty. |
| [BrowserAllowed](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/eth/protocols/eth/permission_test.go) and [BrowserTxPoolRechecksRole](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/eth/handler_permission_test.go) | Absent checker, nonvalidator, validator, failed lookup and role change before insertion. |
| [Backend eligibility](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/consensus/istanbul/backend/backend_test.go) and [contract queries](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/consensus/istanbul/engine/consensus_test.go) | Snapshot membership, unknown address, missing snapshot, direct StakeHub result and fallback lookups. |
| Five [P2P tests](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/quic_test.go) | Listener, ENR entries, browser capability filtering, synthetic identity and disconnects that warrant a cooldown. |

## Local WebTransport Checks

A temporary Go test started a go-cross node with discovery and outbound dialing disabled on `127.0.0.1`.
It used a fresh synthetic genesis with chain ID `612055`, Adventure enabled at genesis, a funded sender and no Istanbul permission checker.
A Go WebTransport client checked the server certificate against the first digest in `qh` and opened a new session for each case.
Offering `"eth/68", "webtx/1", "istanbul/100"` selected only `webtx/1`.

All nine cases passed against the node's transaction pool.
`W` and `S` are the wrapper and sender bytes in the [OIP-2 vector](../oip-2/fee-delegation.json).
The first seven cases shared a node with a funded payer.
The last two shared a second node with no payer funds.
The last column gives the reason inside the base protocol Disconnect frame.

| Submission | Observed result payload and pool state | Disconnect |
| --- | --- | --- |
| `[W]` | `c2c180`. The pool returned the exact wrapper bytes under the shared hash. | `0x08` |
| Repeat `[W]` | `c2c101`. Already known. | `0x10` |
| `[S]` | `c2c101`. The pool still held `W`. | `0x10` |
| Empty list | `c0`. | `0x08` |
| Send the response code as the request | No result. | `0x02` |
| Send `c101` as the decompressed request | No result. | `0x02` |
| No request for ten seconds | No result. | `0x0b` |
| `[W]` with no payer funds | `c2c105`. The pool had no entry at the shared hash. | `0x10` |
| `[W, S]` with no payer funds | `c4c105c180`. The pool held exactly `S` at the shared hash. | `0x10` |

## In-Process Protocol Checks

A separate temporary test exercised the handler from `Ethereum.Protocols()` over `p2p.MsgPipe` with a controlled local eligibility checker and a recording pool.
All eleven cases passed.

- Initial eligibility and an initial lookup error each returned `DiscUselessPeer` before reading a submission.
- Eligibility becoming true and a lookup error on the second check each returned code `7` for every item with zero calls to the recording pool and a normal handler return.
- Nine injected outcomes produced `d2c180c101c102c103c104c105c106c107c108`, the ordered result list for codes 0 through 8.
  A separate `ErrUnderpriced` case returned `c2c107` and `DiscSubprotocolError`.
- Sixteen items and a 262,144-byte encoded list each reached the recording pool.
  Seventeen items, a 262,145-byte list and a malformed second item each stopped the entire request before pool admission.

## Verification Limits

The repeatable command runs the reference tests only.
The two additional test groups used a temporary Go overlay.
The size checks measure protocol decoding independently of the pool's per-transaction limits.
The loopback tests used a Go client and synthetic state without live validator transitions, block production or propagation.
Browser APIs, public endpoints, non-LAN throttling, certificate rotation and cache expiry were not exercised end to end.
