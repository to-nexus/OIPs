# ORC-42 Implementation Verification

On 2026-12-21, 16 checks passed for [ORC-42](../../ORCs/orc-42.md).
Four came from the paymaster repository and twelve ran in a separate Foundry harness.
All state changes occurred locally.

## Source Revisions

The [ERC references](https://github.com/ethereum/ERCs/tree/5b768841e1cad79d3e105cea89b89a9a63d20d74/ERCS) cover ERC-2612, ERC-7597, ERC-1271, and ERC-5267.
ERC-7597 was Draft at that revision.
The digest follows [EIP-712](https://github.com/ethereum/EIPs/blob/9d3f9505124460a9c2bfe1b5e3a78b052c1b16c1/EIPS/eip-712.md).
[CrossMintableERC20V2](https://github.com/to-nexus/bridge-contracts/blob/b6be3278ae793ce448a29bec1a9bff005438792b/src/token/CrossMintableERC20V2.sol) inherits OpenZeppelin's ERC-2612 implementation.

[OneAccount](https://github.com/to-nexus/one-account-contracts/tree/673101332f0eda5698fd27b6ea0414d9bbc82b19/src) and [TokenPaymaster](https://github.com/to-nexus/one-paymaster-contracts/blob/18b7fbd60f4dfd7202ed7d5459fb2b20469a3676/src/TokenPaymaster.sol#L296-L309) are [internal verification sources](../../README.md#verification-sources).
The local tests used Solidity 0.8.30, the Prague EVM target, and OpenZeppelin 5.6.0.

## Deployed Token Forks

Three tests used fixed blocks from the ONEchain mainnet (`612055`) and ZoneZero (`612044`) archive nodes.
The [ORC-20 checks](../orc-20/verification.md) also cover USDTx and GHUBx.

| Chain ID | Block | Token | Verifying contract | Domain name |
| --- | --- | --- | --- | --- |
| 612055 | 52,364,174 | USDTx | `0x1c37d4F44ed3eC86d96868001CfA89e97112a85C` | Cross Bridge USDT |
| 612055 | 52,364,174 | GHUBx | `0xB506d82CA638548a597Ac8143217534C524b81dA` | Cross Bridge GHUB |
| 612044 | 48,387,068 | ONEUSD | `0x9364ea6790f6E0EcFaa5164085f2a7de34EC55Fb` | ONEUSD |

Each `eip712Domain()` returned fields `0x0f`, version `"1"`, the fork's chain ID, the token address, and no extensions.
Rebuilding the separator from the name, version, chain ID, and verifying contract reproduced `DOMAIN_SEPARATOR()` on all three forks.

Each test used Foundry's `makeAddrAndKey("orc42-owner")` and `makeAddr("orc42-spender")`, starting with zero nonce and allowance.
The deadline was the fork block's timestamp.

| Call | Result on all three forks |
| --- | --- |
| Change the signed chain ID or verifying contract, or submit a different spender or value. | Each call reverted. The nonce and allowance stayed at zero. |
| Relay an ERC-2612 permit for 1,234,567 raw units at the deadline. | The token emitted `Approval`, set the exact allowance, and advanced the nonce to 1. The owner's balance stayed unchanged. |
| Resubmit the consumed permit. | The call reverted. |
| Sign 1,234,569 units at nonce 1. Submit the packed signature at the deadline and the ERC-2612 form one second later. | Both calls reverted. The nonce stayed at 1 and the allowance at 1,234,567. |
| Submit a byte signature for a locally deployed OneAccount proxy. | The proxy returned `0x1626ba7e` for the digest and envelope. The token call reverted and the proxy's nonce and allowance stayed at zero. |

## OneAccount and Paymaster

The [paymaster integration suite](https://github.com/to-nexus/one-paymaster-contracts/blob/18b7fbd60f4dfd7202ed7d5459fb2b20469a3676/test/TokenPaymasterIntegration.t.sol) defines the `IntegrationToken` test token and a mock account.
Run the following command in the pinned paymaster repository with its dependencies installed to repeat the four repository tests.

```sh
forge test --offline --match-test 'testHandleOps_PreOp(Uses|Skips)ERC7597Permit'
```

With EntryPoint v0.8.0 and v0.9.0, the paymaster used a permit when the account lacked allowance and skipped it when the allowance was sufficient.

Six additional `handleOps` checks used the same test token with a proxy created by `OneAccountFactory` and an installed `ECDSAValidator`.
The operation selected the validator through the nonce key `uint192(uint160(validator)) << 32`.
Only the permit signature carried the validator address prefix.

| Scenario | Result with both local EntryPoint versions |
| --- | --- |
| PreOp with zero allowance | The counter incremented, the permit nonce advanced to 1, the paymaster spent the allowance, and the account received refund credit. |
| PreOp with sufficient allowance | The counter incremented and the permit nonce stayed at zero. |
| PostOp with an explicit `approve` during account execution | The paymaster collected the charge without a permit. |

### Signature and Replay Checks

Three local tests called the token directly.

| Test | Result |
| --- | --- |
| EOA | `IntegrationToken` accepted the packed signature once and rejected a replay. |
| OneAccount | The token forwarded the full 85-byte envelope to the proxy, emitted `Approval`, and rejected a replay. Omitting the validator address or signing with a personal-message prefix caused a revert without consuming the nonce. |
| Both selectors | ERC-2612 succeeded first at nonce 0 and the byte selector succeeded first at nonce 1. Replaying the same approval through the other selector failed in both directions. |

The last test extended `IntegrationToken` with an ERC-2612 overload that forwarded `abi.encodePacked(r, s, v)` to the byte selector.

## Verification Limits

The fork results apply only to the listed addresses and blocks.
Successful byte-signature and dual-interface checks used local test tokens.
The checks do not establish live permit use, wallet behavior, or public bundler acceptance.
An `Approval` event alone cannot distinguish a permit from `approve`.
Evidence of live use could include a successful transaction trace identifying the token, selector, owner, and nonce change, with the ERC-1271 call visible for a contract owner.
