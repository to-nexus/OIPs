# OIP-28 Implementation Verification

On 2026-12-18, checks compared [OIP-28](../../OIPs/oip-28.md) with [go-cross v1.5.0][release], two archive services and three StakeHub rotation tests.
The [original inspection](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) on 2026-10-29 covered source only.

## Implementation Review

The [approved peer permissioning revision](https://github.com/to-nexus/go-cross/pull/71#pullrequestreview-4660656773) matched the [merged tree](https://github.com/to-nexus/go-cross/commit/2088524d66c22f25d996a40c42b3ad977e554709).
That review covered the initial implementation.
The checks below use the later synchronous handshake.

| Client path | Behavior checked |
| --- | --- |
| [Node ID](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/p2p/enode/urlv4.go#L199-L205), [local ID](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/backend.go#L395-L404) and [address](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/protocols/eth/permission.go#L71-L82) | The last 20 bytes of the v4 ID give the address of the authenticated node key. |
| [Handler setup](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/handler.go#L255-L264), [decision](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/protocols/eth/permission.go#L94-L191) and [handshake](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/protocols/eth/handshake.go#L38-L50) | The same checker looks up each address at the current head. The local decision precedes Status. |
| [Snapshot](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/backend.go#L517-L537) and [StakeHub](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go#L293-L418) | A snapshot hit takes priority. Under PoSA even a snapshot error leads to the address cache or contract query. |
| [Dial flag](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/p2p/dial.go#L316-L325), [trust changes](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/p2p/server.go#L652-L681) and [sweep](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/handler.go#L639-L699) | The sweep reads current connection flags and uses the handshake decision for every registered peer. |

The [v1.4.3 decision](https://github.com/to-nexus/go-cross/blob/023a1feb21abfe5aca67a9502e262b3f399a521f/eth/protocols/eth/permission.go), Istanbul backend and eligibility query files were byte-identical to v1.5.0.
The [checker setup](https://github.com/to-nexus/go-cross/blob/023a1feb21abfe5aca67a9502e262b3f399a521f/eth/handler.go#L200-L207), [pre-Status check](https://github.com/to-nexus/go-cross/blob/023a1feb21abfe5aca67a9502e262b3f399a521f/eth/protocols/eth/handshake.go#L38-L46) and [sweep](https://github.com/to-nexus/go-cross/blob/023a1feb21abfe5aca67a9502e262b3f399a521f/eth/handler.go#L556-L616) also matched.

## Archive Checks

The `mainnet` and `testnet` archive endpoints at `https://<network>-archive.onechain.nexus:22001` reported `Geth/v1.4.3-stable-023a1feb/linux-arm64/go1.25.0` via `web3_clientVersion`.
The respective `eth_chainId` values were 612055 and 612044.
At reported heads 52,105,642 and 48,128,545, `net_peerCount` returned eight and two.
These responses establish reported client versions and connectivity only.

For each [OIP-24 registration vector](../oip-24/vectors.json), use its `proposer` as the validator and `registration.operator` as the operator.
The following `eth_call` checks used StakeHub at `0x1002` with explicit block numbers.

| Network | Registration block | Later direct query blocks |
| --- | ---: | --- |
| Mainnet | 35,524,406 | 51,323,794 |
| ZoneZero | 29,815,655 | 44,755,200 and 48,127,083 |

At each registration and its parent, `isEligibleValidator` reverted.
The [initial implementations](../oip-24/verification.md#signer-registration) returned zero for `validatorToOperator` on the parent.
After registration, that mapping and `getValidatorAddress` matched the pair, `isBlackListed` was false and `getStakedAmount` exceeded `minValidatorStake` of 10²⁴ base units.
The fallback therefore changed from false to true with a cold cache.

At all three later heights, the direct query returned true for the registered address and false for address `0x01`.
The proxy slots matched the [OIP-26 runtime comparisons](../oip-26/verification.md#contract-versions).
These calls isolate the contract result from snapshot membership and client caches.

## Address Rotation

The cross-contracts links below are [internal verification sources](../../README.md#verification-sources).
Local Foundry tests used the release fixtures with an operator staking the minimum, an address change after one day and a substituted BLS verifier.
Every replacement qualified.

| StakeHub | Previous address after rotation | Relevant code |
| --- | --- | --- |
| Mainnet sample, v2.0.8 | True | [Rotation](https://github.com/to-nexus/cross-contracts/blob/b93e2c5102dc793bdc1bced34554e98e66cb9ed7/src/StakeHub.sol#L321-L339) retains the mapping. The [direct query](https://github.com/to-nexus/cross-contracts/blob/b93e2c5102dc793bdc1bced34554e98e66cb9ed7/src/StakeHub.sol#L854-L857) omits the current-address comparison. |
| ZoneZero sample, v2.0.10 | False | [Direct query](https://github.com/to-nexus/cross-contracts/blob/37c49824b3e990344fe8bb83b23d153e934c851c/src/StakeHub.sol#L893-L897) and [rotation test](https://github.com/to-nexus/cross-contracts/blob/37c49824b3e990344fe8bb83b23d153e934c851c/test/StakeHub.t.sol#L995-L1007). |
| ZoneZero sample, `2b51dea` | False | [Direct query](https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/StakeHub.sol#L854-L858) and [authorized rotation test](https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/test/StakeHub.t.sol#L1180-L1193). |

For v2.0.8, copy the linked v2.0.10 test into a temporary copy of `StakeHubTest` and change only the post-rotation assertion for the old address to `assertTrue`.
Run `forge test --offline --match-test test_isEligibleValidator_oldAddress` in each prepared build.
All three tests passed with Solidity 0.8.30.
The [v2.0.12 rotation](../oip-55/verification.md#local-evm-integration), [lifecycle](../oip-56/verification.md#additional-transition-checks) and [withdrawal checks](../oip-57/verification.md#additional-accounting-checks) cover the later rules.

## Local Peer Checks

The [admission test](admission_test.go) connected three local devp2p servers with separate node keys over in-memory RLPx connections.
It ran the `eth/68` handshake, Istanbul checker and handler sweep with synthetic checkpoint snapshots, controlled StakeHub replies and a virtual clock.
The fixture derived expected addresses directly from the public keys.

| Scenario | Observed result |
| --- | --- |
| Missing local snapshot and state | The local lookup error allowed Status. Once the local snapshot identified a validator, a remote lookup error disconnected the peer and blocked redial before local Status I/O. |
| Address rotation | The old snapshot member and its eligible replacement connected together. The next sweep removed only the old key after it left the snapshot and failed the contract check. |
| StakeHub result changed at a new head | The replacement stayed connected at 30 seconds and disconnected at 60 seconds. Redial failed. A cached negative survived another head change, yielded to snapshot membership and expired after one minute. |
| Trust removed | A trusted ineligible peer connected, lost the exception and disconnected on the next sweep. Redial failed. |

The [fallback test](cache_test.go) raised the minimum from 10 to 11 against stake 10.
At nine minutes the client refreshed four reads and reused the minimum.
At ten minutes it refreshed all five and returned false.

All 19 top-level tests passed with the race detector, including 17 release tests.
The peer test also passed 20 consecutive runs.
Run from the OIPs root with `GO_CROSS` pointing to [v1.5.0][release].
The recorded run used Go 1.27.1.

```sh
(
  set -eu
  base="$PWD/assets/oip-28"
  cd "${GO_CROSS:-../go-cross}"
  overlay=$(mktemp)
  printf '{"Replace":{"%s/eth/oip28_test.go":"%s/admission_test.go","%s/consensus/istanbul/engine/oip28_test.go":"%s/cache_test.go"}}\n' \
    "$PWD" "$base" "$PWD" "$base" > "$overlay"
  go test -race -mod=readonly -count=1 -v -overlay="$overlay" \
    ./eth ./eth/protocols/eth ./consensus/istanbul/backend ./consensus/istanbul/engine \
    -run '^Test(OIP28_.*|EachPeerBounded.*|VerifyPermission.*|PermissionPeers.*|CheckPeerPermissionNilOpen|PermissionBootnodeStillRejected|PeerAllowed|NewIstanbulValidatorCheckerNonIstanbul|IstanbulValidatorCheckerIsValidator|Handshake6[89]|Backend_IsValidatorAt|Engine_QueryEligibleValidator)$'
)
```

## Verification Limits

The local tests used the release handshake and sweep without running full synchronization, discovery or public peer connections.
The archive samples do not identify operator settings, individual admission decisions, deployed binary contents or the first rollout.
The [browser checks](../oip-59/verification.md#in-process-protocol-checks) use a separate development revision.

The matching client paths, observed archive services, historical contract calls and local peer transitions support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior) of this networking policy.
The transition pull request must summarize the evidence and limits and record author and editor confirmation.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
