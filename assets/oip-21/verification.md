# OIP-21 Implementation Verification

This record describes source inspection performed against [go-cross revision 4c0838f][baseline].
It is supporting evidence for [OIP-21](../../OIPs/oip-21.md), not a definition of protocol requirements or proof of network activation.
The original inspection took place on 2026-10-29.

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

## Validator Registration Checks on 2026-12-17

The [go-cross v1.5.0 registry](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go) still identifies `5cbc608` as the Breakpoint StakeHub source.
The [OIP-55 comparison](../oip-55/verification.md#source-revisions) distinguishes that installation from the later registration ABI.

## Delegation Pool Checks on 2026-12-17

The [OIP-57 release checks](../oip-57/verification.md#release-tests) ran `TestInitSystemContract` in go-cross v1.5.0.
The Breakpoint fixture passed the same pool address to StakeHub and RewardHub without initializing the pool itself.

## Validator Suspension RPC Checks on 2026-12-17

The [OIP-58 comparison](../oip-58/verification.md#release-boundary) found `suspendByValidator` absent in [StakeHub at 5cbc608][stakehub-sol-5cbc608] and v2.0.8, and present in v2.0.9 and v2.0.12.
Code at the proxy address alone does not establish which entry points are available.

## Verification Limits

Initializer argument vectors and runtime hashes were not reproduced for any network.
The original inspection at `4c0838f` did not run Go or Solidity tests.
Contract sources are those named by the client's installation registry. They were not rebuilt to prove byte-for-byte agreement with the embedded runtime, and no deployment inventory was verified.
No historical replay, network activation, deployed binary, or minimum release was verified.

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
