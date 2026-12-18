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

`webtx/1` lets an anonymous browser submit one batch of signed transactions over WebTransport.
The node reports local pool admission in input order and closes the session.
Acceptance guarantees neither inclusion nor execution.

## Motivation

A wallet can submit signed transactions over QUIC without a persistent node key or a JSON-RPC endpoint.
A single exchange bounds the work per session and lets validators restrict anonymous access.

## Specification

### Session Establishment

The reference server advertises its QUIC port in the `quic` entry of its Ethereum Node Record (ENR).
The `qh` entry holds two 32-byte SHA-256 digests of DER-encoded TLS certificates, ordered current then next.
Clients using these hashes MUST authenticate the record for the intended node and match the server certificate against one of the two digests.

1. Open a WebTransport session over HTTP/3 at `https://<host>:<port>/devp2p`.
   Offer `"webtx/1"` as a quoted string in the CONNECT request's `WT-Available-Protocols` list.
2. The server opens a bidirectional stream and writes one uncompressed RLP list of selected capability strings, without a frame header.
   It selects only protocols enabled for browsers, keeping the highest common version per name and sorting the selected strings.
3. The client MUST check that the list contains `webtx/1` before submitting.
   With the reference client's protocol set, offering `"eth/68", "webtx/1", "istanbul/100"` selects only `["webtx/1"]`.

The server assigns a random 32-byte ID without a devp2p identity exchange, Hello, [OIP-12 Status](oip-12.md#status-handshake) or consensus messages.
Clients MUST select the network before signing because the capability list omits the chain ID, genesis hash and fork ID.

### Browser Admission

Check the node's own [OIP-28 eligibility](oip-28.md#identity-and-eligibility) after capability selection and again before pool admission.
The node MUST NOT treat the random browser ID as a validator address.
Static and trusted peer exceptions do not apply.

| Local status | At protocol start | Immediately before pool admission |
| --- | --- | --- |
| Permission checker absent or local node ineligible | Read one submission. | Pass the batch to the pool. |
| Local node eligible or lookup returns an error | Disconnect with `DiscUselessPeer` and no result. | Return code `7` for every item and leave the pool untouched. |

A lookup error blocks browser access even when the [authenticated peer policy](oip-28.md#admission-decision) permits synchronization.
A missing current header returns ineligible without error.
Both checks share the [eligibility caches](oip-28.md#reference-timing).
A node can remain eligible and refuse submissions during [OIP-56 maintenance](oip-56.md#rewards-and-peer-eligibility).

### Framing

Each frame carries a one-byte code, a three-byte unsigned big-endian length and that many bytes of Snappy block data.
Compress only the RLP payload.
Both compressed and decompressed sizes MUST fit in 24 bits.

Add the capability's devp2p offset to each relative code.
For `webtx/1` alone the offset is `0x10`.

| Direction | Message | Relative code | Frame code with only `webtx/1` | RLP payload |
| --- | --- | --- | --- | --- |
| Browser to node | `TxSubmit` | `0x00` | `0x10` | `[tx0, tx1, ...]` |
| Node to browser | `TxResult` | `0x01` | `0x11` | `[[result0], [result1], ...]` |

### Transaction Submission

The browser sends a single `TxSubmit`.
The decompressed RLP list, including its prefix, MUST be at most 262,144 bytes and contain at most 16 transactions.
Encode each signed legacy transaction as an RLP list and each typed transaction as an RLP byte string containing the type byte and complete signed payload.
For [OIP-2](oip-2.md#transaction-encoding), include the entire `0x07` wrapper with both signatures.

The reference node allows ten seconds to read and decode the batch.
Reject an unexpected `TxResult`, a limit violation, a decoding failure or a timeout before calling the pool.
These cases receive no result.
An empty list receives an empty list (`0xc0`).

After decoding every item and repeating the admission check, pass the batch to the ordinary pool.
Earlier items can affect later decisions, but a rejection cannot roll back an accepted item.
This path skips [OIP-13 raw submission](oip-13.md#raw-submission-and-optional-sponsorship) and [OIP-16 sponsorship](oip-16.md#node-eligibility-and-submission).

### Transaction Results

`TxResult` MUST contain one single-element list per transaction in submission order.
Each holds only a canonical RLP unsigned integer, with zero encoded as `0x80`.

| Code | Meaning | Reference examples |
| --- | --- | --- |
| 0 | Accepted | The pool returned no error for this item. |
| 1 | Already known | The pool already knows the transaction hash. |
| 2 | Invalid nonce | Nonce too low, too high or at the maximum. |
| 3 | Invalid fee | Tip above fee cap, oversized cap or tip, or underpriced replacement. |
| 4 | Gas price too low | The transaction fails the minimum price check (`ErrTxGasPriceTooLow`). |
| 5 | Insufficient funds | Insufficient sender or fee payer balance, or negative value. |
| 6 | Invalid gas limit | Gas exceeds a limit or falls below intrinsic gas or the [calldata gas floor](oip-30.md). |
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

Ordering distinguishes transactions that share a hash.
Decoding the whole batch first prevents a malformed final item from submitting a prefix.
Rechecking eligibility accounts for role changes while the node waits for the batch.

## Backwards Compatibility

`webtx/1` leaves the [OIP-12 wire profile](oip-12.md), [OIP-28 authenticated peer rules](oip-28.md#admission-decision) and transaction validity unchanged.
Existing submission interfaces remain available.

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

go-cross v1.5.0 lacks `webtx/1`.
The development revision enables WebTransport through `ListenQUICAddr` or an explicit `--quic.port`, with zero selecting an available port.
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
