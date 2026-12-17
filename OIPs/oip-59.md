---
oip: 59
title: Browser Transaction Submission over WebTransport
description: The webtx/1 protocol lets a browser submit one batch of signed transactions and receive a pool result for each transaction.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Networking
created: 2026-12-17
requires: 2, 28
---

# OIP-59: Browser Transaction Submission over WebTransport

## Abstract

`webtx/1` lets a browser send signed transactions to a ONEchain node over a single WebTransport stream.
The node checks whether it accepts anonymous peers, submits one batch to its transaction pool, replies in input order and closes the connection.
Each result describes local pool admission and gives no guarantee of inclusion or execution.

## Motivation

A wallet with a signed transaction needs a way to submit it without running a full peer or relying on a JSON-RPC endpoint.
Browser clients can use WebTransport over QUIC without holding a persistent node key.
A short exchange limits the work requested of the node and lets validators apply a separate admission rule to anonymous clients.

## Specification

### Session Establishment

The reference server advertises its QUIC port in the `quic` entry of its Ethereum Node Record (ENR).
The `qh` entry contains the 32-byte SHA-256 digest of the current DER-encoded TLS certificate followed by the corresponding digest of the next certificate.
Clients using these hashes MUST authenticate the record for the intended node and match the server certificate against one of the two digests.

1. Open a WebTransport session over HTTP/3 at `https://<host>:<port>/devp2p`.
   Offer `"webtx/1"` as a quoted string in the CONNECT request's `WT-Available-Protocols` list.
2. The server opens a bidirectional stream and writes one uncompressed RLP list of selected capability strings, without a frame header.
   It selects only protocols enabled for browsers, keeping the highest common version per name and sorting the selected strings.
3. The client MUST check that the list contains `webtx/1` before submitting.
   With the reference client's protocol set, offering `"eth/68", "webtx/1", "istanbul/100"` selects only `["webtx/1"]`.

