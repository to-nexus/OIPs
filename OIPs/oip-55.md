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

This proposal specifies the proofs StakeHub requires when an operator registers a validator or replaces its consensus address or BLS key.
It defines the signed messages, the contract calls and the effect of a successful update.

## Motivation

The operator controls the stake, while separate machines may hold the node key and the BLS key.
StakeHub needs consent from the owner of the proposed consensus address.
Aggregate commit verification also relies on proof of possession of the registered BLS key.
Each key holder can sign for the intended operator offline and give the operator only the resulting proof.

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

When a validator manager calls a `ValidatorAccount` proxy, that proxy calls StakeHub.
Both proofs MUST name the account proxy as operator.
The EIP-712 verifying contract remains the StakeHub proxy.
StakeHub's `applyValidator` is payable.
The reference `ValidatorAccount.applyValidator` forwards no value, so the operator account must already have enough stake.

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

Compute the digest over exactly 100 packed bytes.
Use the 20-byte operator address without ABI padding, the full compressed public key and the chain ID as a 32-byte unsigned big-endian integer.

```text
blsDigest = K(operator[20] || signerAddr[48] || uint256_be(chainId)[32])
input     = blsDigest[32] || signerProof[96] || signerAddr[48]
```

The BLS key holder signs the 32-byte digest using the ciphersuite in OIP-23.
StakeHub rejects a key of the wrong length with `InvalidSignerAddress` and a proof of the wrong length with `InvalidSignerProof`.
It passes the 176-byte input to the [OIP-27](oip-27.md) precompile at `0xc0` by `STATICCALL`.
The call must succeed and supply `0x01` in the one-byte output buffer.
Budget for the [active precompile gas schedule](oip-27.md#gas-and-authorization).
A failed call, an empty response or a zero byte fails the proof check.

### Registration

All three calls require an unpaused StakeHub and an operator outside the blacklist.
Registration additionally requires the operator to satisfy the whitelist when enabled.
The ID MUST contain 3 to 9 ASCII letters or digits and is case-sensitive.
StakeHub checks that the operator, validator address, BLS key and `K(bytes(id))` are unused.

After checking both proofs, StakeHub deposits any attached native value into the delegation pool for the operator.
The resulting [staked balance](oip-57.md#account-balances) MUST meet `minValidatorStake`.
Pending withdrawals and rewards awaiting compounding cannot make up a shortfall.
StakeHub records all four identities, sets `updateTime` to zero and emits `ValidatorApplied`.
A failed check reverts the entire call, including any deposit.

### Key Rotation

Both updates require a registered, unrevoked operator and an unused replacement address or key.
They share one timestamp per operator.
An update requires `block.timestamp >= updateTime + 86400`.
The first update uses zero as the previous timestamp, so registration itself does not start a one-day wait.

After checking the replacement proof, StakeHub asks ValidatorSet to deactivate the current validator address.
If that address is the last active member of ValidatorSet, the update reverts with `NotEnoughValidators`.
On success, StakeHub replaces only the requested field, records the new reverse mapping and sets `updateTime` to the current timestamp.
It emits `ValidatorUpdated` for an address change or `SignerUpdated` for a BLS key change.

Previous entries in `validatorToOperator` and `signerToOperator` remain reserved.
Read `getValidatorAddress(operator)` and `getSignerAddress(operator)` to identify the current pair.
During [OIP-56 maintenance](oip-56.md#maintenance), rotation preserves the operator's suspension deadline and zero election power.
Only the current validator address may use `suspendByValidator` after rotation.
For the [OIP-58 suspension RPC](oip-58.md#transaction-construction), the replacement node signs a separate transaction with its node key and needs funds at the new address to pay for gas.
[OIP-22](oip-22.md) governs council selection and when a new pair enters the consensus snapshot.

## Rationale

Each signature binds only the identity that its holder controls.
The node key authorizes an operator on a specific StakeHub deployment.
The BLS proof binds the signer to the operator and chain independently of the validator address.
This allows either key to rotate without requiring the other key holder to sign again.

## Backwards Compatibility

The StakeHub revision recorded for the [OIP-21](oip-21.md) Breakpoint installation already checks the BLS proof.
Its `applyValidator(address,bytes,bytes,string)` (`0x4eb97e1b`) and `updateValidator(address)` (`0x635b2770`) omit the ECDSA authorization.
Cross-contracts v2.0.11 introduced the new selectors for these two calls.
The `updateSigner` selector is unchanged.
Wallets and forwarding contracts must use the ABI implemented by the target proxy.

System initialization seeds the configured validators and keys separately.
It does not invoke the operator registration path or request either signature.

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

This Draft describes cross-contracts v2.0.12 and the signing tools in go-cross v1.5.0.
The client release alone cannot establish which StakeHub implementation a network uses.
The deployment height and current implementation of each live proxy remain unverified.
This proposal schedules no network upgrade.

## Security Considerations

The authorization contains no nonce, expiry, call selector or validator ID.
An unused authorization can remain valid for either registration or address rotation within the same domain.
The BLS digest omits the StakeHub address and can be reused for the same operator and key on another deployment with the same chain ID.
Key holders should confirm the chain, caller and intended use before signing and keep both private keys off the transaction submitter's machine.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
