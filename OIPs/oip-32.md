---
oip: 32
title: Blob Upgrade Compatibility for Istanbul
description: Prague blob limits and fees on Istanbul chains, with full sidecars and the existing transaction pool restriction.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Core
created: 2026-10-29
requires: 10
---

# OIP-32: Blob Upgrade Compatibility for Istanbul

## Abstract

ONEchain mainnet and ZoneZero use the Prague blob schedule from their first Cancun block.
The target is six blobs per block and the maximum is nine.
The [OIP-10](oip-10.md) full sidecar checks and public pool restriction remain in effect.

## Motivation

The schedule determines header validity and the blob base fee.
Validators must agree on the schedule even when their local transaction pools reject blob submissions.

## Specification

### Schedule Selection

Cancun activates the blob header fields and execution rules of [OIP-10](oip-10.md#execution-and-headers).
For each child block, use its timestamp to select the configured target, maximum and update fraction.
The Prague entry replaces the Cancun parameters when Prague activates.

| Schedule | Target blobs | Maximum blobs | Base fee update fraction |
| --- | ---: | ---: | ---: |
| Cancun | 3 | 6 | 3338477 |
| Prague | 6 | 9 | 5007716 |

The Prague defaults follow [EIP-7691](https://eips.ethereum.org/EIPS/eip-7691).
Both public networks activate Cancun, Prague and Breakpoint together, so neither has a Cancun-only interval.

In go-cross v1.5.0, Breakpoint also selects the configured Prague entry when `pragueTime` is unset.
BreakpointBravo alone does not select it.
A later blob schedule entry (BPO1 through BPO5) takes precedence once configured and active.
Neither public preset schedules a BPO fork.

### Fee Formula and Availability

Each blob consumes 131,072 blob gas.
Under the Prague defaults, the target is 786,432 and the maximum is 1,179,648 blob gas per block.
The header's `blobGasUsed` MUST equal the body's blob count times 131,072 and MUST NOT exceed the maximum.

```text
excessBlobGas = max(0, parentExcess + parentBlobGasUsed - targetBlobs * 131072)
blobBaseFee   = fake_exponential(1, excessBlobGas, updateFraction)
```

A parent without blob fields contributes zero to both inputs.
Use the integer fee calculation from [OIP-10](oip-10.md#execution-and-headers).

Recent proposals and imported blocks MUST pass the [full sidecar checks](oip-10.md#sidecar-structure-and-validation) with the selected maximum.
Each blob requires its commitment and one blob proof.
The [historical availability window](oip-10.md#consensus-and-historical-availability) is unchanged.
This profile does not enable PeerDAS.

### Transaction Admission

The Istanbul transaction pool continues to reject type `0x03`.
In v1.5.0, the block producer's pending filter and `eth_fillTransaction` select sidecar version `0`.
The raw submission methods leave version `0` proofs unchanged.
Both `eth_fillTransaction` and `eth_signTransaction` limit each transaction to six blob hashes even when the block maximum is nine.
The [Osaka profile](oip-39.md#blob-schedule-and-exclusions) describes the later signing and execution rules.

## Rationale

Selecting the schedule by child timestamp makes the new target effective in the first upgraded block.
Keeping the availability rules separate lets validators check every blob without changing how they obtain it.

## Backwards Compatibility

The transaction and block encodings of OIP-10 remain unchanged.
Replaying a block with a different schedule can change its excess, fee or validity.

## Test Cases

| Case | Expected result |
| --- | --- |
| Cancun header with six or seven blobs | Accept six and reject seven. |
| Prague header with nine or ten blobs | Accept nine and reject ten. |
| Cancun parent with six blobs and zero excess, Prague child | Child excess is zero. |
| Prague parent with nine blobs and zero excess | Child excess is 393,216. |
| Excess of 5,007,716 | Blob base fee is 4 wei per blob gas under Cancun and 2 under Prague. |
| Recent block with a missing sidecar or altered blob | Reject the proposal and import. |
| Valid blob transaction submitted to the Istanbul pool | Reject admission. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/misc/eip4844/eip4844.go#L55-L180) selects the schedule and checks header limits and fees.
The [verification record](../assets/oip-32/verification.md) covers block assembly, proposal checks, import, storage and RPC behavior.

## Implementation and Activation

OIP-32 records existing behavior under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
[Archive checks](../assets/oip-32/verification.md#archive-checks) confirmed the first blob gas fields and a working `BLOBBASEFEE` opcode at mainnet block 34,808,967 and ZoneZero block 29,365,581.
Both endpoints reported the Prague parameters at the time of inspection.
The sampled blocks contained no blobs.

The deployed binaries, minimum compatible releases and live production of blocks containing blobs remain unverified.
Registration schedules no new activation.

## Security Considerations

Check both the header limit and the sidecars.
A valid commitment alone does not establish data availability.
Local transaction pool policy cannot replace block validation.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
