# OIP-26 Implementation Verification

On 2026-12-18, checks compared [OIP-26](../../OIPs/oip-26.md) with [go-cross v1.5.0][release], 13 archived blocks and six cross-contracts revisions.
The [original inspection](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) on 2026-10-29 preceded parent certificates.

## Implementation Review

The approved revisions for [target ordering](https://github.com/to-nexus/go-cross/pull/58#pullrequestreview-4294706577), [validator sorting](https://github.com/to-nexus/go-cross/pull/67#pullrequestreview-4483487171) and [v1.4.2](https://github.com/to-nexus/go-cross/pull/94#pullrequestreview-5823460313) matched the respective merged trees.
The target selection and mitigation file was unchanged between that release merge and v1.5.0.
These approvals cover client changes.

| Client path | Behavior checked |
| --- | --- |
| [Selection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go#L440-L559) and [round robin](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/validator/default.go#L134-L158) | The grandparent supplies the last author and the snapshot. Deduplication and byte sorting precede ABI encoding. |
| [Round and signer filter](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go#L561-L633) and [certificate verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L745-L769) | Bravo reads the certified round and uses the snapshot for each parent in the window. |
| [Mitigation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go#L637-L669), [import and assembly](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L1056-L1184) | Selection errors skip the slash step in finalization. A missing successful optional call after Bravo fails import. A failed parent-list query skips mitigation. |

## Historical Replay

The [replay test](replay_test.go) pins the block hashes and checks the chain ID, transaction root and parent links.
It reads the raw block, headers and `debug_executionWitness` from the archive.
The latest epoch at or before the grandparent supplies the starting address and key pairs.
The test verifies the parent's header and aggregate, applies any parent rotation through the backend and verifies the child's header and required certificate.
It runs the full state processor from the parent root with the archive as the contract reader.
All 13 blocks reproduced gas used, bloom, requests hash, receipt root and state root.

| Network | Block | Observed result |
| --- | ---: | --- |
| Mainnet | 51,323,794 | Parent round 1. One report raised the count from 1 to 2. |
| Mainnet | 51,385,589 | Mitigation cleared both tracked operators at threshold 300 and divisor 4. |
| ZoneZero | 44,754,720 | Parent round 3. The call contained three missed proposers in address order. |
| ZoneZero | 44,755,200 | Parent round 1. A report raised the departing member's count from 75 to 76. The epoch published four members in place of five. |
| ZoneZero | 44,755,201 and 44,756,701 | The children used the four-member and restored five-member sets respectively. Neither had a report. |
| ZoneZero | 44,816,406 | At threshold 100 and divisor 4, mitigation reduced 76 to 51 and removed four other records. |
| ZoneZero | 44,834,405–44,834,407 | Bravo introduced the first parent certificate at 44,834,406. All three rounds were zero and no report was due. |
| ZoneZero | 44,902,806, 44,989,206 and 45,075,606 | Successive mitigations reduced 51 to 26, then 1, then removed the record. |

For the three nonzero rounds the test independently enumerated missed turns and compared the sorted calldata with the mined transaction.
All sampled ValidatorSlash receipts succeeded.
Reports preceded distribution and mitigation followed distribution before the council update.

The replay test also removes mitigation from a copy of each of the five affected blocks.
The [OIP-36 results](../oip-36/verification.md#historical-replay) distinguish the pre-Bravo council transaction mismatch from rejection at the mitigation step after Bravo.

Separate `eth_call` checks at each report or mitigation block and its parent compared `getSlashInfo(address)` and `getSlashedValidators()` with the logs.
The tracked operators were `0x71deb7489f14abda95f49ba84b6dd3c369b38274` on mainnet and `0x83dd61e67ebfb60bb4bc3f814d8095cb50217aaa` on ZoneZero.
The configured reductions were 75 on mainnet and 25 on ZoneZero, compared with 12 at initialization.

Run the following commands from the OIPs root with `GO_CROSS` pointing to [v1.5.0][release].
The archive test requires `debug_getRawBlock` and `debug_executionWitness`.

```sh
(
  set -eu
  base="$PWD/assets/oip-26"
  cd "${GO_CROSS:-../go-cross}"
  overlay=$(mktemp)
  printf '{"Replace":{"%s/consensus/istanbul/backend/oip26_test.go":"%s/replay_test.go"}}\n' \
    "$PWD" "$base" > "$overlay"
  for net in mainnet testnet; do
    OIP26_RPC="https://$net-archive.onechain.nexus:22001" \
      go test -mod=readonly -count=1 -v -overlay="$overlay" \
        ./consensus/istanbul/backend -run '^TestOIP26_Replay$'
  done
)
```

## Signed Rotation

The [rotation test](rotation_test.go) covers a nonzero certified round absent from the Bravo archive samples.
It uses addresses and BLS scalars 1 through 4, with the snapshot changing from `[1, 2, 3]` to `[2, 3, 4]` after height 300.
Six signed parent certificates end at height 302.
The local copy of block 301 has a valid round-zero seal, while its child certifies round one for the same hash.
With author 2 at height 300, the missed proposer is 3.

Certificate bits `[0, 2]` for block 300 include address 3 and remove the target.
Bits `[0, 1]` include address 2 at the position later held by 3, leaving 3 as the target.
The release tests also cover the inclusive sixth certificate, exclusion of the seventh, missing certificates, invalid seals, mitigation and [optional calls](../oip-19/verification.md#reproducing-the-tests).
All five top-level tests passed with Go 1.27.1.

```sh
(
  set -eu
  base="$PWD/assets/oip-26"
  cd "${GO_CROSS:-../go-cross}"
  overlay=$(mktemp)
  printf '{"Replace":{"%s/consensus/istanbul/engine/oip26_test.go":"%s/rotation_test.go"}}\n' \
    "$PWD" "$base" > "$overlay"
  go test -mod=readonly -count=1 -v -overlay="$overlay" \
    ./consensus/istanbul/engine \
    -run '^(TestOIP26_RecentSigner|TestEngine_OfflineProposers|TestEngine_Finalize|TestEngine_MitigateSlashedValidators|TestEngineVerifyParentCommit)$'
)
```

## Contract Versions

The cross-contracts links below are [internal verification sources](../../README.md#verification-sources).
[OIP-21](../oip-21/verification.md#runtime-builds) identifies the initial system contracts and the ZoneZero Alpha replacement.
Both initial revisions use the [pool source checked under OIP-25](../oip-25/verification.md#installed-contracts).

| Sample | Revision | Counting and mitigation | Penalty | Pool |
| --- | --- | --- | --- | --- |
| ZoneZero Breakpoint | [c6d634a](https://github.com/to-nexus/cross-contracts/tree/c6d634a6b498d3babd21992082b95c1714030241) | [ValidatorSlash](https://github.com/to-nexus/cross-contracts/blob/c6d634a6b498d3babd21992082b95c1714030241/src/ValidatorSlash.sol#L40-L120) | [StakeHub](https://github.com/to-nexus/cross-contracts/blob/c6d634a6b498d3babd21992082b95c1714030241/src/StakeHub.sol#L418) | [DelegationPool](https://github.com/to-nexus/cross-contracts/blob/c6d634a6b498d3babd21992082b95c1714030241/src/DelegationPool.sol#L372) |
| Mainnet Breakpoint | [5cbc608](https://github.com/to-nexus/cross-contracts/tree/5cbc608bd77ef186120308ec8219a016197efba2) | [ValidatorSlash](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/ValidatorSlash.sol#L45-L136) | [StakeHub](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol#L420) | [DelegationPool](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/DelegationPool.sol#L372) |
| Mainnet reports | [v2.0.8](https://github.com/to-nexus/cross-contracts/tree/b93e2c5102dc793bdc1bced34554e98e66cb9ed7) | [ValidatorSlash](https://github.com/to-nexus/cross-contracts/blob/b93e2c5102dc793bdc1bced34554e98e66cb9ed7/src/ValidatorSlash.sol#L45-L149) | [StakeHub](https://github.com/to-nexus/cross-contracts/blob/b93e2c5102dc793bdc1bced34554e98e66cb9ed7/src/StakeHub.sol#L451) | [DelegationPool](https://github.com/to-nexus/cross-contracts/blob/b93e2c5102dc793bdc1bced34554e98e66cb9ed7/src/DelegationPool.sol#L495) |
| ZoneZero reports | [v2.0.10](https://github.com/to-nexus/cross-contracts/tree/37c49824b3e990344fe8bb83b23d153e934c851c) | [ValidatorSlash](https://github.com/to-nexus/cross-contracts/blob/37c49824b3e990344fe8bb83b23d153e934c851c/src/ValidatorSlash.sol#L45-L149) | [StakeHub](https://github.com/to-nexus/cross-contracts/blob/37c49824b3e990344fe8bb83b23d153e934c851c/src/StakeHub.sol#L463) | [DelegationPool](https://github.com/to-nexus/cross-contracts/blob/37c49824b3e990344fe8bb83b23d153e934c851c/src/DelegationPool.sol#L517) |
| ZoneZero later sample | [2b51dea](https://github.com/to-nexus/cross-contracts/tree/2b51dea00aa92fd51e921ebf18171dd522aa7d7d) | [ValidatorSlash](https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/ValidatorSlash.sol#L48-L163) | [StakeHub](https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/StakeHub.sol#L469) | [DelegationPool](https://github.com/to-nexus/cross-contracts/blob/2b51dea00aa92fd51e921ebf18171dd522aa7d7d/src/DelegationPool.sol#L517) |
| Local release | [v2.0.12](https://github.com/to-nexus/cross-contracts/tree/180efbbbf54838097759aa245c21b1a15451bfa9) | [ValidatorSlash](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ValidatorSlash.sol#L48-L163) | [StakeHub](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol#L469) | [DelegationPool](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/DelegationPool.sol#L517) |

At the report and mitigation heights above, the ERC-1967 slots at `0x1001`, `0x1002`, `0x1004` and the pool returned by `StakeHub.delegationPool()` were constant within each network.
The following comparisons used `eth_getCode` at the indicated heights.
Build each revision with Solidity 0.8.30, Prague, via IR and 200 optimizer runs.
Insert each implementation address at the compiler-reported UUPS immutable offsets as in OIP-21.
The complete runtime bytes matched all four implementations in each row.

| Network and block | Matching build | ValidatorSet | StakeHub | ValidatorSlash | DelegationPool |
| --- | --- | --- | --- | --- | --- |
| Mainnet 51,323,794 | v2.0.8 | `0x6901d7bdc3fdd5bbb4cd3f4a94164b740000a001` | `0xb0029813993e796474c03e2500bd77483000a002` | `0xc2d702d6c510c6100c7031c60371c6435000a004` | `0x1111111ce67040afedcc6bf5f3e93b06e710f823` |
| ZoneZero 44,755,200 | v2.0.10 | `0xaa61db391974531cd30d3fd87d77a4995000a001` | `0x218737dca81fa3ab597153cd5c928ded6000a002` | `0xc2d702d6c510c6100c7031c60371c6435000a004` | `0x111111167544128a42c5af2d14e2e6e2358e1f24` |
| ZoneZero 48,127,083 | `2b51dea` | `0x645bef4408fa007b1505b3c9b721a309b000a001` | `0x9a9c3f2bf45c4d8630795c8ac10e4de1e000a002` | `0xf8eb012da782ae30bc964a389178cfaf8000a004` | `0x111111100433f51b53001a65f113ff81660e3aef` |

ZoneZero block 48,127,083 had hash `0xa513444550166c8fa01e41c0e00982bea6860bdb7c6ac71616853627ac413f70` and a threshold of 300.
This later check sampled code and settings only.
ValidatorSlash, ValidatorSet and DelegationPool also matched v2.0.12, but StakeHub differed.
A runtime match alone cannot identify a unique release or its first deployment.

## Contract Tests

Use disposable cross-contracts exports in `CONTRACT_BUILDS` named as below, with the revision's source, tests, Foundry configuration and installed dependencies.
The checks used Foundry 1.9.0, OpenZeppelin Contracts and Contracts Upgradeable 5.4.0 and forge-std 1.15.0.

```sh
(
  set -eu
  testfile="$PWD/assets/oip-26/OfflinePenalty.t.sol"
  for entry in c6d634a:0 5cbc608:1 v2.0.8:2 v2.0.10:2 2b51dea:3 v2.0.12:3; do
    dir="$CONTRACT_BUILDS/${entry%:*}"
    cp "$testfile" "$dir/test/"
    (cd "$dir" && OIP26_PROFILE=${entry#*:} forge test --offline \
      --match-path test/OfflinePenalty.t.sol)
  done
)
for v in 2b51dea v2.0.12; do
  (cd "$CONTRACT_BUILDS/$v" && forge test --offline \
    --match-test 'test_retryOfflinePenalty_executesOnceAfterAnotherValidatorReturns')
done
```

The [Foundry test](OfflinePenalty.t.sol) installs the six contract runtimes directly with fresh storage and initializes two validator records with placeholder signer bytes.
Each operator stakes 1,000,000 tokens.
The test calls ValidatorSlash as coinbase at gas price zero and uses the actual council, hub, pool and reserve code.
All five tests passed on each of the six revisions.

| Case | Observed result |
| --- | --- |
| Duplicate address | Original ZoneZero reverted with `OncePerBlock()`. The other revisions counted one report. |
| Mitigation | At 50/4, the installation versions reduced 20 to 8 in the reporting block. Later versions waited until the next block. The next eligible reduction removed the record. |
| Jail and release | Report 50 moved 10,000 tokens to ProtocolReserve. Release failed before two days and again with insufficient stake. Restoring stake allowed release without rejoining ValidatorSet. |
| Mature withdrawal | With 3,000 staked and 997,000 queued, the slash consumed the stake and 7,000 of the unclaimed payout, preserving its maturity. |
| Both operators reach 50 in one batch | The initial versions rolled back both reports to 49 and moved no funds. The other versions retained the first penalty. Later mitigation reduced the second count to 38 in v2.0.8 and v2.0.10, while the pending versions kept 50. |

The two additional StakeHub retry tests passed at `2b51dea` and v2.0.12.
A failed retry preserved the pending flag.
After another member returned and the address changed, retry targeted the current address and transferred the penalty exactly once.

## Verification Limits

Replay trusted the archive's starting epoch pairs and parent-state queries.
The signed rotation supplied snapshots directly and tested certificates and target selection in isolation.
No sampled block reached a jail threshold, executed a pending retry or combined a rotation with Bravo activation.
The contract tests isolated threshold and failure paths from historical proxy storage and block production.
Mainnet Bravo activation, exact upgrade dates, deployed client binaries and independent-client agreement remain unverified.

The archived state roots, signed selection cases and contract tests support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).
The transition pull request must record the evidence, limits and author and editor accuracy checks.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
