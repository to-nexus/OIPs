# OIP-56 Implementation Verification

The 2026-12-17 release checks and 2026-12-21 archive and fork checks cover [OIP-56](../../OIPs/oip-56.md).
References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require repository access.

## Source Revisions

The reference contracts match [cross-contracts at `2b51dea`][zone].
The [v2.0.12 changes][reward-change] introduce a separate reward lookup and skip balance reads for inactive operators when computing election power.

| Component | Implementation |
| --- | --- |
| StakeHub | [Revocation, release and maintenance][entry], [status and power][views], [jail and last-validator checks][guards] and [ValidatorAccount forwarding][account]. |
| ValidatorSet | [Suspension and deactivation][flags] and [filtering or deferring a council update][replace]. |
| ValidatorSlash | [Deferred penalties and retries][slash] after a failed jail check. |
| RewardHub and DelegationPool | [Beneficiary lookup][reward] and [allocation of unpaid commission and tips][pool]. |
| go-cross v1.5.0 | [Epoch verification and election][engine], [snapshot updates][snapshot] and [peer eligibility][peers]. |

## Deployed Contracts

At each height, use the [archive endpoints](../oip-32/verification.md#archive-checks) to read the ERC-1967 implementation slot with `eth_getStorageAt` and the implementation runtime with `eth_getCode`.
The checks covered ValidatorSet (`0x1001`), StakeHub (`0x1002`), RewardHub (`0x1003`) and ValidatorSlash (`0x1004`).
The builds used Solidity 0.8.30, Prague, via IR and 200 optimizer runs.
The complete runtime bytes of all four contracts matched each listed build after [inserting the UUPS immutable addresses](../oip-21/verification.md#runtime-builds).

| Network | Block | Matching build | Maintenance behavior |
| --- | ---: | --- | --- |
| Mainnet (612055) | 52,350,400 | [v2.0.8][old] | Operator suspension deactivates the address. |
| ZoneZero (612044) | 44,747,848 | [v2.0.8][old] | Clearing the deadline leaves the address inactive. |
| ZoneZero | 44,755,088 | [v2.0.10][retained] | Both entry points synchronize the deadline. Suspended incumbents can survive council replacement. |
| ZoneZero | 46,914,879 | [v2.0.11][filtered] | Council replacement omits suspended winners and can defer. |
| ZoneZero | 47,500,609 and 48,373,287 | [`2b51dea`][zone] | The same council rules apply. RewardHub still calls `validatorToActiveOperator`. |

ValidatorSet and ValidatorSlash in the last row also matched v2.0.12.
StakeHub and RewardHub differed from that release.
A match identifies compatible bytecode and cannot establish a unique source revision.

### Upgrade Boundaries

The `Upgraded(address)` logs and proxy slots put the StakeHub upgrade at 44,747,849 and the ValidatorSet upgrade at 44,747,899.
The following independent `eth_call` simulations used the operator and validator below, deadline `2000000000` and no state overrides.

| ZoneZero block | Operator calling `suspend` | Validator calling `suspendByValidator` |
| ---: | --- | --- |
| 44,747,848 | Success | Empty revert data |
| 44,747,849 and 44,747,898 | Empty revert data | Empty revert data |
| 44,747,899 | Success | Success |

The intermediate pair lacked the ValidatorSet method required by the new StakeHub.
The next ValidatorSet upgrade at 46,914,698 changed how suspended members survive replacement.
The [fork checks](#additional-transition-checks) exercise both sides of that boundary with the same StakeHub.

## Maintenance on ZoneZero

For each transaction, compare the receipt status, block hash and transaction index with `eth_getBlockByNumber`.
Read the suspension, membership, election power and beneficiary at explicit block heights.
The transactions below succeeded.

### Operator Request

Operator `0x83dd61e67ebfb60bb4bc3f814d8095cb50217aaa` mapped to validator `0x3aee6025948c380cd0e4e71cbb041337cc0e2c4e`.
The two calls to the operator emitted `ValidatorSuspended` from StakeHub.
The first entry in `getValidatorDescriptions(0,1)` retained a balance of `48409967455835206873488007` wei throughout the sampled transition.

| Block | Observation |
| ---: | --- |
| 44,755,087 | Status `2`. Election power equaled the balance. |
| 44,755,088 | `suspend(1794214800)` set status `4` and zero power. ValidatorSet retained the address as inactive. |
| 44,755,200 | The epoch header omitted the address. Its child used a four-member snapshot. |
| 44,756,458 | The operator was still suspended and the address was still a member. |
| 44,756,459 | `suspend(0)` restored status `2` and full power. ValidatorSet reported the address active again. |
| 44,756,700 | The epoch header included the address again. Its child used five members. |

The [OIP-26 replay](../oip-26/verification.md#historical-replay) passed again for blocks 44,755,200, 44,755,201 and 44,756,701 with go-cross v1.5.0.
It checked header validity and reproduced the receipt and state roots.

### Validator Request and Reward

Validator `0x53bdc4196454c15af773bf00d3b4bc1bc913b751` called StakeHub directly for operator `0x1ff80eab19c61915ef0ec7752163d72e7274416b`.

| Block | Observation |
| ---: | --- |
| 45,014,338 | `suspendByValidator(1794470280)` made the address inactive. `validatorToActiveOperator` returned zero. |
| 45,014,345 | The suspended validator produced this block. The successful `RewardDistributed` event reported a zero beneficiary, zero paid commission and fee, and `476275716000000000` wei unpaid. |
| 45,015,475 | The same address extended maintenance to `1794473880`. |
| 45,015,597 | The same address cleared maintenance. ValidatorSet reported it active and the reward lookup returned the operator. |

The [OIP-25 settlement rule](../../OIPs/oip-25.md#producer-eligibility-during-maintenance) accounts for the unpaid amount.
The block commission was `475646880000000000` wei and the tip in the distribution call was `628836000000000` wei.
These calls establish use of the validator address without identifying the tool that submitted them.

## Release Tests

Run the following command in each contract source export with its locked dependencies installed.

```sh
forge test --offline --match-contract '^(StakeHubTest|ValidatorSetTest|ValidatorSlashTest|RewardHubTest|ValidatorAccountTest)$'
```

Foundry 1.9.0 and Solidity 0.8.30 reported no failures or skips.

| Revision | StakeHub | ValidatorSet | ValidatorSlash | RewardHub | ValidatorAccount | Passed |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| [v2.0.11][filtered] | 71 | 23 | 19 | 35 | 8 | 156 |
| [`2b51dea`][zone] | 70 | 23 | 19 | 35 | 9 | 156 |
| [v2.0.12][release] | 71 | 23 | 19 | 35 | 9 | 157 |

The suites cover rotation during maintenance, election boundaries, same-block deactivation, last-member protection, penalty retries, manager permissions and settlement.
The [v2.0.12 producer test][producer] paid commission and tip during suspension and withheld both after jail.
At v2.0.10, all 34 compatibility tests selected below passed.

```sh
forge test --offline --match-contract '^(StakeHubTest|ValidatorSetTest)$' --match-test '^test_(suspend|updateValidators)'
```

In go-cross v1.5.0, the following 13 engine tests and one backend test passed with Go 1.27.1 on darwin/arm64.

```sh
go test -mod=readonly -count=1 -v ./consensus/istanbul/engine ./consensus/istanbul/backend \
  -run '^Test(Backend_IsValidatorAt|GetCurrentValidators|VerifyValidators|UpdateValidatorSet|SlashValidators|SlashValidatorsRevert|Engine_MitigateSlashedValidators|DistributeRewards|SelectActiveCouncil|ComputeNextCouncil|ComputeNextCouncilMatchesUpdateValidatorSet|VerifyValidatorsBoundaryCoincidence|PrepareValidatorsBoundaryCoincidence|Engine_QueryEligibleValidator)$'
```

## Additional Transition Checks

Run the [six fork tests](ValidatorLifecycle.t.sol) from the OIPs root.
Set `CROSS_CONTRACTS` to a disposable export of [`2b51dea`][zone] with its locked dependencies and the `testnet_archive` RPC alias.
The compiler runs offline, but the forks require archive access.

```sh
(
  set -eu
  cp assets/oip-56/ValidatorLifecycle.t.sol "$CROSS_CONTRACTS/test/"
  cd "$CROSS_CONTRACTS"
  forge test --offline --match-path test/ValidatorLifecycle.t.sol -vvv
)
```

All six passed against the deployed proxy code on local forks.
The tests simulate callers and supply council inputs directly.

| Case | Result |
| --- | --- |
| Separate proxy upgrades | Clearing after suspension left the address inactive at 44,747,848. Suspension reverted at 44,747,849. At 44,747,899 the validator cleared an operator request and resumed activity. |
| Council replacement during maintenance | Electing another member retained the suspended incumbent at 46,914,697 and omitted it at 46,914,698 and 48,373,287. At `T` the status was `4` with zero power. At `T + 1` full power returned with status `2` when retained and `1` when omitted. |
| Only winner suspended | Replacement deferred. At `T`, `suspendByValidator(T)` cleared the deadline and restored status `2`. |
| Suspended producer | On the 48,373,287 fork the full commission and a one-token tip were unpaid. Operator stake stayed unchanged. |
| Suspension, blacklist, removal, release, clear and revocation | Status followed `2 → 4 → 0 → 3 → 4 → 1 → 0`. Clearing while jailed reverted. Unjailing at the deadline preserved maintenance. |
| One active council member with several active operators | Blacklisting and full withdrawal both reverted with `NotEnoughValidators`. Membership, blacklist state and stake were unchanged. |

With sufficient stake and no blacklist entry, the current address remained eligible for [peer admission](../../OIPs/oip-28.md#identity-and-eligibility) during suspension, during jail after blacklist removal and after revocation.

## Verification Limits

The historical replay used the archive's starting snapshot and parent-state queries.
The local forks changed state only in memory and did not run consensus or connect peers.
The StakeHub release fixture accepts test BLS proofs at `0xc0`.
The [OIP-55 integration test](../oip-55/verification.md#local-evm-integration) checks real proofs separately.
The samples do not establish mainnet activation of synchronized maintenance, deployment of the v2.0.12 reward rule or the exact client binaries in use.

## Registration Review

The runtime matches, mined maintenance calls, epoch replay and fork tests support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).
The transition pull request must identify this path, summarize the evidence and limits, and record review by affected implementation maintainers.
The author and editor must confirm accuracy before merge.

[old]: https://github.com/to-nexus/cross-contracts/tree/b93e2c5102dc793bdc1bced34554e98e66cb9ed7
[retained]: https://github.com/to-nexus/cross-contracts/tree/37c49824b3e990344fe8bb83b23d153e934c851c
[filtered]: https://github.com/to-nexus/cross-contracts/tree/f5fddd0a87dd24405ccfd660df704c858a9c0604
[zone]: https://github.com/to-nexus/cross-contracts/tree/2b51dea00aa92fd51e921ebf18171dd522aa7d7d
[release]: https://github.com/to-nexus/cross-contracts/tree/180efbbbf54838097759aa245c21b1a15451bfa9
[reward-change]: https://github.com/to-nexus/cross-contracts/commit/180efbbbf54838097759aa245c21b1a15451bfa9
[entry]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/StakeHub.sol#L393-L484
[views]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/StakeHub.sol#L613-L676
[guards]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/StakeHub.sol#L941-L1052
[account]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/utils/ValidatorAccount.sol#L126-L136
[flags]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/ValidatorSet.sol#L90-L106
[replace]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/ValidatorSet.sol#L218-L268
[slash]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/ValidatorSlash.sol#L62-L164
[reward]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/RewardHub.sol#L123-L184
[pool]: https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/DelegationPool.sol#L460-L509
[producer]: https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/StakeHub.t.sol#L737-L769
[engine]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go#L43-L201
[snapshot]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/engine.go
[peers]: https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/backend.go
