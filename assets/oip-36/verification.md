# OIP-36 Implementation Verification

On 2026-12-18, checks compared [OIP-36](../../OIPs/oip-36.md) with [go-cross v1.5.0][release], synthetic finalization cases and historical blocks from ONEchain mainnet and ZoneZero.

## Implementation Review

[PR #81](https://github.com/to-nexus/go-cross/pull/81) introduced the trial.
The original [source inspection](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) on 2026-10-29 predated the parent certificate filter.
The [approved v1.4.2 tree](https://github.com/to-nexus/go-cross/pull/94#pullrequestreview-5823460313) matched its merge and included both checks.
That approval covered the client change.

| Reference path | Behavior |
| --- | --- |
| [Selection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/consensus.go#L440-L669) | An empty slash target list or an empty or failed mitigation query produces no message to try. |
| [Matching](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L1435-L1475) and [trial](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L1598-L1677) | Only a signing-hash mismatch or missing transaction triggers a trial under Bravo. The EVM executes the expected message and restores the snapshot on either outcome. |
| [Finalization and assembly](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L1056-L1193) | Import propagates `errOmittedSystemTx`. Assembly attempts the optional transaction directly and continues on an error. |
| [State processing](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L120-L198) | A matched transaction is consumed before execution. A revert leaves no receipt, so even a body that passes finalization fails the receipt-count check. |

## Boundary Tests

The [engine overlay](omission_test.go) sets `breakpointBravoTime` to 4 and tests timestamps 3 and 4.
The parent committed at round one.
At activation the synthetic certificate selects validators 0 and 2, leaving validator 1 as the missed proposer.
Selecting all three removed the target and skipped the trial.

For each of `slashOffline` and `mitigate`, the test supplies either an empty queue or a signed transaction with changed calldata.
The mitigation helper receives a nonempty parent list.
Each input runs with both EVM outcomes on each side of activation, giving 16 cases.

| Time | Expected call | Trials | Result at the optional step |
| --- | --- | ---: | --- |
| Before Bravo | Success or revert | 0 | Skip. |
| From Bravo | Success | 1 | Reject with `errOmittedSystemTx`. |
| From Bravo | Revert | 1 | Skip. |

The test code writes slot zero, creates an account and logs the entire calldata before stopping or reverting.
A state wrapper observed the account and log during every trial.
Even with a mismatched transaction pending, the log contained the reconstructed calldata.
Afterward the slot and contract nonce were zero, the account was absent and the log list was empty.
The author's nonce, pending queue, transaction and receipt lists and gas counter (21,000) stayed unchanged.
State hooks can observe trial activity even when it leaves no receipt.

### Assembly, Import and Replay

Each case passed the assembled body to import finalization with a fresh copy of the initial state.
For every accepted body, the transaction root, receipt root, gas and state root matched assembly.
Replaying its signed transactions through `ApplySystemTransaction` reproduced the state root.

| Slash outcome | Assembly | Before Bravo | From Bravo |
| --- | --- | --- | --- |
| Success | Slash at nonce 0, reward at nonce 1 | Accept | Accept |
| EVM revert | Reward at nonce 0 | Accept | Accept |
| Injected signing failure with a successful EVM call | Reward at nonce 0 | Accept | Reject before consuming the reward |

The last case forces the test signer to fail only for ValidatorSlash.
It distinguishes local transaction generation errors from EVM failure.
The [reference signer](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/backend.go#L382-L385) uses the node key for both transactions.
No such selective failure was observed on a network.

## Historical Replay

The [OIP-26 replay test](../oip-26/replay_test.go) reproduced the original state and receipt roots of all 13 sampled blocks.
These include ZoneZero blocks 44,834,405–44,834,407 across the [Bravo transition](../oip-35/verification.md#archive-checks).
None of those three blocks required a penalty report or mitigation.

For each block with a successful `mitigate()`, the test removed only that transaction from a local copy and restarted the state processor from the parent root.
The signed council update retained its original nonce, one greater than the removed transaction's nonce.

| Network | Block | Result for the edited body |
| --- | --- | --- |
| Mainnet | 51,385,589 | Before Bravo, mitigation was skipped. The council update failed the nonce match. |
| ZoneZero | 44,816,406 | Same pre-Bravo result. |
| ZoneZero | 44,902,806, 44,989,206 and 45,075,606 | The mitigation trial succeeded. Finalization rejected the omission before the council update. |

The edited bodies entered the processor directly to isolate the omission rule from transaction-root and seal checks.
All RPC requests were read-only.

## Reproduction

From the OIPs root, set `GO_CROSS` to a clean [v1.5.0][release] tree.
The 12 local tests passed with Go 1.27.1.
The [archive commands](../oip-26/verification.md#historical-replay) run both the original blocks and the five omission cases.

```sh
(
  set -eu
  base="$PWD/assets"
  cd "${GO_CROSS:-../go-cross}"
  engine="$PWD/consensus/istanbul/engine"
  overlay=$(mktemp)
  cat > "$overlay" <<EOF
{"Replace":{
"$engine/oip19_test.go":"$base/oip-19/optional_test.go",
"$engine/oip26_test.go":"$base/oip-26/rotation_test.go",
"$engine/oip36_test.go":"$base/oip-36/omission_test.go"
}}
EOF
  go test -mod=readonly -count=1 -v -overlay="$overlay" ./consensus/istanbul/engine \
    -run '^(TestOIP36_.*|TestOIP19_OptionalSlash|TestOIP26_RecentSigner|TestEngine_(OfflineProposers|Finalize|MitigateSlashedValidators)|TestSlashValidators(Revert)?|TestApplySystemTransaction(_SystemCallGasCap)?)$'
)
```

## Verification Limits

The ZoneZero activation, historical executions and reproducible rejection cases support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).
The local tests use synthetic headers and a mocked validator set.
The archive tests establish the reference client's decision on edited bodies.
They cannot show how deployed validators would have voted on them.
Mainnet activation, exact binaries, minimum releases and independent-client agreement remain unverified.

The transition pull request must identify this path, summarize the evidence and limits and record affected implementation maintainers' review.
The author and editor must confirm accuracy before merge.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
