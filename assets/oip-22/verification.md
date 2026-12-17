# OIP-22 Implementation Verification

The original [OIP-22](../../OIPs/oip-22.md) inspection used [go-cross revision 4c0838f][baseline] on 2026-10-29.

References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require access to the cited repositories.

## Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [consensus/istanbul/engine/consensus.go][consensus-istanbul-engine-consensus-go] | StakeHub reads, council ranking and selection, and ValidatorSet reads at epochs. |
| [consensus/istanbul/engine/engine.go][consensus-istanbul-engine-engine-go] | Epoch header preparation, epoch list verification, and council-update conditions. |
| [consensus/istanbul/backend/engine.go][consensus-istanbul-backend-engine-go] | Snapshot replacement at the Breakpoint boundary and at epochs. |
| [consensus/istanbul/config.go][consensus-istanbul-config-go] | Council period and validator epoch defaults. |
| [params/config.go][params-config-go] | The PoSA predicate and preset period and epoch values. |

## Contract Sources

| Source | Inspected behavior |
| --- | --- |
| [StakeHub.sol at 5cbc608][stakehub-sol-5cbc608] | `getValidators`, `maxCouncil`, and zero voting power for inactive or under-staked validators. |
| [ValidatorSet.sol at 5cbc608][validatorset-sol-5cbc608] | `updateValidators` and active-validator reads. |

## Calculation Checks

The ranking and tie-break examples and the period and epoch arithmetic in the proposal were checked by hand.
These are arithmetic checks, not output from running the reference client.

## Related Checks on 2026-12-17

| Check | Observed result |
| --- | --- |
| [Registration and rotation](../oip-55/verification.md#local-evm-integration) | The v2.0.12 fixture exercised ValidatorSet deactivation with explicit council updates, without a client election or epoch header. |
| [Council updates](../oip-56/verification.md#release-tests) | Separate tests covered v1.5.0 parent-state selection and [ValidatorSet v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ValidatorSet.sol) execution, including suspended winners, same-block deactivation and deferred replacement. |
| [Election power](../oip-57/verification.md#additional-accounting-checks) | An operator earned 10 on 1,000,000 staked. After partial withdrawal, cancellation and unjailing, `getValidators` counted 1,000,000.001 and excluded 9.999 in accrued rewards. |

## Verification Limits

No live registration, jail or rotation was tested.
The original inspection at `4c0838f` did not run Go or Solidity tests.
The registry's contract sources were neither rebuilt against embedded bytecode nor checked against live deployments.
Historical replay, network activation, deployed binaries and minimum releases remain unverified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[consensus-istanbul-engine-consensus-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/consensus.go
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
[consensus-istanbul-backend-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/backend/engine.go
[consensus-istanbul-config-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/config.go
[params-config-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/config.go
[stakehub-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol
[validatorset-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/ValidatorSet.sol
