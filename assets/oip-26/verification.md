# OIP-26 Implementation Verification

This record supports [OIP-26](../../OIPs/oip-26.md).

## BreakpointBravo Checks on 2026-12-17

In [v1.5.0 target selection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go), BreakpointBravo switches the round source to the child certificate and excludes recent signers by address.
The [OIP-53 checks](../oip-53/verification.md) cover the round source, the inclusive `2N` window and termination at a missing certificate.

## Validator Lifecycle Checks on 2026-12-17

The [OIP-56 release tests](../oip-56/verification.md#release-tests) include a [StakeHub case](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/StakeHub.t.sol) with a threshold of four and two of three validators suspended.
[ValidatorSlash v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ValidatorSlash.sol) kept the last active validator's penalty pending without transferring slashed funds.
Once another member returned, retrying after address rotation applied the penalty once using the current address.

## Delegation Pool Checks on 2026-12-17

The [OIP-57 slash example](../oip-57/verification.md#additional-accounting-checks) exercised a pool slash against a staked balance and two unclaimed payouts with different maturities.
The call took the payouts in request order and preserved the maturity of the remaining amount.
It tested the pool directly with StakeHub as the caller.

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
The original inspection used the contract sources named by the client's installation registry. They were not rebuilt to prove byte-for-byte agreement with the embedded runtime, and no deployment inventory was verified.
No historical replay, network activation, deployed binary, or minimum release was verified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[consensus-istanbul-engine-consensus-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/consensus.go
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
[core-types-istanbul-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/types/istanbul.go
[validatorslash-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/ValidatorSlash.sol
[stakehub-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol
