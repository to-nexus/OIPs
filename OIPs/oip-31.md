---
oip: 31
title: Historical Block Hash Storage
description: Prague parent-hash storage, the 8191-block query window and the first stored hash on ONEchain mainnet and ZoneZero.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 21
---

# OIP-31: Historical Block Hash Storage

## Abstract

ONEchain mainnet and ZoneZero use the [EIP-2935](https://eips.ethereum.org/EIPS/eip-2935) history contract to serve up to 8191 recent execution block hashes.
On both networks, the first stored hash belongs to the first Prague block and becomes available in its child.

## Motivation

Applications need to know which hashes are available while the history window fills.
Clients must agree on when the contract becomes visible and which slot receives the first write.

## Specification

### Contract and Call Interface

For each non-genesis block `n` with Prague active, assembly and import MUST execute the parent-hash call before ordinary transactions.
The call uses the following parameters.

| Parameter | Value |
| --- | --- |
| Caller | `0xfffffffffffffffffffffffffffffffffffffffe` |
| Destination | `0x0000F90827F1C53a10cb7A02335B175320002935` |
| Calldata | The 32-byte hash of block `n - 1` |
| Value and gas price | Zero |
| Gas limit | 30,000,000 |

This unsigned system call consumes no block gas and produces no transaction or receipt in the [OIP-19](oip-19.md) suffix.
The installed runtime writes the hash to storage slot `(n - 1) mod 8191`.
Ordinary transactions see the write and start with their own access lists.

### Installation Boundary

Let `H` be the first Prague block following a pre-Prague parent.
[OIP-21](oip-21.md#activation-and-ordering) installs the runtime during finalization, after ordinary transactions.
The system call uses the code present in the parent state.

On both public networks the address had no code before `H`.
The call in `H` therefore made no write, and an ordinary call to the address returned empty data.
After finalization, a query for `H - 1` returned a 32-byte zero word.
Block `H + 1` stored the hash of `H`.
There is no backfill.

If the runtime is already present, the first active call stores the parent hash.
When Prague is active at genesis, the runtime MUST come from the genesis allocation and block 1 stores the genesis hash.

### Query Semantics

In a non-genesis block `n`, a caller other than the system address MUST supply exactly 32 bytes encoding an unsigned big-endian block number `q`, without a function selector.
The runtime reverts on any other length, on `q >= n` or on `n - q > 8191`.
Otherwise it returns the 32-byte value of slot `q mod 8191`, including zero for an unwritten slot.

## Rationale

The order of the system call and installation explains why the oldest in-range height can still have an empty slot.
Moving installation to the start of `H` would change both the transaction-visible code and the state root.

## Backwards Compatibility

The `BLOCKHASH` opcode retains its 256-block window.
[Earlier processors](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/state_processor.go#L295-L321) panicked on a system call execution error.
[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L473-L505) ignores the error and the EVM rolls back the failed call's writes.
Calling an address without code succeeds under both versions.

## Test Cases

The [replay tests](../assets/oip-31/replay_test.go) check the installation boundary.
The [runtime tests](../assets/oip-31/history_test.go) cover genesis, query validation, overwrites and a reverted system call.

| Block | Expected result on mainnet and ZoneZero |
| --- | --- |
| `H` | A query for `H - 1` returns empty data before finalization and a zero word afterwards. |
| `H + 1` | A query for `H` returns its hash before ordinary transactions. |
| `H + 8190` | The oldest valid query, `H - 1`, still returns zero. |
| `H + 8191` | The hash of `H + 8190` fills the skipped slot. Querying `H - 1` reverts. |
| `H + 8192` | The hash of `H + 8191` replaces the hash of `H`. Querying `H` reverts. |

## Reference Implementation

go-cross v1.5.0 uses the same [pre-execution hook](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L224-L241) for [assembly](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/miner/worker.go#L394) and [import](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L118).
The [verification record](../assets/oip-31/verification.md) identifies the historical registries and replay commands.

## Implementation and Activation

OIP-31 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Historical replay](../assets/oip-31/verification.md#historical-replay) confirmed the first stored heights and the blocks that wrote them.

| Network | First stored height | First write |
| --- | ---: | ---: |
| ONEchain mainnet | 34,808,967 | 34,808,968 |
| ZoneZero | 29,365,581 | 29,365,582 |

The deployed binaries and minimum compatible releases remain unverified.
Registration schedules no new activation.

## Security Considerations

Check the requested height and returned data length before using a result.
A zero word from an unwritten slot provides no historical evidence.
A block hash alone does not establish finality.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
