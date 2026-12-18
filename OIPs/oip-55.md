---
oip: 55
title: Validator Registration and Key Authorization
description: StakeHub binds a validator address and a BLS public key to an operator through two separate signatures.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Core
created: 2026-12-17
requires: 21, 22, 23, 27
---

# OIP-55: Validator Registration and Key Authorization

## Abstract

StakeHub requires the node key holder to authorize the operator and the BLS key holder to prove possession.
Registration requires both signatures, while rotation requires only the replacement key's proof.

## Motivation

The operator controls stake, but separate machines may hold the node and BLS keys.
Each holder can sign offline, giving StakeHub evidence of consent and key possession without sharing private keys.

## Specification

### Identities and Calls

The operator is the immediate caller of the StakeHub proxy at `0x0000000000000000000000000000000000001002`.
The validator address is the Ethereum address derived from the secp256k1 node key.
The signer is the compressed 48-byte BLS public key used for [OIP-23](oip-23.md) commit seals.

| StakeHub call | Selector | Required proofs |
| --- | --- | --- |
| `applyValidator(address validatorAddr, bytes authorization, bytes signerAddr, bytes signerProof, string id)` | `0x1134c9dd` | Authorization from the validator address and proof of possession from the BLS key. |
| `updateValidator(address newValidatorAddr, bytes authorization)` | `0x5329f028` | Authorization from the new validator address. |
| `updateSigner(bytes signerAddr, bytes signerProof)` | `0x06ba6a71` | Proof of possession from the new BLS key. |

When a manager acts through `ValidatorAccount`, both proofs MUST name the account proxy as operator.
The EIP-712 verifying contract remains the StakeHub proxy.
StakeHub accepts value with `applyValidator`, but `ValidatorAccount.applyValidator` forwards none.
The account therefore needs sufficient stake in advance.

All three calls require an unpaused StakeHub and an operator outside the blacklist.

### Consensus Address Authorization

