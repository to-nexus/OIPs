---
oip: 61
title: Post-Quantum Signature Verification Precompiles
description: Two EVM precompiles verify ML-DSA-65 and SLH-DSA-SHA2-128s signatures over 32-byte messages.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Core
created: 2026-12-17
---

# OIP-61: Post-Quantum Signature Verification Precompiles

## Abstract

This proposal defines two read-only EVM precompiles for Phase 1 of [OIP-60](oip-60.md#phase-1--evaluate-signature-verification-precompiles).
Each verifies one signature over a 32-byte message and returns a 32-byte word indicating validity.
The draft specifies how to evaluate both algorithms before ONEchain selects addresses, gas costs, and an activation condition.

## Motivation

Smart accounts need a predictable way to verify post-quantum signatures within a transaction's gas budget.
The proposed OneAccount pilot in [ORC-62](../ORCs/orc-62.md) would use ML-DSA-65 alongside ECDSA.
SLH-DSA-SHA2-128s offers a stateless hash-based alternative with a different balance of key size, signature size, and verification cost.
Clients need to agree on the exact bytes being verified, the cost of rejecting bad inputs, and the result a contract can safely accept.

## Specification

### Fork parameters

Let `A_ML` and `A_SLH` be distinct 20-byte addresses, and let `G_ML` and `G_SLH` be the corresponding positive, fixed execution gas costs.
The following values define a **test configuration** based on the [BEP-736 revision in PR 743](https://github.com/bnb-chain/BEPs/blob/d8c0b84787f816bfdb718c51fd05564ae03163ea/BEPs/BEP-736.md).
Short addresses are left-padded with zero bytes.
All four ONEchain parameters and the fork condition remain undecided.

| Algorithm | Address parameter | Test address | Cost parameter | Test gas per call |
| --- | --- | --- | --- | --- |
| ML-DSA-65 | `A_ML` | `0x71` | `G_ML` | 9,000 |
| SLH-DSA-SHA2-128s | `A_SLH` | `0x72` | `G_SLH` | 30,000 |

Before activation, the existing account and access rules apply at both addresses.
Starting with the first block satisfying the fork condition, clients MUST add both verifiers to the active precompile map and both addresses to the initially warm set.
Retain all other entries selected by the block's rules.
Use the executing block's rules for production, import, and replay, and the requested block context for simulation.

### Input

The destination selects the algorithm.
The entire input is `publicKey || message || signature`, where `||` denotes byte concatenation.
Offsets are zero-based, in bytes, with the end excluded.

| Destination | Public key | Message | Signature | Exact input length |
| --- | --- | --- | --- | --- |
| `A_ML` | `[0, 1952)` | `[1952, 1984)` | `[1984, 5293)` (3,309 bytes) | 5,293 bytes |
| `A_SLH` | `[0, 32)` | `[32, 64)` | `[64, 7920)` (7,856 bytes) | 7,920 bytes |

Check the exact total length before slicing the input.
Use the raw public key and signature encodings of the selected standard.
There is no selector, algorithm tag, ABI offset, length prefix, padding, or context field.
Clients MUST return the invalid result for truncated inputs and trailing bytes when supplied with sufficient gas.

### Verification

Use the **pure** external verification algorithm with the empty byte string as the context.
Pass all 32 message bytes unchanged, including leading zeros.

| Destination | Parameter set | Required operation |
| --- | --- | --- |
| `A_ML` | ML-DSA-65 | [FIPS 204](https://csrc.nist.gov/pubs/fips/204/final), Algorithm 3, `ML-DSA.Verify(publicKey, message, signature, empty)` |
| `A_SLH` | SLH-DSA-SHA2-128s | [FIPS 205](https://csrc.nist.gov/pubs/fips/205/final), Algorithm 24, `slh_verify(message, signature, empty, publicKey)` |

The external algorithm supplies the mode and context-length bytes internally, so its formatted message is `0x00 || 0x00 || message`.
Apply that framing exactly once.
The precompile MUST NOT hash the message first, add an Ethereum signing prefix, or use HashML-DSA or HashSLH-DSA.
The standard's internal hashing and all decoding and validity checks still apply.
For example, ML-DSA verification rejects an improperly encoded hint even when the signature length is correct.

### Gas, call status, and output

Both precompiles support ordinary EVM calls, including `STATICCALL`.
Verification reads no contract state, writes no storage, emits no logs, and performs no subcalls.
Let `G` be the selected cost and `g` the gas actually available to the precompile.
Charge `G` before parsing or verifying, independent of input length, contents, or cache hits.

| Condition, in evaluation order | Call status | Return data | Remaining callee gas |
| --- | --- | --- | --- |
| `g < G`, including malformed input | Exceptional halt, out of gas | Empty | 0 |
| Incorrect total length | Success | `word(0)` | `g - G` |
| Encoding rejected by the standard or signature verification fails | Success | `word(0)` | `g - G` |
| Signature verifies | Success | `word(1)` | `g - G` |

`word(n)` is the unsigned big-endian encoding of `n` in exactly 32 bytes.
Invalid input with enough gas MUST NOT revert.
For an internal `STATICCALL`, callee exhaustion pushes a zero success flag and returns no data to the caller.
An out-of-gas exception in the caller itself follows ordinary EVM rules.

Callers MUST require the correct active address, a successful call, a return data size of exactly 32, and a word equal to one.
Check the actual return data size even when the output buffer is 32 bytes long.
A call to an inactive address with no code can succeed with empty data, leaving the buffer unchanged.

### Transaction costs

The fixed charge covers only the verifier.
Account access, memory expansion, copying, and the surrounding call follow the applicable EVM rules.
Under [EIP-2929](https://eips.ethereum.org/EIPS/eip-2929), the address access component for a `STATICCALL` to an active verifier is 100 gas even on the first call.
Apply the [EIP-150](https://eips.ethereum.org/EIPS/eip-150) forwarding cap after caller costs when determining `g`.

Where [OIP-30](oip-30.md) applies, the calldata floor is `21000 + 10 * (zeroBytes + 4 * nonzeroBytes)`.
Count the entire transaction calldata once, including any bundle encoding.
Bytes assembled in memory for an internal call do not incur a second calldata charge.
The gas limit must cover both intrinsic gas and the floor.
The final charge is the greater of the ordinary gas used after capped refunds and the floor.
For example, 3,309 nonzero bytes alone give a floor of 153,360 gas.
Including 1,952 more nonzero bytes for the key raises it to 231,440 gas, before counting the message or any other calldata.
These examples isolate the calldata contribution and exclude execution costs.

## Rationale

A fixed message size lets each verifier charge a single price and lets contracts choose how to commit to the operation being signed.
An exact result size distinguishes cryptographic rejection from a missing verifier.
The proposed layout follows the revised BSC interface so that clients can compare the same inputs and results across implementations.

| Source | Parameters and addresses in that source | Input order | Verification gas in that source |
| --- | --- | --- | --- |
| [Original BEP-736](https://github.com/bnb-chain/BEPs/blob/d3f81ee84b87b305e195ae89b2bd0d0305aad38e/BEPs/BEP-736.md) | ML-DSA-44 at `0x101`, SLH-DSA-SHA2-128s at `0x102` | Key, 32-byte message, signature | 10,000 and 60,000 |
| [BEPs PR 743](https://github.com/bnb-chain/BEPs/pull/743) and [BSC PR 3927](https://github.com/bnb-chain/bsc/pull/3927) | ML-DSA-65 at `0x71`, SLH-DSA-SHA2-128s at `0x72` | Key, 32-byte message, signature | 9,000 and 30,000 |
| [EIP-8355](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-8355.md) | ML-DSA-65 at `0x13`, ML-DSA-87 at `0x14` | Key, signature, variable-length message | ML-DSA-65 base of 9,000 plus 6 per message word |
| [EIP-8538](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-8538.md) | SLH-DSA-SHA2-128s at `0x14` | Key, signature, variable-length message | Base of 230,000 plus 6 per message word |

Both Ethereum drafts allow empty messages and round message length up to whole 32-byte words for gas.
They assign different algorithms to `0x14`.
Even for a 32-byte message, callers must reorder the fields when moving between the Ethereum and BSC interfaces.
The large difference in proposed SLH-DSA prices makes independent worst-case measurements especially important.

## Backwards Compatibility

The fork preserves historical execution and adds no transaction type or consensus signature rule.
The [OIP-27](oip-27.md) BLS verifier retains its own encoding, one-byte success value, and failure rules.
Its output cannot satisfy the success check above.

The [EIP-8141](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-8141.md) leanSPHINCS verifier is reserved for proof frames in that draft.
The two verifiers here are ordinary EVM precompiles.
A contract adapting their results to a `PROOF` frame must revert or halt exceptionally on rejection, because the frame checks only whether the verifier call succeeds.
Returning `word(0)` from that contract would accept the proof.

Activation can change existing calls to the chosen addresses, including their access costs.
Before assigning either address, check every supported fork map, reserved ranges, system contracts, genesis allocations, and deployed code on each target network.
Review calls that assume an empty account and reject conflicting assignments.

## Test Cases

### Standard verification vectors

Use the NIST ACVP sample groups below to test the underlying algorithms.
Match `tgId` and `tcId` between the prompt and expected results, decode the hexadecimal fields, and compare pure external verification with `testPassed` using the supplied context and message.

| Parameter set | Group | NIST sample files |
| --- | --- | --- |
| ML-DSA-65 | 3 | [Prompt](https://github.com/usnistgov/ACVP-Server/blob/c719d09ba78c58c8a2083f0967c23fafb2e088bc/gen-val/json-files/ML-DSA-sigVer-FIPS204/prompt.json) and [expected results](https://github.com/usnistgov/ACVP-Server/blob/c719d09ba78c58c8a2083f0967c23fafb2e088bc/gen-val/json-files/ML-DSA-sigVer-FIPS204/expectedResults.json) |
| SLH-DSA-SHA2-128s | 19 | [Prompt](https://github.com/usnistgov/ACVP-Server/blob/c719d09ba78c58c8a2083f0967c23fafb2e088bc/gen-val/json-files/SLH-DSA-sigVer-FIPS205/prompt.json) and [expected results](https://github.com/usnistgov/ACVP-Server/blob/c719d09ba78c58c8a2083f0967c23fafb2e088bc/gen-val/json-files/SLH-DSA-sigVer-FIPS205/expectedResults.json) |

None of these cases has both an empty context and a 32-byte message.
Changing the message or dropping the context changes what was signed.

### Reproducible precompile inputs

For ML-DSA-65, use the first group in the [Wycheproof verification vectors](https://github.com/C2SP/wycheproof/blob/cb2308fa39a7451e03405ef4796d62dc9924d82d/testvectors_v1/mldsa_65_verify_test.json).
Concatenate the group's `publicKey` with the selected test's `msg` and `sig`.
For SLH-DSA-SHA2-128s, select that parameter set in the [EIP-8538 benchmark vectors](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/assets/eip-8538/worst-case-vectors.json).
Concatenate `publicKey`, `message`, and the named case's `signature`.
Decode all fields as hex bytes.
The SHA-256 checksums identify the complete packed inputs and play no part in verification.

| Destination and case | SHA-256 of input | Expected output with `g >= G` |
| --- | --- | --- |
| `A_ML`, `tcId 23` | `1acf3fd9ba546562aad6662d9660a1a7ecf5ec991c12eaca9f4d5daceb9a7fb0` | `word(1)` |
| `A_ML`, `tcId 16` (unordered hints) | `617c98a8083a8592a7fae012b0ce6005fc37dd24d0cb95eaf5a44877017a3650` | `word(0)` |
| `A_SLH`, `valid` | `769cf26d757144e5879b2f6a380c0654bb2e181f30fb80aafd7e791cd68dd5ad` | `word(1)` |
| `A_SLH`, `worstCaseInvalid` | `b488395f57a204158eb96a5b230a4c82a213492c03670e8d07fbc0abbd781b1b` | `word(0)` |

### Execution and fork boundaries

Run each case for both destinations using the test configuration and a local fork boundary.
Start from the corresponding valid input of length `L`, use `STATICCALL` with sufficient caller gas, and vary one condition at a time.
Unless stated otherwise, the verifier is active and `g = G`.

| Case | Expected result |
| --- | --- |
| Valid input at `G` and `G + 1` | Success with `word(1)` in both cases, leaving zero and one gas respectively. |
| Flip the low bit of the first byte of the key, message, or signature | Each call succeeds with `word(0)` and consumes `G`. |
| Move the message after the signature | Same length, success with `word(0)`. |
| Empty input, last byte removed (`L - 1`), or zero byte appended (`L + 1`) | Success with `word(0)` and the full charge `G`. |
| Valid or empty input at `G - 1` | Call fails out of gas with empty return data and no callee gas left. |
| Valid input sent to the other verifier with its full gas cost | Success with `word(0)` because the lengths differ. |
| Last inactive block, unused address with no code and no other reason to be warm | Initially cold, successful call with empty data, caller rejects. |
| Last inactive block, test account at the destination with code that returns `0x2a` | The existing code runs and returns one byte. |
| First active block and next block | Both addresses initially warm, each valid input returns `word(1)`, other precompiles unchanged. |
| Replay the inactive block after activation | Reproduce the original access costs, return data, receipts, and state root. |

The table specifies expected behavior for future EVM tests.
It reports no ONEchain execution or performance results.

## Implementation and Activation

The [BSC implementation proposal](https://github.com/bnb-chain/bsc/blob/4445d17e2381cccf2930043e972c9b09204afb53/core/vm/contracts_pq.go) and its [tests](https://github.com/bnb-chain/bsc/blob/4445d17e2381cccf2930043e972c9b09204afb53/core/vm/contracts_pq_test.go) provide comparison code for the revised BEP.
Use the [go-cross precompile maps](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/contracts.go) to review dispatch, initial warming, and fork selection together.
This Draft identifies no conforming ONEchain implementation and schedules no activation on ZoneZero or mainnet.

Before activation, client maintainers must publish the selected addresses, measured gas schedule, fork condition, implementation revisions, and reproducible test results.
Compare block production, import, replay, and RPC simulation across the boundary on a local network before a ZoneZero trial.
Coordinate client upgrades with operators and publish network-specific availability for contract developers.
Mainnet activation requires a separate decision after review of the trial, security findings, and performance limits.

## Security Considerations

A successful verification establishes that a signature matches the supplied key and message.
The caller must authenticate the key, bind the digest to its intended operation, chain, account, and replay protection, and enforce any additional signature requirements.
Neither an arbitrary key supplied by the caller nor a successful EVM call alone establishes spending authority.

Fixed input lengths bound parsing but verification work can vary.
Measure valid signatures, early decoding failures, and invalid signatures that require nearly all verification work on x86-64 and ARM64, with and without available hardware acceleration.
Include the SLH-DSA high-work sample above and assess the algorithmic upper bound independently of any single sample.
Fill blocks with repeated calls and distinct inputs to expose both cached and uncached costs.
Compare verification time, peak memory, block propagation, and transaction pool occupancy against the same client without the change.
Defer pricing and activation if worst-case blocks exceed the network's processing budget or implementations disagree on validity or gas.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
