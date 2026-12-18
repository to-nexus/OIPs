# OIP-23 Implementation Verification

This record supports [OIP-23](../../OIPs/oip-23.md).

## Related Checks on 2026-12-17

| Check | Observed result |
| --- | --- |
| [PoSA activation and epochs](../oip-22/verification.md#archive-checks) | BLS commit verification passed on six sampled blocks per network, including the first PoSA block, two epochs and their children. Neither sampled election changed membership. |
| [Parent certificates](../oip-53/verification.md) | The [v1.5.0 filter](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go) preserves both signer positions and all three certificate fields. Tests covered canonical bitsets, quorum and a valid alternative aggregate signature. |
| [BLS registration](../oip-55/verification.md#local-evm-integration) | With go-cross v1.5.0 and cross-contracts v2.0.12, `0xc0` rejected possession proofs for another operator or chain, including calls through ValidatorAccount. |

The [OIP-27 vectors](../oip-27/verification.md#independent-vectors) added on 2026-12-18 exercise the same BLS ciphersuite with single and aggregate signatures.
The precompile accepts repeated keys and does not check a consensus bitset or quorum.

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
Independent signatures over a consensus header and its committed round remain unverified.
The original inspection did not run Go or Solidity tests.
The [OIP-21 runtime builds](../oip-21/verification.md#runtime-builds) matched the installed bytecode.
The archive checks did not replay complete blocks or test a live signer rotation.
Deployed binaries and minimum releases remain unverified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[core-types-istanbul-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/types/istanbul.go
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
[consensus-istanbul-core-commit-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/core/commit.go
[crypto-bls-bls-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/crypto/bls/bls.go
[stakehub-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol
