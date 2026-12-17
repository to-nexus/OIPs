# OIP-26 Implementation Verification

This record supports [OIP-26](../../OIPs/oip-26.md).

## Related Checks on 2026-12-17

| Check | Observed result |
| --- | --- |
| [Target selection](../oip-53/verification.md) | The [v1.5.0 client](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go) took the certified round from the child and excluded recent signers by address. Tests covered the inclusive `2N` window and termination at a missing certificate. |
| [Deferred penalty](../oip-56/verification.md#release-tests) | With a threshold of four and two of three validators suspended in the [StakeHub test](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/StakeHub.t.sol), [ValidatorSlash v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ValidatorSlash.sol) deferred the last member's penalty without moving funds. After another member returned and the address rotated, retry applied the penalty once to the current address. |
| [Pool slash](../oip-57/verification.md#additional-accounting-checks) | A direct call as StakeHub consumed stake and then two payouts in request order, preserving the remaining amount's maturity. |

## Original Inspection

The 2026-10-29 inspection used [go-cross revision 4c0838f][baseline].

References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require access to the cited repositories.

### Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [consensus/istanbul/engine/consensus.go][consensus-istanbul-engine-consensus-go] | Offline target derivation, the slashed-list query, and the mitigation call. |
| [consensus/istanbul/engine/engine.go][consensus-istanbul-engine-engine-go] | Optional-call handling and parent-PoSA conditions. |
| [core/types/istanbul.go][core-types-istanbul-go] | The header format at `4c0838f` predates the parent certificate. |

### Contract Sources

| Source | Inspected behavior |
| --- | --- |
| [ValidatorSlash.sol at 5cbc608][validatorslash-sol-5cbc608] | Counting, threshold, penalized flag, mitigation, and the uncaught penalty call. |
| [StakeHub.sol at 5cbc608][stakehub-sol-5cbc608] | `penalizeOffline`, jail, `unjail`, and the last-validator guard. |

### Calculation Checks

The mitigation results `50 / 4 = 12`, `20 -> 8`, and removal at `12` were checked by hand.
These are arithmetic checks, not output from running the reference client.

## Verification Limits

Slash amounts recovered from a pool and jail recovery were not executed end to end.
The original inspection did not run Go or Solidity tests.
The registry's contract sources were neither rebuilt against embedded bytecode nor checked against live deployments.
Historical replay, network activation, deployed binaries and minimum releases remain unverified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[consensus-istanbul-engine-consensus-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/consensus.go
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
[core-types-istanbul-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/types/istanbul.go
[validatorslash-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/ValidatorSlash.sol
[stakehub-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol
