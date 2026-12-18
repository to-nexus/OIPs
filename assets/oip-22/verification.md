# OIP-22 Implementation Verification

The 2026-12-17 checks compared [OIP-22](../../OIPs/oip-22.md) with [go-cross v1.5.0][release], the [original ZoneZero client][legacy] and archived blocks on both networks.
The [original inspection](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) was on 2026-10-29.
The cross-contracts revisions are [internal verification sources](../../README.md#verification-sources).

## Implementation Review

| Path | Behavior checked |
| --- | --- |
| [PoSA predicate](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L810-L818) and [periods](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/config.go#L266-L282) | PoSA starts at least one second after the configured Breakpoint time. Periods use timestamps and epochs use heights. |
| [Election](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go#L167-L293) | Both the header calculation and the signed update use StakeHub at the parent height. The client trusts the contract to supply one creation time per candidate. |
| [Header preparation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L914-L971) and [verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go#L43-L154) | The coincident epoch uses the election. Other epochs use ValidatorSet or the snapshot fallback. Only the fallback compares addresses without checking the key values. |
| [Snapshot application](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/engine.go#L574-L638) and [seal checks](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L621-L664) | The current set authorizes the block before replacement. The backend checks pair counts at PoSA epochs. Non-epoch PoSA headers cannot publish either list. |

The approved client revisions for [mainnet selection](https://github.com/to-nexus/go-cross/pull/64#pullrequestreview-4387235791), [validator byte ordering](https://github.com/to-nexus/go-cross/pull/67#pullrequestreview-4483487171), [snapshot pair counts](https://github.com/to-nexus/go-cross/pull/74#pullrequestreview-5232560793) and [v1.4.2](https://github.com/to-nexus/go-cross/pull/94#pullrequestreview-5823460313) matched the Git trees of the respective merged commits.
These reviews covered client changes.
The [v1.5.0 election code](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go) and [snapshot application](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/engine.go) are unchanged from v1.4.2.

### Contract and Client Versions

| Scope | Evidence |
| --- | --- |
| Mainnet Breakpoint | [StakeHub](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol#L550-L581) reports creation times and zeroes power for inactive or underfunded candidates. [ValidatorSet](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/ValidatorSet.sol#L57-L96) sorts and deduplicates submitted pairs before installation. |
| First ZoneZero election | [StakeHub](https://github.com/to-nexus/cross-contracts/blob/c6d634a6b498d3babd21992082b95c1714030241/src/StakeHub.sol#L543-L570) returns addresses, keys, powers and a count. The [original election](https://github.com/to-nexus/go-cross/blob/bbfcdb49559801ed8a5bcefa3a312359897489aa/consensus/istanbul/engine/consensus.go#L88-L184) sorted by power alone before truncation. [Header preparation](https://github.com/to-nexus/go-cross/blob/bbfcdb49559801ed8a5bcefa3a312359897489aa/consensus/istanbul/engine/engine.go#L767-L801) used ValidatorSet even at a period change. |
| Later contracts | [Registration and rotation](../oip-55/verification.md#local-evm-integration), [deactivation and deferred updates](../oip-56/verification.md#release-tests) and [election power](../oip-57/verification.md#additional-accounting-checks) were tested separately with cross-contracts v2.0.12. |

[OIP-21](../oip-21/verification.md#runtime-builds) matched the original runtimes to independent builds.
The historical ZoneZero response lacks the creation-time array expected by the mainnet client.
Its [original snapshot code](https://github.com/to-nexus/go-cross/blob/bbfcdb49559801ed8a5bcefa3a312359897489aa/consensus/istanbul/backend/engine.go#L549-L580) also predates explicit vote clearing and the current epoch checks.

## Local Tests

Use a clean go-cross v1.5.0 checkout at `../go-cross` or set `GO_CROSS` to its path.
Run from the OIPs repository root with Go 1.27.1.
The overlays add [election](council_test.go) and [snapshot](snapshot_test.go) checks without editing the client.

```sh
base="$PWD/assets/oip-22"
(
  cd "${GO_CROSS:-../go-cross}" || exit 1
  overlay=$(mktemp)
  printf '{"Replace":{"%s/consensus/istanbul/backend/oip22_snapshot_test.go":"%s/snapshot_test.go","%s/consensus/istanbul/engine/oip22_council_test.go":"%s/council_test.go"}}\n' \
    "$PWD" "$base" "$PWD" "$base" > "$overlay"
  go test -mod=readonly -overlay="$overlay" -count=1 -v ./consensus/istanbul/backend ./consensus/istanbul/engine \
    -run '^(TestOIP22_.*|TestGetCurrentValidators|TestVerifyValidators|TestUpdateValidatorSet|TestSelectActiveCouncil|TestComputeNextCouncil|TestComputeNextCouncilMatchesUpdateValidatorSet|TestVerifyValidatorsBoundaryCoincidence|TestPrepareValidatorsBoundaryCoincidence|TestEngineVerifyCommittedSeals|TestSnapshot|TestSnapshotLoadValidatorsByteSorted)$'
)
```

All 13 top-level tests passed on darwin/arm64.

| Case | Observed result |
| --- | --- |
| `TestOIP22_Snapshot` | The outgoing author applied Breakpoint at height 298. Pending votes and tallies cleared. The configured validator authorized 299 and epoch 300. A premature author and unequal pair counts failed. Only the replacement could authorize 301. |
| `TestOIP22_Council` | At epoch 300 and timestamp 86400, A had a replacement key and power 20, B had zero power, and C and D tied at 10 with the same creation time. With two seats, A and C won even though D appeared first. Verification rejected A's old key. |
| Additional cases | A mismatched power count failed. Empty active arrays caused preparation to copy both snapshot lists. A non-epoch header with lists failed the seal check. |
| [Engine tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus_test.go) | Creation-time ties, truncation, zero limits and power, malformed ValidatorSet responses, missing code, update calldata and coincident boundary preparation and verification. |
| [Backend tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/snapshot_test.go) | A boundary parent supplied in a batch enabled key injection. Persisted and reloaded snapshots preserved byte ordering. |

The [OIP-34 boundary tests](../oip-34/verification.md#boundary-tests) also covered a timestamp jump across Breakpoint.
With no BLS key in the parent snapshot, the proposer failed reveal verification both at and outside an epoch.

## Archive Checks

Run the [archive test](archive_test.go) from the OIPs repository root.
Use v1.5.0 for mainnet and go-cross [`bbfcdb4`][legacy] for ZoneZero.
Both runs require historical state and read-only RPC access.

```sh
archive="$PWD/assets/oip-22/archive_test.go"
check_council_archive() (
  cd "$1" || exit 1
  export OIP22_RPC="$2"
  overlay=$(mktemp)
  printf '{"Replace":{"%s/consensus/istanbul/engine/oip22_archive_test.go":"%s"}}\n' \
    "$PWD" "$archive" > "$overlay"
  go test -mod=readonly -overlay="$overlay" -count=1 -v ./consensus/istanbul/engine -run '^TestOIP22_Archive$'
)
check_council_archive "${GO_CROSS:-../go-cross}" https://mainnet-archive.onechain.nexus:22001
check_council_archive "${GO_CROSS_ZONEZERO:-../go-cross-zonezero}" https://testnet-archive.onechain.nexus:22001
```

Both runs passed.
The checks used the [Breakpoint blocks and initialization transactions](../oip-21/verification.md#archive-rpc-checks) and the following heights.

| Network | First PoSA | First epoch | First period change | Next epoch | Pairs at both epochs |
| --- | --- | --- | --- | --- | --- |
| Mainnet, 612055 | 34,808,968 | 34,809,000 | 34,884,567 | 34,884,600 | 21 |
| ZoneZero, 612044 | 29,365,582 | 29,365,800 | 29,441,180 | 29,441,400 | 7 |

| Network | Period start timestamp | `updateValidators` transaction |
| --- | --- | --- |
| Mainnet | `1780358400` | `0xf7dddc81218f8ac7396028ea2e6bdef840b7f7a0e65cc18c3fbbbe5d59f8a14d` |
| ZoneZero | `1778889600` | `0x14647757f6a0115b0e697092003cda1260a8d2e2a039255b4895384e8b606e6f` |

The test ran the four archived initializers on the embedded runtimes in an empty local state.
It read StakeHub at the parent of the first period change and matched the recomputed system call against the block's final transaction.
The sender matched the coinbase and both local execution and the archived receipt reported success.
Separate `eth_call` checks found a maximum of 21 seats on both networks.
All candidates had positive power and fit within that limit.
The active pairs remained unchanged across the first update.

For each network the test verified BLS commits on the first PoSA block, the first period change, both listed epochs and their immediate children.
It used the configured initial pairs until the first epoch and the most recent preceding epoch's pairs thereafter.
Both epoch lists matched preparation from parent state and all four sampled non-epoch headers had empty lists.

## Verification Limits

The archived calls and seals establish the observed transitions.
Local tests cover ties, membership changes and invalid results absent from those samples.
Together they support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).

The archive test seeded the proposer nonce for the update and omitted intervening transactions.
It did not reproduce historical state roots, every epoch or a live registration, jail or key rotation.
The local election uses contract responses to represent those changes.
The [OIP-23 checks](../oip-23/verification.md#archive-checks) verified full headers across later membership changes, without recomputing those elections.
The [OIP-24 checks](../oip-24/verification.md#signer-registration) traced two mined registrations through those epochs to subsequent proposer reveals.
The [OIP-26 replay](../oip-26/verification.md#historical-replay) reproduced the roots at a ZoneZero epoch reporting a departing validator and at its child.
Deployed binaries, minimum releases and the adoption dates of later revisions remain unverified.
The transition pull request must record the evidence, limits and author and editor accuracy checks.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
[legacy]: https://github.com/to-nexus/go-cross/commit/bbfcdb49559801ed8a5bcefa3a312359897489aa