Let `K` denote Keccak-256 and `||` denote byte concatenation.
Use the [EIP-712](https://eips.ethereum.org/EIPS/eip-712) type strings on the right of each equals sign, without leading or trailing whitespace.

```text
D = EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)
T = ValidatorAuthorization(address operator,address validator)
```

Let `chainId` be the executing chain ID and `stakeHubProxy` the address receiving the call.
Hash strings as UTF-8 bytes and encode the domain and message with standard Solidity ABI padding.

```text
domain = K(abi.encode(K(D), K("StakeHub"), K("1"), chainId, stakeHubProxy))
message = K(abi.encode(K(T), operator, validator))
authorizationDigest = K(0x1901 || domain || message)
```

`getValidatorAuthorizationDigest(address,address)` (`0xabc0c76a`) returns this digest for the supplied operator and proposed validator.
The proposed validator address MUST be nonzero.
Sign the digest directly without a personal-message prefix.
Encode `authorization` as `r[32] || s[32] || v[1]` with low `s` and `v` equal to 27 or 28.
StakeHub rejects failed recovery or a recovered address different from the proposed validator with `InvalidValidatorAuthorization`.

### BLS Proof of Possession

Pack exactly 100 bytes using the unpadded operator address, compressed key and unsigned big-endian chain ID.

```text
blsDigest = K(operator[20] || signerAddr[48] || uint256_be(chainId)[32])
input     = blsDigest[32] || signerProof[96] || signerAddr[48]
```

The BLS key holder signs the 32-byte digest using the ciphersuite in OIP-23.
StakeHub rejects a key of the wrong length with `InvalidSignerAddress` and a proof of the wrong length with `InvalidSignerProof`.
StakeHub sends the 176-byte input by `STATICCALL` to the [OIP-27](oip-27.md) precompile at `0xc0`.
Require a successful call and `0x01` in the one-byte output buffer.
An empty response or zero byte fails verification.
Budget for the [active precompile gas schedule](oip-27.md#gas-and-authorization).

### Registration

1. Enforce the whitelist if enabled.
   The case-sensitive ID MUST contain 3 to 9 ASCII letters or digits.
   Require an unused operator, validator address, BLS key and `K(bytes(id))`.
2. Verify both proofs and deposit any attached value for the operator.
   The resulting [OIP-57 staked balance](oip-57.md#account-balances) MUST meet `minValidatorStake`, excluding pending withdrawals and uncompounded rewards.
3. Record all four identities, set `updateTime` to zero and emit `ValidatorApplied`.

Any failure reverts the entire call, including the deposit.

### Key Rotation

Both updates require a registered, unrevoked operator, an unused replacement and `block.timestamp >= updateTime + 86400`.
They share one timestamp per operator, initially zero, so registration starts no cooldown.

After verifying the replacement proof, StakeHub asks ValidatorSet to deactivate the current address.
If it is the last active member, revert with `NotEnoughValidators`.
Otherwise replace only the requested field, record its reverse mapping and set `updateTime` to the current timestamp.
Emit `ValidatorUpdated` for an address change or `SignerUpdated` for a BLS key change.

| After rotation | Effect |
| --- | --- |
| Identity | Old entries in `validatorToOperator` and `signerToOperator` remain reserved. Read `getValidatorAddress(operator)` and `getSignerAddress(operator)` for the current pair. |
| [OIP-28 peer admission](oip-28.md#identity-and-eligibility) | The previous address qualifies while in the snapshot. Once it leaves, eligibility depends on the installed StakeHub and cached results. |
| [OIP-56 maintenance](oip-56.md#maintenance) | An existing suspension keeps its deadline and zero election power. Only the current validator address can call `suspendByValidator`. |
| [OIP-58 suspension RPC](oip-58.md#transaction-construction) | The replacement node signs a separate transaction and needs funds at the new address for gas. |
| [OIP-22 election](oip-22.md) | Council selection and epoch publication determine when the new pair enters the snapshot. |

## Rationale

Node authorization binds the operator to a specific StakeHub deployment.
The BLS proof binds the operator and chain independently of the validator address, so either key can rotate alone.

## Backwards Compatibility

The StakeHub versions installed at [Breakpoint](oip-21.md) already checked the BLS proof, as shown by [archived registrations](../assets/oip-24/verification.md#signer-registration) on both networks.
Their `applyValidator(address,bytes,bytes,string)` (`0x4eb97e1b`) and `updateValidator(address)` (`0x635b2770`) omit the ECDSA authorization.
Cross-contracts v2.0.11 introduced the new selectors for these two calls.
The `updateSigner` selector is unchanged.
Wallets and forwarding contracts must use the ABI implemented by the target proxy.

System initialization installs configured validators and keys directly without either registration proof.

## Test Cases

Use chain ID `31337`, the StakeHub proxy above and operator `0x1111111111111111111111111111111111111111`.
For this public test fixture only, use scalar 1 for each key.
The validator address is `0x7e5f4552091a69125d5dfcb7b8c2659029395bdf`.

```text
authorization digest = 0x51ecc798ada3cf5ff895e8be00bf95a826f6cad093a8b23a5087405b29d50958
authorization        = 0x8152b91362f5c61454d8e3e8ac3b3c00e615f861a1b17974a859874f72a4b45b1f55fac0e5ed0be5dcbdcce53b10b721d587f4ccb38042bf6a0ff9a9c71558991b
signerAddr           = 0x97f1d3a73197d7942695638c4fa9ac0fc3688c4f9774b905a14e3a3f171bac586c55e83ff97a1aeffb3af00adb22c6bb
BLS digest           = 0x061b47a0117b33aac3efd34c8871f785a82418696b53641d53e07a80c1ecca57
signerProof          = 0x916394d49f7d7bb7dbb9ad0288946d0091062b2f59ad1b12fafb0829a46fbabca5446973520fdb174793b7313b09083307c35f496a882697cf3637ea6295f77c77c6d5e17e5eef65c2cbf6bc7471577ca00581495a3baa0f4e069bb7a8af4e1a
```

| Case with other requirements satisfied | Expected result |
| --- | --- |
| Register `node01` with the vector above | Accept and record both keys for the operator. |
| Sign for the manager instead of its ValidatorAccount | Reject the mismatched proof. |
| Change the chain ID | Both digests change. |
| Change only the StakeHub proxy | Only the ECDSA digest changes. |
| Submit the previous address's signature for its replacement | Revert with `InvalidValidatorAuthorization`. |
| Rotate the signer 86,399 seconds after an address update | Revert with `TooFrequentUpdate`. |
| Repeat at 86,400 seconds | Allow rotation if another validator remains active. |
| Reuse either retired key | Reject the duplicate. |

## Reference Implementation

References to `to-nexus/cross-contracts` are [internal verification sources](../README.md#verification-sources) and require repository access.

- [StakeHub registration and key checks](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol)
- [ValidatorAccount forwarding](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/utils/ValidatorAccount.sol)
- [ValidatorSet deactivation](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/ValidatorSet.sol)
- [Node-key authorization](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/cmd/geth/validatorcmd.go) and [BLS proof generation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/cmd/geth/blscmd.go)

The following offline commands use go-cross v1.5.0.
Set `OPERATOR` to the immediate StakeHub caller and specify the same chain on both machines.

```sh
geth validator authorize --json --nodekey "$NODEKEY" --chain-id "$CHAIN_ID" "$OPERATOR"
geth bls pop --json --bls.keystore "$BLS_DIR" --chain-id "$CHAIN_ID" "$OPERATOR" "$BLS_PUBLIC_KEY"
```

Check `chainId` and `operator` in both results and `stakeHub` in the authorization.
For registration, pass `validator`, `authorization`, `publicKey` and `proof` in that order, followed by the ID.
The [verification record](../assets/oip-55/verification.md) describes the contract, CLI and local EVM checks.

## Implementation and Activation

This Draft covers cross-contracts v2.0.12 and the go-cross v1.5.0 signing tools.
Live proxy versions and deployment heights remain unverified.
No network upgrade is scheduled.

## Security Considerations

The authorization contains no nonce, expiry, call selector or validator ID.
An unused authorization can remain valid for either registration or address rotation within the same domain.
The BLS digest omits the StakeHub address and can be reused for the same operator and key on another deployment with the same chain ID.
Key holders should confirm the chain, caller and intended use before signing and keep both private keys off the transaction submitter's machine.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
