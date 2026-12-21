# ORC-41 Implementation Verification

Checks on 2026-12-21 covered the [ORC-41](../../ORCs/orc-41.md) session modules in local tests and compared their runtime code with three ZoneZero deployments.

## Source Revisions

The [OneAccount sources](https://github.com/to-nexus/one-account-contracts/tree/673101332f0eda5698fd27b6ea0414d9bbc82b19/src/modules) are [internal verification sources](../../README.md#verification-sources).
The checks used revision `673101332f0eda5698fd27b6ea0414d9bbc82b19`, Solidity 0.8.30, the Prague EVM target, and OpenZeppelin 5.6.0.

| Source | Behavior checked |
| --- | --- |
| `SessionKeyValidator.sol` and `SessionKeyStorage.sol` | Key registration, policy lookup, operation validation, message signatures, and revocation. |
| `SpendingLimitHook.sol` and `SpendingLimitStorage.sol` | Account-wide limits, transfer decoding, period boundaries, and updates. |
| `SessionKeyModule.sol` | Role-specific installation and cleanup, operation context, and per-key accounting. |

The [ERC references](https://github.com/ethereum/ERCs/tree/5b768841e1cad79d3e105cea89b89a9a63d20d74/ERCS) cover ERC-7579 module interfaces and ERC-7562 validation rules.
The timestamp checks use the [v0.8.0](https://github.com/eth-infinitism/account-abstraction/blob/v0.8.0/contracts/core/EntryPoint.sol#L724-L733) and [v0.9.0](https://github.com/eth-infinitism/account-abstraction/blob/v0.9.0/contracts/core/EntryPoint.sol#L771-L787) EntryPoint implementations.

## Local Tests

Run the following command from the pinned contract repository with its dependencies installed.

```sh
forge test --offline --match-contract '^(SessionKeyValidator|SpendingLimitHook|SessionKeyModule)(Test|Example)$' --summary
```

All 83 tests passed with no skips.
The 66 module tests covered configuration, target matching, token accounting, and state changes.
The 17 [integration examples](https://github.com/to-nexus/one-account-contracts/tree/673101332f0eda5698fd27b6ea0414d9bbc82b19/test/examples) used OneAccount proxies and local EntryPoint v0.9 code.

The combined module examples confirmed three distinctions.

- A nested account execution counted against the active session's budget.
- Revoking the key earlier in the same bundle prevented the session transfer during execution.
- An owner transfer of 0.7 ONE and a session transfer of 0.4 ONE in one bundle charged only 0.4 ONE to the session.

### Additional Checks

Seven additional checks passed in a separate Foundry harness using the same account fixtures.
The command above runs only the repository suites.

#### Session validity

Two checks used `SessionKeyValidator` with `validAfter = 1000010` and `validUntil = 1000020`, one for each EntryPoint version.
At each timestamp, the proxy verified an ERC-1271 envelope over `keccak256("session message")` and the test submitted a signed counter increment through `handleOps`.
Both versions produced the same results.

| Timestamp | `isActiveSession` | `isValidSignature` | UserOperation |
| --- | --- | --- | --- |
| 1000009 | true | `0xffffffff` | `AA22` |
| 1000010 | true | `0x1626ba7e` | `AA22` |
| 1000011 | true | `0x1626ba7e` | Incremented once. |
| 1000020 | true | `0x1626ba7e` | Incremented once. |
| 1000021 | true | `0xffffffff` | `AA22` |

A third check restricted the session to a single target and its `transfer` selector.
The same message envelope returned `0x1626ba7e` before revocation and `0xffffffff` afterwards.

#### Spending and removal

Three v0.9 checks paired `SessionKeyValidator` with `SpendingLimitHook` using a native limit of 100 raw units over 60 seconds.
Each started with a fresh account.

| Calls | Observed result |
| --- | --- |
| Owner sent 40, session sent 30, then attempted another 31. | The recipient balance and recorded spend stayed at 70. At exactly 60 seconds the next 31 succeeded, leaving a balance of 101 and a new period spend of 31. |
| Session sent 15 to a contract that rejects native transfers, first in default mode and then in try mode. | The target received zero. Recorded spending was zero after default mode and 15 after try mode. |
| A simulated trusted manager sent 70 and then requested 31 through `executeFromExecutor`. | The second call reverted with `SpendingLimitExceeded`. The recipient and spend counter both retained 70. |

The seventh check installed both roles of `SessionKeyModule`, set a session limit of 100, and spent 30.
Removing the hook with `abi.encode(uint256(4))` preserved the key and the spend of 30.
After reinstalling the hook, removing the validator with `abi.encode(uint256(1))` cleared the key, asset list, and spend.

## ZoneZero Deployments

On ZoneZero (chain ID `612044`), the creation receipts reported success and the addresses below.
At block 48,386,173 the complete runtime of each contract matched the local build byte for byte.

| Module | Address | Creation block | Runtime bytes |
| --- | --- | --- | --- |
| SessionKeyValidator | `0x96a3c459216ac539d281934c984e43c3e19b2375` | 39,471,518 | 7,642 |
| SessionKeyModule | `0xc77d078ae4b9abfbb3f2fba80882b3f579c29f48` | 39,471,538 | 12,979 |
| SpendingLimitHook | `0xeac28cba73b290de13c3923fb15264b7288c1ea2` | 39,471,572 | 6,042 |

To repeat the comparison, run the local suites, then compare each artifact's `deployedBytecode.object` with `eth_getCode` at the recorded block.
For example, the following commands print the two runtimes for the standalone validator.

```sh
jq -r '.deployedBytecode.object' out/SessionKeyValidator.sol/SessionKeyValidator.json
cast code 0x96a3c459216ac539d281934c984e43c3e19b2375 \
  --block 48386173 --rpc-url https://testnet-archive.onechain.nexus:22001
```

Read-only `eth_getLogs` queries filtered by the three module addresses returned no events from block 39,471,518 through 48,386,173 inclusive.
Registration and limit configuration emit events from the modules themselves.
The queries did not cover every deployment of these contracts.

## Verification Limits

The code comparison establishes deployment, and the local checks demonstrate behavior under the tested configurations.
A live account registering and using a session remains unverified.
Evidence for retrospective registration could include a registration event and a successful session UserOperation from the same account, with spending state before and after execution for the claimed limit model.
The checks do not establish wallet disclosures, public mempool acceptance, or a bound on every asset movement.
