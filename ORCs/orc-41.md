---
orc: 41
title: Session Permissions and Spending Policies
description: Session key authorization, call restrictions, and account-wide or per-session spending limits for OneAccount.
author: ONEchain Contributors
status: Draft
type: Standards Track
created: 2026-10-29
requires: 40
---

# ORC-41: Session Permissions and Spending Policies

## Abstract

This proposal describes how OneAccount session keys authorize UserOperations and messages.
It distinguishes call permissions from spending limits and identifies which executions count against each limit.

## Motivation

An expiry tells an application when a key stops working.
The application also needs to know which calls the key can authorize, which assets a hook tracks, and whether other signers share the same budget.

## Specification

### Module Selection

The modules use the [ERC-7579](https://eips.ethereum.org/EIPS/eip-7579) lifecycle and the validator routing defined in [ORC-40](orc-40.md).
OneAccount accepts one hook at a time.

| Module | Installed role | Scope |
| --- | --- | --- |
| `SessionKeyValidator` | Validator | Session keys, validity windows, and optional call restrictions. |
| `SpendingLimitHook` | Hook | One budget per account and asset across all hooked executions. |
| `SessionKeyModule` | Validator and hook | Call restrictions and a separate budget per account, session key, and asset. Requires EntryPoint v0.9. |

Pairing `SessionKeyValidator` with `SpendingLimitHook` gives owners and sessions a shared account budget.
Per-session spending requires both roles of `SessionKeyModule` on the same account.
Its hook occupies the slot that `SpendingLimitHook` would use.

### Session Registration and Removal

Both validators use the same argument lists for ABI-encoded installation data and `addSessionKey`.

| Form | Arguments in order |
| --- | --- |
| Basic | `address sessionKey`, `uint48 validUntil`, `uint48 validAfter` |
| Scoped | Basic arguments followed by `address[] targets`, `bytes4[][] selectors`, `bool[] allowEthTransfers` |

A key MUST be nonzero and unique within the account's session list for that validator.
The three policy arrays MUST have equal lengths.
Each index assigns a selector list and a native-value permission (`allowEthTransfer`) to one distinct target.
Each validator accepts up to six keys per account, six targets per key, and eight selector entries per target.

`revokeSessionKey` removes the key and its policies.
Successful validator cleanup removes all of that validator's keys for the account.
The combined module also clears the corresponding per-session limits and spending records in both cases.

Install the hook role of `SessionKeyModule` with empty data.
When both roles are installed, its `onUninstall` callback requires `abi.encode(uint256(1))` for the validator or `abi.encode(uint256(4))` for the hook.
Removing only the hook stops enforcement and preserves the keys and spending records.
OneAccount can remove a role even if the cleanup callback fails.

### Operation Permissions

Both validators recover the registered session key from an ECDSA signature over the UserOperation hash and require the account's `execute(bytes32,bytes)` selector.
An empty target list leaves the inner calls unrestricted by the session validator.
With at least one target, only single and batch calls qualify.
Every call in a batch MUST pass the policy check.

An exact target entry takes precedence over the `address(0)` wildcard, even when the exact entry denies the call.
Without either entry the call fails.
A listed `bytes4(0)` matches any present selector.

| Call data at the target | Zero native value | Positive native value |
| --- | --- | --- |
| Fewer than four bytes | Reject | Require `allowEthTransfer`. |
| At least four bytes | Require a matching selector. | Require both a matching selector and `allowEthTransfer`. |

### Validity and Message Signatures

`isActiveSession` checks the module's validator flag and key registration.
It can return true before the session starts or after it expires.
`getSession` returns `(validUntil, validAfter)`.
The pair `(0, 0)` can describe either a key with no time limits or a missing key.

For timestamp-based sessions, zero `validUntil` means no expiry and zero `validAfter` allows immediate use.
The validators return the bounds to EntryPoint for UserOperations and check the timestamp themselves for ERC-1271 messages.

| Path | Nonzero start | Nonzero end |
| --- | --- | --- |
| UserOperation through EntryPoint v0.8 or v0.9 | `timestamp > validAfter` | `timestamp <= validUntil` |
| ERC-1271 message | `timestamp >= validAfter` | `timestamp <= validUntil` |

For ERC-1271 messages, the validator checks the session key's signature over the supplied digest, its registration, and its time bounds.
The ORC-40 envelope routes the signature to the validator.
Message verification skips the target, selector, and spending checks used for calls.

### Spending Limits

`SpendingLimitHook` accepts an ABI-encoded pair (`uint256 nativeLimit`, `uint32 duration`) for a native limit.
The asset-specific form accepts three arrays of equal, nonzero length (`address[] assets`, `uint256[] limits`, `uint32[] durations`).

| Budget | Configuration call |
| --- | --- |
| Account-wide | `SpendingLimitHook.setLimit(asset, amount, duration)` |
| Per session | `SessionKeyModule.setSessionLimit(sessionKey, asset, amount, duration)` |

The account specifies the amount in raw asset units and the duration in seconds.
Both MUST be positive.
Use `address(0)` for native ONE.

Both hooks account for single and batch calls in `execute` and `executeFromExecutor` during `preCheck`.
The combined module associates the validated key with the account and UserOperation hash.
It rechecks registration at execution and attributes nested hooked executions to the active key.
Operations without a matching session context leave session budgets unchanged.

For each configured asset, the hook counts the following amounts before the calls run.

- Native ONE value attached to each decoded call.
- The amount in a direct token `transfer`.
- The amount in a direct token `transferFrom` when the account is the source.

The first period starts when the limit is set.
The first call that counts a positive amount at or after `periodStart + duration` starts a new period at that call's timestamp.
Changing the amount preserves the period and spending history and requires the same duration.
Removing and recreating the limit starts a fresh period.

Exceeding a limit reverts the hooked execution.
A failed inner call in try mode still consumes the attempted amount if the enclosing execution succeeds.
Reverting the enclosing execution rolls back its spending updates.

### Integration Guidance (Non-Normative)

Wallets should identify the enforcing module, the assets it covers, and whether the budget is shared.
Check the installed roles, key registration, validity window, and target list before reusing a session.
Seek explicit approval for unrestricted keys, message signing, and changes to account or module permissions.

## Rationale

Call policies determine which operations the validator accepts.
Execution hooks can then account for attempted spending across calls and apply period resets outside [ERC-7562](https://eips.ethereum.org/EIPS/eip-7562) validation.
Binding a session to its operation hash distinguishes it from other operations in the same bundle.

## Backwards Compatibility

These encodings and storage limits apply to the named modules.
Replacing an account-wide hook with a per-session hook changes which operations share a budget.
This proposal migrates no existing keys or limits.

## Test Cases

| Case | Expected result |
| --- | --- |
| An exact target denies a selector allowed by the wildcard target | Reject the operation. |
| One batch item fails its call policy | Reject the entire UserOperation during validation. |
| A registered key reaches its nonzero start timestamp | Accept a valid message signature. EntryPoint rejects the operation until the next second. |
| Owner spends 40 and a session spends 30 under an account limit of 100 | A further 31 exceeds the shared budget. |
| First spend of 31 at the reset boundary | Record 31 and set the new period start to the current timestamp. |
| A transfer of 15 fails inside a successful try-mode execution | Record 15. A reverted default-mode execution records zero. |
| Owner revokes a key before its operation executes in the same bundle | The combined hook rejects the session execution. |
| Owner and session spend in the same bundle with the combined module | Only the session operation consumes its budget. |

## Reference Implementation

The [verification record](../assets/orc-41/verification.md) identifies the module sources, local checks, and ZoneZero contracts.

## Implementation and Activation

Local tests exercised both spending models through OneAccount and EntryPoint.
[ZoneZero deployment checks](../assets/orc-41/verification.md#zonezero-deployments) matched all three module runtimes to the reference build.
Live session use remains unverified.
This proposal schedules no module installation or upgrade.

## Security Considerations

An allowed call can change account permissions, grant token allowances, or invoke other contracts.
Wildcard targets and unrestricted sessions can include calls to the account and its own policy modules.
The spending hooks count decoded amounts and cannot guarantee a cap on downstream asset movements.
Unconfigured assets have no limit under these hooks.
A scoped session can also sign application messages, so a call allowlist alone cannot establish the intended use of a signature.
After module removal, verify the account's installed roles and the module's stored state separately.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
