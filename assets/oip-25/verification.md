# OIP-25 Implementation Verification

The original [OIP-25](../../OIPs/oip-25.md) inspection used [go-cross revision 4c0838f][baseline] on 2026-10-29.

References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require access to the cited repositories.

## Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [core/state_transition.go][core-state-transition-go] | Crediting the effective gas price and blob fee to the coinbase under PoSA. |
| [consensus/istanbul/engine/consensus.go][consensus-istanbul-engine-consensus-go] | Fee sums and the `distributeReward` call. |
| [consensus/istanbul/engine/engine.go][consensus-istanbul-engine-engine-go] | Call order and abort on reward failure. |
| [internal/ethapi/api.go][internal-ethapi-api-go] | The `eth_beneficiary` result under PoSA. |
| [contracts/upgrade.go][contracts-upgrade-go] | The RewardHub source revision named by the registry. |

## Contract Sources

| Source | Inspected behavior |
| --- | --- |
| [RewardHub.sol at 373dfdd][rewardhub-sol-373dfdd] | Per-block checkpoint, tip clamp, burn transfer and retention, reward table, commission, and the pool call. |
| [DelegationPool.sol at 373dfdd][delegationpool-sol-373dfdd] | Handling of a zero operator, inactive PoSA, and no stake. |
| [StakeHub.sol at 5cbc608][stakehub-sol-5cbc608] | `validatorToActiveOperator`. |

## Calculation Checks

The fee totals `F = 252000` and `T = 42000` and the commission formula in the proposal were checked by hand.
These are arithmetic checks, not output from running the reference client.

## Related Checks on 2026-12-17

| Check | Observed result |
| --- | --- |
| [Suspended producer](../oip-56/verification.md#release-tests) | In the [StakeHub suite](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/StakeHub.t.sol), `test_distributeReward_suspendedProducerEarnsCommissionAndTipUntilJailed` used [RewardHub v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/RewardHub.sol) and its [pool](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/DelegationPool.sol). Commission and a one-ether tip went to the producer's stake despite zero power, then to ProtocolReserve after jail. |
| [Settlement](../oip-57/verification.md#additional-accounting-checks) | Rewards accrued before commission was deposited. In the [RewardHub suite](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/RewardHub.t.sol), a malformed pool response reverted the self-call, preserving the reserve balance and retaining the tip in RewardHub. |

## Verification Limits

The DelegationPool and reserve versions in use on any network were not established.
The original inspection at `4c0838f` did not run Go or Solidity tests.
The registry's contract sources were neither rebuilt against embedded bytecode nor checked against live deployments.
Historical replay, network activation, deployed binaries and minimum releases remain unverified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[core-state-transition-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/state_transition.go
[consensus-istanbul-engine-consensus-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/consensus.go
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
[internal-ethapi-api-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/internal/ethapi/api.go
[contracts-upgrade-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/contracts/upgrade.go
[rewardhub-sol-373dfdd]: https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/src/RewardHub.sol
[delegationpool-sol-373dfdd]: https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/src/DelegationPool.sol
[stakehub-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol
