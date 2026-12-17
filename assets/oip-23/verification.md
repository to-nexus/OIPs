# OIP-23 Implementation Verification

This record supports [OIP-23](../../OIPs/oip-23.md).

## BreakpointBravo Checks on 2026-12-17

The [v1.5.0 encoder and hash filter](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go) keep both trailing signer lists in place when the ninth field carries a parent certificate.
The child commits to all three certificate fields.
The [OIP-53 checks](../oip-53/verification.md) cover canonical bitsets, quorum and a valid alternative aggregate signature for one parent.

## Validator Registration Checks on 2026-12-17

The [OIP-55 integration checks](../oip-55/verification.md#local-evm-integration) exercised BLS possession checks through `0xc0` with go-cross v1.5.0 and cross-contracts v2.0.12.
Registration rejected a proof for a different operator or chain, including when a ValidatorAccount forwarded the call.

## Original Inspection

The 2026-10-29 inspection used [go-cross revision 4c0838f][baseline].

References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require access to the cited repositories.

### Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [core/types/istanbul.go][core-types-istanbul-go] | Extra-data fields, optional trailing elements, bitset encoding, and filtered-header hashing under the original digest prefix. |
| [consensus/istanbul/engine/engine.go][consensus-istanbul-engine-engine-go] | Certificate decoding against the snapshot, quorum, aggregate verification, epoch list checks, and seal assembly. |
| [consensus/istanbul/core/commit.go][consensus-istanbul-core-commit-go] | COMMIT handling with inner BLS seals. |
| [crypto/bls/bls.go][crypto-bls-bls-go] | Backend selection and key and signature sizes. |

### Contract Sources

| Source | Inspected behavior |
| --- | --- |
| [StakeHub.sol at 5cbc608][stakehub-sol-5cbc608] | Signature check on key registration and key update. |

### Extra-Data Extension Compatibility

Source inspection on 2026-11-13 rechecked the optional trailing fields in [core/types/istanbul.go][core-types-istanbul-go] at the same reference revision.
The encoder appends both fields when either is non-`nil`, including a present but empty list.
The decoder accepts a seven-element list with omitted signer keys; decoding alone does not establish header validity.
The seal verifier applies the active PoSA bitset, quorum, aggregate-signature, and epoch-list rules rather than rejecting solely on that element count.
No runtime tests were run for this clarification.

## Verification Limits

The domain separation tag was read from the Prysm v5.3.2 source used by the client.
No independent aggregate-signature vector was produced.
The original inspection did not run Go or Solidity tests.
Contract sources are those named by the client's installation registry. They were not rebuilt to prove byte-for-byte agreement with the embedded runtime, and no deployment inventory was verified.
No historical replay, network activation, deployed binary, or minimum release was verified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[core-types-istanbul-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/types/istanbul.go
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
[consensus-istanbul-core-commit-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/core/commit.go
[crypto-bls-bls-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/crypto/bls/bls.go
[stakehub-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol
