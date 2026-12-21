# ORC-40 Implementation Verification

Checks on 2026-12-21 confirmed [ORC-40](../../ORCs/orc-40.md) proxy creation, validator routing, and a successful UserOperation on ZoneZero.

## Source Revisions

The OneAccount contracts are [internal verification sources](../../README.md#verification-sources).

| Revision | Scope |
| --- | --- |
| [one-account-contracts 6731013](https://github.com/to-nexus/one-account-contracts/tree/673101332f0eda5698fd27b6ea0414d9bbc82b19/src) | `OneAccountBase.sol`, `OneAccount.sol`, `OneAccountFactory.sol`, and `modules/ECDSAValidator.sol` |
| [Ethereum ERCs 5b76884](https://github.com/ethereum/ERCs/tree/5b768841e1cad79d3e105cea89b89a9a63d20d74/ERCS) | ERC-4337, ERC-7579, ERC-1271, ERC-7562, and optional ERC-6492 and ERC-7739 profiles |
| [EIP-712 at 9d3f950](https://github.com/ethereum/EIPs/blob/9d3f9505124460a9c2bfe1b5e3a78b052c1b16c1/EIPS/eip-712.md) | Typed signature domains |

The contracts use OpenZeppelin 5.6.0 and account-abstraction 0.9.0.
OpenZeppelin's `AccountERC7579Upgradeable` extracts the validator from the first 20 bytes of the nonce or message signature and ignores a failed module cleanup call.
`AccountERC7579HookedUpgradeable` allows one hook.
The inherited [account implementation](https://github.com/OpenZeppelin/openzeppelin-contracts/blob/v5.6.0/contracts/account/Account.sol#L73-L80) restricts `validateUserOp` to the configured EntryPoint.
The [message verification path](https://github.com/OpenZeppelin/openzeppelin-contracts-upgradeable/blob/v5.6.0/contracts/account/extensions/draft-AccountERC7579Upgradeable.sol#L197-L212) forwards the installed validator's four-byte result and returns `0xffffffff` for a short envelope, missing validator, or reverting call.

## Local Tests

Run from the pinned contract repository with its dependencies installed.

```sh
forge test --offline --match-contract '^(OneAccountTest|OneAccountFactoryTest|ECDSAValidatorTest|ECDSAValidatorExample)$' --summary
```

All 46 tests passed with no skips.
They cover address prediction, repeated creation, upgrades, module authorization, nonce routing, and ERC-1271 signatures.
The [account tests](https://github.com/to-nexus/one-account-contracts/blob/673101332f0eda5698fd27b6ea0414d9bbc82b19/test/OneAccount.t.sol#L214-L284) exercise a caller other than the EntryPoint, a removed validator, and valid and invalid ECDSA signatures.
The ECDSA examples run `handleOps` with v0.9 EntryPoint code installed locally.
The v0.8 tests in this suite call `validateUserOp` directly.

### Message Verification

Two separate Foundry checks used the v0.9 proxy from `OneAccountTest` and mocked the installed validator's `isValidSignatureWithSender` response.
Both confirmed that the validator received the original caller, `keccak256("message")`, and the inner bytes `0x1234` after the account removed the 20-byte routing prefix.
The proxy returned `0xffffffff` when the validator reverted and forwarded `0x01020304` unchanged when the validator returned it.
Neither result indicates ERC-1271 success.

### Factory and EntryPoint Behavior

Both [factory overloads](https://github.com/to-nexus/one-account-contracts/blob/673101332f0eda5698fd27b6ea0414d9bbc82b19/src/OneAccountFactory.sol#L31-L51) accept direct calls without the [ERC-4337 caller check](https://eips.ethereum.org/EIPS/eip-4337#factory-contracts).
The [factory tests](https://github.com/to-nexus/one-account-contracts/blob/673101332f0eda5698fd27b6ea0414d9bbc82b19/test/OneAccountFactory.t.sol#L33-L87) call both overloads from the test contract and verify the predicted address and the owner encoded in `validatorData`.
The [address calculation](https://github.com/to-nexus/one-account-contracts/blob/673101332f0eda5698fd27b6ea0414d9bbc82b19/src/OneAccountFactory.sol#L103-L134) includes the initializer and excludes the caller.

Four additional Foundry checks passed in a separate local test harness.
Each used a factory-deployed proxy with salt zero and `abi.encode(owner)` as ECDSA validator data.
Both `getAddress` overloads predicted the same address when the fourth argument was zero.
In the first check, a call to `setTrustedDelegationManager` from the simulated EntryPoint address changed the proxy's trusted manager.
A second caller then repeated creation with the zero manager and received the existing proxy with its updated manager and original owner.

The other three checks installed the corresponding EntryPoint runtime at its configured address, funded the proxy, and submitted a signed counter increment through `handleOps`.
For nonempty `initCode`, the checks concatenated the 20-byte factory address with the original three-argument `createAccount` calldata before signing.

| EntryPoint | UserOperation `initCode` | Observed result |
| --- | --- | --- |
| [v0.8.0](https://github.com/eth-infinitism/account-abstraction/blob/v0.8.0/contracts/core/EntryPoint.sol#L496-L501) | Empty | Counter incremented once. |
| v0.8.0 | Factory and calldata | Reverted with `AA10 sender already constructed`. Counter stayed at zero. |
| [v0.9.0](https://github.com/eth-infinitism/account-abstraction/blob/v0.9.0/contracts/core/EntryPoint.sol#L525-L538) | Factory and calldata | Emitted `IgnoredInitCode`. Counter incremented once. |

### Nonce Encoding

For the ZoneZero validator below, key `0xffffffff` and sequence zero give the packed nonce `0xdaaa965d8d5a90b9510f45914a5c8c265d8205aeffffffff0000000000000000`.

A separate Solidity 0.8.30 check reproduced the loss of the leading `0xdaaa965d` when shifting a `uint160` before widening it.
The [corrected expression](../../ORCs/orc-40.md#nonce-and-operation-signatures) matched `abi.encodePacked(validator, key, sequence)` after appending the 64-bit sequence in 5,000 Foundry fuzz cases.

## ZoneZero Proxy

The following checks used historical state on ZoneZero (chain ID `612044`).

| Component | Address |
| --- | --- |
| EntryPoint v0.9 | `0x433709009b8330fda32311df1c2afa402ed8d009` |
| OneAccountFactory | `0xfe30fc11c1315aa34df598507aba93797119238c` |
| OneAccount implementation | `0x7fa9cf8018315fdd14d9bce9dc54b021b1572b3c` |
| Proxy | `0x2fb27d6f7e71279a8179d1d4677b9804b7730e6f` |
| ECDSA validator | `0xdaaa965d8d5a90b9510f45914a5c8c265d8205ae` |

At block 38,973,186, transaction `0x8251cc7bda5b233812e0f381bdba6d32ba402442dc96747b8d736837e4135f64` called `handleOps` with one operation.
Its receipt contained `ModuleInstalled`, `AccountDeployed`, and a successful `UserOperationEvent`.
The two EntryPoint events identified the same sender and operation hash `0x691bc3b4b1d8bf74fafc75bdfe0b919ab675e5a8440d8aa4cbd78c61302529e3`.

To reproduce the checks, decode the transaction input and use the state at the end of that block.

1. Read the first 20 bytes of `initCode` as the factory address. Decode the rest as `createAccount(uint256,address,bytes)`. Calling `getAddress` with those arguments returned the proxy above.
2. Read the proxy's ERC-1967 implementation slot and call the factory's `implementation()`. Both identified the same implementation. The proxy returned true for `isModuleInstalled(1, validator, 0x)`.
3. Split the nonce into 20, 4, and 8 bytes. It contained the installed validator, key zero, and sequence zero. EntryPoint's `getNonce(proxy, uint192(uint160(validator)) << 32)` returned the same 192-bit key with sequence one.
4. Call the proxy's `isValidSignature` with the event's operation hash and the validator address prepended to the operation's 65-byte signature. The 85-byte envelope returned `0x1626ba7e`. The original 65 bytes alone and an empty signature each returned `0xffffffff`.

Step 4 tests routing with an existing signed digest. It does not establish that the signer approved a separate application message or token permit.

At block 48,378,721, the proxy still pointed to the same implementation and reported the validator installed.
The proxy, factory, and implementation returned the listed EntryPoint from `entryPoint()`.
The proxy returned `one.OneAccount.v2.0.0` from `accountId()`.

Compare `eth_getCode` at that block with the Foundry artifacts' `deployedBytecode` built using Solidity 0.8.30 and the repository's Prague profile.
The factory and proxy implementation matched outside the compiler's `immutableReferences` ranges.
Those ranges held the expected implementation and EntryPoint addresses.
All 1,223 bytes of the local validator runtime matched the start of the deployed code.
The deployment had 54 additional bytes comprising a `0xfe` separator and Solidity metadata.

## Execution Modes

At block 48,378,721, call `supportsExecutionMode(bytes32)` on the proxy with each prefix followed by 30 zero bytes.
The following example returned `true` for single-call try mode.

```sh
cast call 0x2fb27d6f7e71279a8179d1d4677b9804b7730e6f \
  'supportsExecutionMode(bytes32)(bool)' \
  0x0001000000000000000000000000000000000000000000000000000000000000 \
  --block 48378721 --rpc-url https://testnet-archive.onechain.nexus:22001
```

| Mode prefixes | Result |
| --- | --- |
| `0x0000`, `0x0100` (default single and batch) | true |
| `0x0001`, `0x0101` (try single and batch) | true |
| `0xff00`, `0xff01` (delegatecall) | true |
| `0xfe00` (static call) | false |

A separate local check executed a batch of three calls on the v0.9 proxy with the EntryPoint as caller.
The first and third calls each requested a counter increment. The second reverted.
Default mode rolled back the first increment and skipped the third call.
Try mode emitted `ERC7579TryExecuteFail` at index 1 and retained both increments.

## Verification Limits

The ZoneZero receipt and state reads establish one v0.9 proxy deployment, the installed validator, and its use in operation and message routing.
Source review and local tests cover factory callers, repeated creation, and version-specific handling of existing proxies.
The [integration guidance](../../ORCs/orc-40.md#integration-guidance-non-normative) describes precautions for applications.
These checks do not establish wallet display behavior, bundler admission policy, application replay protection, support for optional signature profiles, or full ERC-4337 or ERC-7579 conformance.
No live v0.8 deployment, mainnet use, or complete wallet, bundler, and permit-token flow was verified.
All network checks were read-only.
