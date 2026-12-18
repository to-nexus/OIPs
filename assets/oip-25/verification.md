# OIP-25 Implementation Verification

Checks on 2026-12-17 and 2026-12-18 compared [OIP-25](../../OIPs/oip-25.md) with [go-cross v1.5.0][release], Solidity builds and archived ONEchain mainnet and ZoneZero state.
The [original inspection](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) was on 2026-10-29.
The cross-contracts links are [internal verification sources](../../README.md#verification-sources).

## Implementation Review

| Client path | Behavior checked |
| --- | --- |
| [Execution credits](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_transition.go#L851-L893) and [beneficiary query](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/api.go#L1160-L1168) | PoSA redirects the full execution and blob fees to coinbase. The RPC still reads chain configuration. |
| [Distribution](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go#L674-L736) | Stop before the first system transaction. Add blob fees only to the call value. |
| [Assembly and import](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L1015-L1193) | Both paths require the RewardHub call. [OIP-19 tests](../oip-19/verification.md#reproducing-the-tests) reject missing, duplicated, modified and reverting calls. |

The approved revisions for the [RewardHub call](https://github.com/to-nexus/go-cross/pull/55#pullrequestreview-4286884152), [PoSA fee recipient](https://github.com/to-nexus/go-cross/pull/59#pullrequestreview-4296860388) and [system transaction classification](https://github.com/to-nexus/go-cross/pull/74#pullrequestreview-5232560793) matched the respective merged Git trees.
These reviews covered the client changes.

## Installed Contracts

[OIP-21's runtime builds](../oip-21/verification.md#runtime-builds) matched the embedded and archived RewardHub implementations at `0xa003`.
Mainnet used [373dfdd](https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/src/RewardHub.sol#L87-L181) and ZoneZero used [c6d634a](https://github.com/to-nexus/cross-contracts/blob/c6d634a6b498d3babd21992082b95c1714030241/src/RewardHub.sol#L87-L181) with identical RewardHub source.
The [system call check](https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/src/SystemBase.sol#L47-L49) requires the coinbase and zero gas price.
The [mainnet StakeHub](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol#L891-L893) checks revocation in addition to the [original ZoneZero checks](https://github.com/to-nexus/cross-contracts/blob/c6d634a6b498d3babd21992082b95c1714030241/src/StakeHub.sol#L869-L871).

At the first PoSA block and at pool activation, read `RewardHub.delegationPool()`, then `crossReserve()` and `protocolReserve()` on that pool.
Read each proxy's [ERC-1967 implementation slot](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/const.go#L25-L27) with `eth_getStorageAt` and fetch the implementation with `eth_getCode`.
Both samples on each network gave the following addresses.

| Network | Contract | Proxy | Implementation |
| --- | --- | --- | --- |
| Mainnet | DelegationPool | `0x000000068122d9bb43b4bcf5497a10edfa9f5e93` | `0x1111111d5dba883671693e21295d67ada57fb873` |
| Mainnet | CrossReserve | `0x000000049edd35909a36f46539c4ac22e81728d5` | `0x4d99ad1f9857acfbee51ff32946f55a91c736037` |
| Mainnet | ProtocolReserve | `0x0000000486c96f703c27474f39c2a831114083f8` | `0xb713f9b8829b89ac970f7fec5e94244cbad28592` |
| ZoneZero | DelegationPool | `0x0000000c5bb5c7b081237b5efafc753d61201b94` | `0x1111111d5dba883671693e21295d67ada57fb873` |
| ZoneZero | CrossReserve | `0x000000088cb1226eca95358aaa275683aa70ed1e` | `0x1111111caae27287dbcc15abb80d78e6a2af0ddb` |
| ZoneZero | ProtocolReserve | `0x000000068155b0fb1132af0614a4628e928894c7` | `0x111111124f987534d347d891e1f53a8c5f28f445` |

Build [373dfdd](https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/foundry.toml) with the OIP-21 dependencies, Solidity 0.8.30, Prague, via IR, 200 optimizer runs and IPFS metadata.

```sh
forge build --offline --remappings 'forge-std-1.10.0/=dependencies/forge-std-1.10.0/src/' \
  src/DelegationPool.sol src/CrossReserve.sol src/ProtocolReserve.sol
```

Insert the left-padded implementation address at each compiler-reported UUPS `__self` immutable offset as in OIP-21.
The complete runtimes matched all six entries, including metadata.
Both [pools](https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/src/DelegationPool.sol#L316-L365) reported `rewardDistributor() = 0x1003`.
[CrossReserve](https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/src/CrossReserve.sol#L128-L137) returned true for `isWithdrawer(pool)` and [ProtocolReserve](https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/src/ProtocolReserve.sol#L161-L168) returned true for `isDepositor(pool)`.

## Archive Checks

From the OIPs repository root, set `GO_CROSS` to a clean [v1.5.0][release] checkout.
The [Go overlay](rewards_test.go) runs local tests first, then reads the [OIP-19 archive endpoints](../oip-19/verification.md#archive-rpc-checks).
All three local tests and both archive runs passed with Go 1.27.1 on darwin/arm64.

```sh
base="$PWD/assets/oip-25"
cd "${GO_CROSS:-../go-cross}" || exit 1
overlay=$(mktemp)
printf '{"Replace":{"%s/consensus/istanbul/engine/oip25_test.go":"%s/rewards_test.go"}}\n' \
  "$PWD" "$base" > "$overlay"
go test -mod=readonly -count=1 -v -overlay="$overlay" ./consensus/istanbul/engine ./core \
  -run '^(TestOIP25_DistributeRewards|TestDistributeRewards|TestFeeDelegationMinedChargesPayer)$'
for network in mainnet testnet; do
  OIP25_RPC="https://$network-archive.onechain.nexus:22001" \
    go test -mod=readonly -count=1 -v -overlay="$overlay" ./consensus/istanbul/engine -run '^TestOIP25_Archive$' || exit 1
done
```

The local engine test used a synthetic blob receipt and a prefunded producer.
The resulting call carried 645,216 wei with a tip of 42,000 wei.
The release tests covered empty, legacy and dynamic-fee batches and a fee payer before PoSA.

At each network's first PoSA block, `getAdmin()` matched the [initializer](../oip-21/verification.md#archive-rpc-checks), `burnAddress()` was `0xdead` and `commissionRate()` was 500.
The ten entries in `getRewardTable()` matched the initial schedule.
The overlay queries `getRewardInfo` against that same historical state before the first tier, at both ends of each interval and after ten intervals.
These queries establish the schedule as configured at the sampled height.

Each row below has one successful system transaction.
The overlay recovers its signer, checks the calldata and value against ordinary receipts and compares all fields of `RewardDistributed` with account and stake changes.
All amounts are wei.

| Network | Block | Ordinary calls | Total fees | Tip | Burned | Pool success |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| Mainnet | 34,808,968 | 0 | 0 | 0 | 0 | false |
| Mainnet | 34,808,986 | 1 | 302404000000000 | 226803000000000 | 75601000000000 | false |
| Mainnet | 34,808,987 | 0 | 0 | 0 | 0 | true |
| Mainnet | 34,808,988 | 0 | 0 | 0 | 0 | true |
| ZoneZero | 29,365,582 | 2 | 531070000000000 | 424856000000000 | 106214000000000 | false |
| ZoneZero | 29,365,583 | 12 | 8317398000000000 | 6568412000000000 | 1748986000000000 | true |
| ZoneZero | 29,365,584 | 1 | 427532000000000 | 320649000000000 | 106883000000000 | true |

All 16 ordinary calls had zero value.
The 11 fee-delegated calls charged their signed payers and left sender balances unchanged.
The other five charged their senders.
The producer, configured beneficiary and RewardHub each had zero net change in every sample.

Before activation, ProtocolReserve received the tip and operator stake stayed unchanged.
The [legacy pool update](https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/src/DelegationPool.sol#L603-L636) explains the simultaneous CrossReserve withdrawal.
At the first PoSA block, the previous checkpoints were 34,807,787 and 29,205,226.
The pool settled 1,181 and 160,356 blocks respectively at 9,512,937,600,000,000,000 wei per block (pool storage slot 9).
On mainnet it also settled one legacy block at 34,808,986.

At activation and the following block, CrossReserve paid 9,512,937,600,000,000,000 wei per block.
Of that amount, 9,037,290,720,000,000,000 went to pooled rewards and 475,646,880,000,000,000 plus the tip increased the operator's stake.
The pool balance increased by the withdrawal plus the tip and ProtocolReserve received zero.

## Contract Tests

With locked dependencies installed, run this command separately at [373dfdd](https://github.com/to-nexus/cross-contracts/blob/373dfdd9ec4b53f7f3efc0516a7b7cfaa7cab0f6/test/RewardHub.t.sol) and [v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/RewardHub.t.sol).

```sh
forge test --offline --match-contract '^(DelegationPoolTest|RewardHubTest|ProtocolReserveTest|CrossReserveTest)$'
```

Foundry 1.9.0 and Solidity 0.8.30 passed 112 tests at 373dfdd and 146 at v2.0.12 with no skips.
The RewardHub suites use a mock pool to force failures.
They cover duplicates, skipped heights, excessive tips, failed burns, retained tips and valid failure returns.
The pool and reserve suites separately check permissions, available funds, empty pools and commission accounting.

To reproduce the additional Breakpoint decoding check, add this test inside `RewardHubTest` at 373dfdd and run `forge test --offline --match-test test_OIP25_malformedPool`.

```solidity
function test_OIP25_malformedPool() public {
    address sender = makeAddr("producer");
    deal(sender, 0.5 ether);
    vm.mockCall(address(poolMock), abi.encodeWithSelector(poolMock.distributeReward.selector), hex"01");
    vm.expectRevert();
    _systemPrank(sender);
    rewardHub.distributeReward{value: 0.5 ether}(sender, 0.3 ether);
    assertEq(sender.balance, 0.5 ether);
    assertEq(BURN_ADDR.balance, 0);
    assertEq(address(rewardHub).balance, 0);
    assertEq(rewardHub.lastDistributedBlock(), DEPLOY_BLOCK - 1);
}
```

The test passed and confirmed rollback of the entire distribution.
In [v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/RewardHub.sol#L155-L205), the corresponding [malformed response test](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/RewardHub.t.sol#L451-L474) preserved the burn and left the tip in RewardHub.
[OIP-56](../oip-56/verification.md#release-tests) covers the later suspension rule and [OIP-57](../oip-57/verification.md#additional-accounting-checks) covers allocation before commission.

## Verification Limits

The matched runtimes and observed balance changes establish the two Breakpoint settlement paths.
Local tests cover invalid calls and payment failures absent from the samples.
Together they support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).

The archive checks did not re-execute whole blocks or reproduce state roots.
The blob test covers fee aggregation only.
Exact client binaries, minimum compatible releases, later contract upgrades and deployment of v2.0.12 remain unverified.
The transition pull request must record the evidence, limits and author and editor accuracy checks.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
