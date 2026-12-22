# OIP-59 Implementation Verification

Checks on 2026-12-21 compared [OIP-59](../../OIPs/oip-59.md) with a local go-cross development build.
Both a Go client and Chrome submitted signed transactions to an isolated node.
These checks establish local interoperability only.

## Source Revisions

The checks used go-cross `1c8d072921ba5b1b12e88857f20f2d95926fa9a3` from the local `feature/upstream-v1.17.11` branch.
No local release tag or remote-tracking branch contained that revision at verification time.
At the time of the checks, [main and v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9) pointed to the same revision.
Neither that revision nor the [dev snapshot](https://github.com/to-nexus/go-cross/commit/fa9f14e715f79df0f56ef8fc3272f2f32ba421bf) contained `eth/protocols/webtx` or `p2p/quic.go`.

| Source at the development revision | Finding |
| --- | --- |
| `cmd/utils/flags.go`, `node/defaults.go`, `p2p/server.go` | QUIC requires an explicit listener. Browser peers have separate connection limits. Non-LAN attempts and penalties use the source IP. |
| `p2p/quic/cert.go`, `p2p/quic.go` | The ENR includes current and next certificate hashes. The listener accepts any origin and parses the CONNECT header before upgrading. |
| `p2p/transport_quic.go`, `p2p/quic/conn.go`, `p2p/protocol.go`, `p2p/peer.go` | Only browser-enabled protocols participate. The server sends an unframed RLP list, assigns a random ID and enables Snappy for subsequent frames. |
| `eth/handler.go`, `eth/protocols/eth/permission.go` | The checker queries the local node's status at the current header. A missing header yields `(false, nil)`. A lookup error denies browser access. |
| `consensus/istanbul/backend/backend.go`, `consensus/istanbul/engine/consensus.go` | Snapshot members qualify directly. For nonmembers the PoSA cache can reuse a positive or negative result by address for one minute across heads. |
| `eth/backend.go`, `eth/protocols/webtx/webtx.go` | The handler checks eligibility before reading. Only a fully decoded batch reaches the second check. A late denial bypasses the pool and returns `ErrNotAccepted` for each item. |
| `core/types/transaction.go`, `core/txpool/txpool.go`, `core/txpool/validation.go` | The ordinary pool checks the signed transaction and payer balance. `Add(txs, false)` returns errors in input order. |

The preceding revision `aa3bc8d01` reported a submission-time policy refusal as code `8`.
The tested revision reports `7` and exempts that refusal from the five-minute cooldown.
Ordinary pool errors mapped to `7` and already-known transactions still trigger `DiscSubprotocolError`.

## Reference Tests

Run from the go-cross development revision with its Go modules available and loopback UDP permitted.

```sh
go test -mod=readonly -count=1 -v \
  ./eth/protocols/webtx ./eth/protocols/eth ./eth \
  ./consensus/istanbul/backend ./consensus/istanbul/engine ./p2p \
  -run '^Test(Browser.*|TxResultCodeFeePayerFunds|Backend_IsValidatorAt|Engine_QueryEligibleValidator|QUICListenerAccept|ServerQUICListen|QUICTransport|ENRBrowserID|PenalizeBrowser)$'
```

All 13 top-level tests passed with Go 1.27.1 on darwin/arm64.
The three QUIC tests passed unchanged with loopback access after the sandbox blocked UDP binding.

The tests cover submission and result mapping, both browser access checks, Istanbul eligibility, QUIC transport, synthetic identity and cooldown selection.

## Local WebTransport Checks

Run the [Go overlay](webtx_test.go) from the OIPs repository root with `GO_CROSS` pointing to the development source tree above.
It uses the existing [OIP-2 vector](../oip-2/fee-delegation.json) and requires loopback UDP.
The command runs both the WebTransport and in-process tests without changing the source tree.

```sh
(
  set -eu
  base="$PWD/assets"
  export OIP2_VECTOR="$base/oip-2/fee-delegation.json"
  cd "$GO_CROSS"
  overlay=$(mktemp)
  trap 'rm -f "$overlay"' EXIT
  printf '{"Replace":{"%s/eth/oip59_test.go":"%s/oip-59/webtx_test.go"}}\n' \
    "$PWD" "$base" > "$overlay"
  go test -mod=readonly -race -count=1 -v -overlay="$overlay" ./eth -run '^TestOIP59_'
)
```

`TestOIP59_WebTransport` starts a node on `127.0.0.1` with discovery and outbound dialing disabled.
It uses a synthetic genesis with chain ID `612055`, Adventure enabled at genesis, a funded sender and no Istanbul permission checker.
The Go client pins the first digest in `qh`.
CONNECT requests without `WT-Available-Protocols` or with a numeric member (`42`) both returned HTTP 400.
Offering `"eth/68", "webtx/1", "istanbul/100"` selected only `webtx/1`.

All nine exchanges below passed in fresh sessions.
The first seven used one node with a funded payer.
The last two used a fresh node with no payer funds.
`W` is the signed wrapper and `S` is the signed sender transaction from the vector.
The last column shows the reason in the Disconnect frame.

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

### Browser Exchange

A separate check used headless Chrome 159.0.8154.108 with a fresh profile and a page served from loopback.
On a fresh funded node, use its loopback port, the 64 bytes of `qh` as a `Uint8Array` and the fixture's `raw_transaction` string as `W`.
This example uses a single Snappy literal and fixed lengths specific to the test vector.
The reader preserves any bytes following the current message.

```js
async function check(port, qh, W) {
  const session = new WebTransport("https://127.0.0.1:" + port + "/devp2p", {
    protocols: ["eth/68", "webtx/1", "istanbul/100"],
    serverCertificateHashes: [qh.slice(0, 32), qh.slice(32)].map(value => ({
      algorithm: "sha-256", value
    }))
  })
  try {
    await session.ready
    const { value: stream } = await session.incomingBidirectionalStreams.getReader().read()
    const reader = stream.readable.getReader()
    let buffered = ""
    async function expect(hex) {
      while (buffered.length < hex.length) {
        const { value, done } = await reader.read()
        if (done) throw Error("Unexpected end of stream")
        buffered += value.toHex()
      }
      if (!buffered.startsWith(hex)) throw Error("Unexpected bytes " + buffered)
      buffered = buffered.slice(hex.length)
    }
    await expect("c88777656274782f31")
    const request = Uint8Array.fromHex("100000d5d101f0d0f8cfb8cd" + W.slice(2))
    await stream.writable.getWriter().write(request)
    await expect("110000050308c2c180")
    await expect("010000040204c108")
  } finally {
    session.close()
  }
}
```

Chrome received the selected capability, the success result and the `0x08` disconnect in order.
The node retained the signed wrapper under the shared hash.
The browser check used a temporary harness separate from the Go overlay.

## In-Process Protocol Checks

`TestOIP59_Submit` exercises the handler returned by `Ethereum.Protocols()` over `p2p.MsgPipe` with a controlled eligibility checker and a recording pool.
All eleven cases passed.

- Initial eligibility and an initial lookup error each returned `DiscUselessPeer` before reading a submission.
- Eligibility becoming true and a lookup error on the second check each returned code `7` for every item with zero calls to the recording pool and a normal handler return.
- Nine injected outcomes produced `d2c180c101c102c103c104c105c106c107c108`, the ordered result list for codes 0 through 8.
  A separate `ErrUnderpriced` case returned `c2c107` and `DiscSubprotocolError`.
- Sixteen items and a 262,144-byte encoded list each reached the recording pool.
  Seventeen items, a 262,145-byte list and a malformed second item each stopped the entire request before pool admission.

## Verification Limits

The Go overlay passed with the race detector enabled.
The size checks measure protocol decoding independently of the pool's per-transaction limits.
The browser used a signed fixture and a fixed frame prefix. It did not test wallet signing or a general-purpose encoder.
The tests used synthetic state without live validator transitions, block production or propagation.
They did not exercise public endpoints, non-LAN throttling, certificate rotation or cache expiry end to end.
Use of `webtx/1` on a live network, service or application remains unverified.