The server assigns a random 32-byte identifier to the connection.
The browser supplies no devp2p identity and exchanges no Hello, [eth Status](oip-12.md#status-handshake) or consensus messages.
The capability list carries no chain ID, genesis hash or fork ID.
Clients MUST select the intended network before signing.

### Browser Admission

The node checks its own validator eligibility under [OIP-28](oip-28.md#identity-and-eligibility).
It MUST NOT use the browser's random identifier as a validator address.
A trusted or static node designation grants no exception to an anonymous session.

| Local status | At protocol start | Immediately before pool admission |
| --- | --- | --- |
| Permission checker absent or local node ineligible | Read one submission. | Pass the batch to the pool. |
| Local node eligible or lookup returns an error | Disconnect with `DiscUselessPeer` and no result. | Return code `7` for every item and leave the pool untouched. |

Capability selection precedes the first check.
A local lookup error blocks browser access even though the [authenticated peer policy](oip-28.md#admission-decision) allows synchronization in that case.
The reference checker reports a missing current header as ineligible without an error.
Both checks use the same validator checker, including its [eligibility caches](oip-28.md#reference-timing).
An operator can remain eligible under OIP-28 during [maintenance](oip-56.md#rewards-and-peer-eligibility), so its node can still refuse browser submissions.

### Framing

After capability selection, each frame consists of a one-byte message code, a three-byte unsigned big-endian length and exactly that many bytes of Snappy block data.
Compress the RLP payload alone.
Both the compressed and decompressed lengths MUST fit in 24 bits.

Message codes are relative to the capability's devp2p offset.
When `webtx/1` is the only selected capability, its offset is `0x10`, after the 16 base protocol codes.

| Direction | Message | Relative code | Frame code with only `webtx/1` | RLP payload |
| --- | --- | --- | --- | --- |
| Browser to node | `TxSubmit` | `0x00` | `0x10` | `[tx0, tx1, ...]` |
| Node to browser | `TxResult` | `0x01` | `0x11` | `[[result0], [result1], ...]` |

### Transaction Submission

The browser sends a single `TxSubmit`.
The decompressed RLP list, including its prefix, MUST be at most 262,144 bytes and contain at most 16 transactions.
Encode each signed legacy transaction as an RLP list and each typed transaction as an RLP byte string containing the type byte and complete signed payload.
For [OIP-2](oip-2.md#transaction-encoding), include the entire `0x07` wrapper with both signatures.

The reference node allows ten seconds to read and decode the submission.
A timeout ends the exchange with `DiscReadTimeout`.
The handler returns `DiscProtocolError` if it receives `TxResult` in place of `TxSubmit`, if the submission exceeds either limit or if the list or any transaction fails to decode.
In these cases the node sends no `TxResult` and passes no item to the pool.
An empty list is valid and receives an empty result list (`0xc0`).

Once all items decode and the second admission check passes, submit the batch to the ordinary transaction pool.
The pool evaluates each item separately and may account for earlier items in the batch.
A rejected item does not roll back an accepted item.
This route does not invoke the [OIP-13 raw submission RPC](oip-13.md#raw-submission-and-optional-sponsorship) or request [OIP-16 sponsorship](oip-16.md#node-eligibility-and-submission).

### Transaction Results

The node MUST return one single-element list per transaction, in submission order.
Encode each result as a canonical RLP unsigned integer.
Zero encodes as `0x80`.
There are no transaction hashes, request IDs or error strings in the reply.

| Code | Meaning | Reference examples |
| --- | --- | --- |
| 0 | Accepted | The pool returned no error for this item. |
| 1 | Already known | The pool already knows the transaction hash. |
| 2 | Invalid nonce | Nonce too low, too high or at the maximum. |
| 3 | Invalid fee | Tip above fee cap, oversized cap or tip, or underpriced replacement. |
| 4 | Gas price too low | The transaction fails the minimum price check (`ErrTxGasPriceTooLow`). |
| 5 | Insufficient funds | Insufficient sender or fee payer balance, or negative value. |
| 6 | Invalid gas limit | Gas exceeds a limit or falls below intrinsic or floor gas. |
| 7 | Pool or policy rejection | Pool capacity, `ErrUnderpriced`, account restrictions, blob conversion queue errors or a failed second admission check. |
| 8 | Other transaction error | Invalid signature, unsupported type at pool admission or another unmapped error. |

A client that receives no complete result cannot infer whether the pool accepted a transaction.
For a fee-delegated submission, the [shared hash](oip-2.md#transaction-identity-and-block-commitment) can identify either the signed sender transaction or its wrapper.
Check the included transaction type and receipt before concluding that a sponsor paid the fee.

### Connection Closure

The node closes the connection after one reply or an earlier protocol failure.
The reference server sends a base protocol Disconnect frame (code `0x01`) when possible, with a one-element RLP list containing the reason.

| Reason | Value | Condition |
| --- | --- | --- |
| `DiscProtocolError` | `0x02` | Malformed or oversized submission, or wrong message direction. |
| `DiscUselessPeer` | `0x03` | Browser access denied at protocol start. |
| `DiscQuitting` | `0x08` | All items accepted, an empty batch or a refusal at the second admission check. |
| `DiscReadTimeout` | `0x0b` | Submission read timed out. |
| `DiscSubprotocolError` | `0x10` | Any other nonzero result, including `1` and ordinary pool errors mapped to `7`. |

Use `TxResult` to determine which transactions the node accepted, since one disconnect reason covers the entire batch.

For non-LAN sources the reference server normally limits inbound attempts from one IP address to one per 30 seconds.
It records a five-minute cooldown for `DiscProtocolError`, `DiscReadTimeout` and `DiscSubprotocolError`.
Neither an initial role rejection nor a refusal at the second check triggers this longer cooldown.
These limits are local policy.

## Rationale

A single ordered reply lets the browser associate each result with its original transaction even when two encodings share a hash.
Decoding the whole list before calling the pool prevents a malformed final element from submitting a prefix of the batch.
The second role check narrows the interval in which validator eligibility can change after the session opens.

## Backwards Compatibility

The browser capability leaves the [OIP-12 wire profile](oip-12.md) and authenticated [OIP-28 admission rules](oip-28.md#admission-decision) unchanged.
Nodes without WebTransport support can continue to accept transactions over existing interfaces.
The protocol introduces no transaction type or consensus rule.

## Test Cases

The following vectors use hexadecimal bytes and assume the [local test configuration](../assets/oip-59/verification.md#local-webtransport-checks) unless stated otherwise.
Let `W` be the 205 bytes of `raw_transaction` in the [OIP-2 fixture](../assets/oip-2/fee-delegation.json) and `S` the bytes of `sender_raw_transaction`.

| Case | Expected bytes or outcome |
| --- | --- |
| Select only `webtx/1` | Unframed capability list `c88777656274782f31`. |
| Submit `W` | The uncompressed list starts with `f8cfb8cd` followed by `W`, 209 bytes in total. |
| Accept `W` | Result `c2c180`. One valid complete frame is `110000050308c2c180`. |
| Submit `S` while `W` is already in the pool | Result `c2c101`. The original wrapper remains in the pool. |
| Submit `[W, S]` with a funded sender and an unfunded payer to an empty pool | Result `c4c105c180`. The pool retains `S`. |
| Local status changes to eligible before a two-item batch reaches the pool | Result `c4c107c107`. Neither transaction reaches the pool. |
| Submit a seventeenth item or a 262,145-byte payload | Disconnect without a result. |

## Reference Implementation

The reference is go-cross development revision [1c8d07292](https://github.com/to-nexus/go-cross/commit/1c8d072921ba5b1b12e88857f20f2d95926fa9a3).

- [WebTransport listener](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/quic.go), [capability selection](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/transport_quic.go) and [stream framing](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/p2p/quic/conn.go)
- [Browser eligibility](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/eth/protocols/eth/permission.go) and [protocol registration and second check](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/eth/backend.go)
- [Submission handler and result mapping](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/eth/protocols/webtx/webtx.go) and [transaction pool](https://github.com/to-nexus/go-cross/blob/1c8d072921ba5b1b12e88857f20f2d95926fa9a3/core/txpool/txpool.go)

The [verification record](../assets/oip-59/verification.md) covers the revision, test vectors, local WebTransport sessions and permission checks.

## Implementation and Activation

The go-cross v1.5.0 tag lacks `webtx/1`.
The development revision enables the listener when `ListenQUICAddr` is set, including through an explicit `--quic.port`.
Port zero selects an available port.
The default browser budget is 100 connections, with up to eight per non-LAN source IP, separate from `MaxPeers`.
Setting `MaxBrowserPeers` to zero disables browser peers.
Setting `MaxBrowserPeersPerIP` to zero removes only the per-IP count limit.
This Draft schedules no network activation.

## Security Considerations

The server accepts connections from any web origin.
Transaction signatures authorize the submitted actions, and the browser session gives the sender no additional authority.
Protect the signing key and authenticate the intended server before transmitting signed bytes.

Validators should account for cached eligibility when enabling the listener near a role change.
Clients sharing an IP can affect each other's reconnect times, including when a duplicate submission triggers a cooldown.
After a lost reply, check the transaction hash and nonce before resubmitting.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
