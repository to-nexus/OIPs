# OIP-28 Implementation Verification

This record describes source inspection performed against [go-cross revision 4c0838f][baseline].
It is supporting evidence for [OIP-28](../../OIPs/oip-28.md), not a definition of protocol requirements or proof of network activation.
The original inspection took place on 2026-10-29.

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

## Validator Registration Checks on 2026-12-17

After a consensus address update, the [OIP-55 integration checks](../oip-55/verification.md#local-evm-integration) confirmed that the old reverse mapping was retained.
In [StakeHub v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol), `isEligibleValidator` returned false for the old address and true for its replacement.
This check covered the contract predicate only.

## Validator Lifecycle Checks on 2026-12-17

The [OIP-56 transition checks](../oip-56/verification.md#additional-transition-checks) confirmed that a funded, current address passed the contract predicate during suspension, during jail after blacklist removal and after revocation.
Separate [go-cross v1.5.0 tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus_test.go) exercised `isEligibleValidator` and the fallback to individual lookups after a revert.

## Delegation Pool Checks on 2026-12-17

In the [OIP-57 validator example](../oip-57/verification.md#additional-accounting-checks), a below-minimum withdrawal made `isEligibleValidator` false.
Cancelling the request restored eligibility at the contract while election power remained zero during jail.

## Browser Transaction Checks on 2026-12-17

The [OIP-59 protocol checks](../oip-59/verification.md#in-process-protocol-checks) used a controlled local validator checker.
An initial lookup error closed the session before submission.
A lookup error or a change to eligible status at the second check returned code `7` for each transaction without calling the underlying pool.

## Verification Limits

The original admission checks did not connect to a live peer or exercise cache expiry.
The original inspection at `4c0838f` did not run Go or Solidity tests.
The original inspection used the contract sources named by the client's installation registry. They were not rebuilt to prove byte-for-byte agreement with the embedded runtime, and no deployment inventory was verified.
No historical replay, network activation, deployed binary, or minimum release was verified.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[eth-protocols-eth-permission-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/protocols/eth/permission.go
[eth-protocols-eth-handshake-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/protocols/eth/handshake.go
[eth-handler-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/handler.go
[consensus-istanbul-backend-backend-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/backend/backend.go
[consensus-istanbul-engine-consensus-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/consensus.go
[p2p-dial-go]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/p2p/dial.go
[stakehub-sol-5cbc608]: https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol
