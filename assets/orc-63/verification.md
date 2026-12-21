# ORC-63 Implementation Verification

Checks on 2026-12-21 compared [ORC-63](../../ORCs/orc-63.md) with OneAccount7702 and the implementation deployed on ZoneZero.

## Initialization

The OneAccount contracts and tests are [internal verification sources](../../README.md#verification-sources).
The checks used [one-account-contracts 6731013](https://github.com/to-nexus/one-account-contracts/tree/673101332f0eda5698fd27b6ea0414d9bbc82b19), OpenZeppelin 5.6.0, and account-abstraction 0.9.0.

The [EIP-7702 authorization](https://github.com/ethereum/EIPs/blob/9d3f9505124460a9c2bfe1b5e3a78b052c1b16c1/EIPS/eip-7702.md) covers the chain ID, delegate address, and nonce.
Under [ERC-4337](https://github.com/ethereum/ERCs/blob/5b768841e1cad79d3e105cea89b89a9a63d20d74/ERCS/erc-4337.md), EntryPoint includes the initialization data in the UserOperation hash and forwards it through `SenderCreator.initEip7702Sender`.

Both [OneAccount7702 initializers](https://github.com/to-nexus/one-account-contracts/blob/673101332f0eda5698fd27b6ea0414d9bbc82b19/src/OneAccount7702.sol#L39-L61) check that the caller is the configured sender creator.
They install the validator and set the trusted manager without checking a separate authorization from the EOA key.
The validator selected during initialization can use a different signer.
This leaves the [initialization authority requirement](../../ORCs/orc-63.md#initialization-authority) unmet.

## Local Tests

Run from the contract repository with its dependencies installed.

```sh
forge test --offline --match-contract '^OneAccount7702Test$' --summary
```

All 11 tests passed with no skips.
The tests attach a delegation locally and mock the EntryPoint's `senderCreator()` response.
They cover caller identity, repeated initialization, the trusted manager, and delegatecall rejection.
They do not establish EOA approval of the selected settings.

## ZoneZero Implementation

At block 48,378,721 on chain `612044`, the implementation at `0xea470e41210410c2d1dd33113551a7161ddbf140` returned `one.OneAccount7702.v2.0.0` from `accountId()`.
Its `entryPoint()` returned `0x433709009b8330fda32311df1c2afa402ed8d009`.
The runtime matched the Solidity 0.8.30 Prague build outside the compiler's immutable ranges, which held the EntryPoint address.

For each prefix below, append 30 zero bytes and call `supportsExecutionMode(bytes32)` at that block.

| Call type | Prefixes | Result |
| --- | --- | --- |
| Single and batch | `0x0000`, `0x0001`, `0x0100`, `0x0101` | true |
| Delegatecall | `0xff00`, `0xff01` | false |
| Static call | `0xfe00` | false |

These read-only queries targeted the implementation directly.
They establish its advertised capabilities.
Initialization and use through a live delegated EOA remain unverified.
