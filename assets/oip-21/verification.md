# OIP-21 Implementation Verification

The original [OIP-21](../../OIPs/oip-21.md) inspection used [go-cross revision 4c0838f][baseline] on 2026-10-29.

References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require access to the cited repositories.

## Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [contracts/upgrade.go][contracts-upgrade-go] | Registry entries, chain-ID-0 fallback, Prague before Breakpoint, PoSA gating of the whole Breakpoint entry, code and storage writes, nonce on new accounts, and initializer arguments. |
| [contracts/const.go][contracts-const-go] | System addresses, the ERC-1967 implementation slot, and the disabled-initializer slot and value. |
| [core/types/istanbul.go][core-types-istanbul-go] | Normalization of configured BLS keys to 48 bytes. |
| [consensus/istanbul/engine/engine.go][consensus-istanbul-engine-engine-go] | Registry application and initialization calls during finalization and block assembly. |
| [params/config.go][params-config-go] | The `IsOnPrague` and `IsOnBreakpoint` boundary predicates. |
| [contracts/upgrade_test.go][contracts-upgrade-test-go] | Existing Breakpoint runtime code-hash checks. |

## Contract Sources

| Source | Inspected behavior |
| --- | --- |
| [ValidatorSet.sol at 5cbc608][validatorset-sol-5cbc608] | `initialize` arguments. |
| [StakeHub.sol at 5cbc608][stakehub-sol-5cbc608] | `initialize` arguments. |
| [RewardHub.sol at 373dfdd][rewardhub-sol-373dfdd] | `initialize` arguments. |
| [ValidatorSlash.sol at 5cbc608][validatorslash-sol-5cbc608] | `initialize` arguments. |

## Related Checks on 2026-12-17

| Check | Observed result |
| --- | --- |
| [Historical initializers](../oip-19/verification.md#historical-initializers) | All four mainnet inputs matched the v1.5.0 registry. ZoneZero used earlier ValidatorSet and ValidatorSlash calls. |
| [Registration](../oip-55/verification.md#source-revisions) | The [v1.5.0 registry](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go) still pins StakeHub to `5cbc608`, before the new registration ABI. |
| [Pool setup](../oip-57/verification.md#release-tests) | In v1.5.0, `TestInitSystemContract` passed the same pool address to StakeHub and RewardHub without initializing the pool. |
| [Suspension RPC](../oip-58/verification.md#release-boundary) | `suspendByValidator` was absent at [5cbc608][stakehub-sol-5cbc608] and v2.0.8 but present in v2.0.9 and v2.0.12. Proxy code alone cannot establish support. |

## Verification Limits

The OIP-19 checks compared calldata with archived transactions.
Independent runtime builds and standalone initializer vectors remain open.
The original inspection at `4c0838f` did not run Go or Solidity tests.
The registry's contract sources were neither rebuilt against embedded bytecode nor checked against live deployments.
Full historical replay, deployed binaries and minimum releases remain unverified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[contracts-upgrade-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/contracts/upgrade.go
[contracts-const-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/contracts/const.go
[core-types-istanbul-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/types/istanbul.go
[consensus-istanbul-engine-engine-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/engine.go
[params-config-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/params/config.go
[contracts-upgrade-test-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/contracts/upgrade_test.go
[validatorset-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/ValidatorSet.sol
[stakehub-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol
[rewardhub-sol-373dfdd]: https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/src/RewardHub.sol
[validatorslash-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/ValidatorSlash.sol
