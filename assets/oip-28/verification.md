# OIP-28 Implementation Verification

The original [OIP-28](../../OIPs/oip-28.md) inspection used [go-cross revision 4c0838f][baseline] on 2026-10-29.

References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require access to the cited repositories.

## Source Inspection

| Source | Inspected behavior |
| --- | --- |
| [eth/protocols/eth/permission.go][eth-protocols-eth-permission-go] | Admission decision, the static-dial exception, and bootnode logging. |
| [eth/protocols/eth/handshake.go][eth-protocols-eth-handshake-go] | Admission before the status exchange. |
| [eth/handler.go][eth-handler-go] | Policy enablement and the revalidation sweep. |
| [consensus/istanbul/backend/backend.go][consensus-istanbul-backend-backend-go] | Snapshot-first eligibility. |
| [consensus/istanbul/engine/consensus.go][consensus-istanbul-engine-consensus-go] | StakeHub lookups and caches. |
| [p2p/dial.go][p2p-dial-go] | The static-dial connection flag. |

## Contract Sources

| Source | Inspected behavior |
| --- | --- |
| [StakeHub.sol at 5cbc608][stakehub-sol-5cbc608] | Operator and validator mappings, blacklist, minimum stake, and revocation. |

## Related Checks on 2026-12-17

| Check | Observed result |
| --- | --- |
| [Rotation](../oip-55/verification.md#local-evm-integration) | [StakeHub v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol) retained the old mapping but `isEligibleValidator` rejected the old address and accepted its replacement. |
| [Lifecycle](../oip-56/verification.md#additional-transition-checks) | A funded current address qualified during suspension, during jail after blacklist removal and after revocation. Separate [go-cross v1.5.0 tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus_test.go) exercised the direct query and fallback after a revert. |
| [Stake](../oip-57/verification.md#additional-accounting-checks) | Withdrawing below the minimum removed eligibility. Cancellation restored it while jail kept election power at zero. |
| [Browser access](../oip-59/verification.md#in-process-protocol-checks) | A controlled checker closed the session on an initial lookup error. A later error or change to eligible status returned `7` per item without calling the pool. |

## Verification Limits

The original admission checks did not connect to a live peer or exercise cache expiry.
The original inspection at `4c0838f` did not run Go or Solidity tests.
The registry's contract sources were neither rebuilt against embedded bytecode nor checked against live deployments.
Historical replay, network activation, deployed binaries and minimum releases remain unverified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[eth-protocols-eth-permission-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/protocols/eth/permission.go
[eth-protocols-eth-handshake-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/protocols/eth/handshake.go
[eth-handler-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/handler.go
[consensus-istanbul-backend-backend-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/backend/backend.go
[consensus-istanbul-engine-consensus-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/consensus.go
[p2p-dial-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/p2p/dial.go
[stakehub-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol
