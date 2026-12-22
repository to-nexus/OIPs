---
oip: 60
title: Post-Quantum Cryptography Migration Roadmap
description: A phased plan to evaluate post-quantum protection for ONEchain accounts, peer connections, and Istanbul consensus.
author: ONEchain Contributors
status: Draft
type: Meta
created: 2026-12-17
---

# OIP-60: Post-Quantum Cryptography Migration Roadmap

## Abstract

This roadmap proposes eight phases for migrating ONEchain to post-quantum cryptography (PQC).
The first target is a Q1 2027 ZoneZero pilot in which a OneAccount Proxy requires both ECDSA and ML-DSA-65 signatures for an asset transfer and a Paymaster covers the gas.
Peer connections and Istanbul PoSA consensus have separate security goals and rollout decisions.
This Draft authorizes no deployment or fork.

## Motivation

A sufficiently powerful quantum computer could compromise the elliptic curve signatures that authorize transactions and validator votes.
Changing how a smart account approves transfers can still leave an older key in control of recovery, redelegation, or spending through a token contract.
A validator can likewise register a new key while peers still rely on classical signatures to authenticate votes.
Operators and users need to know which actions each migration protects, which keys retain authority, and when it is safe to retire them.
Transport also warrants early work because an observer can record encrypted traffic today for possible later decryption.

## Specification

Following [BEP-713](https://github.com/bnb-chain/BEPs/blob/624efe285b8d0120036a1ededbacdb3772096f09/BEPs/BEP-713.md), this roadmap starts with an inventory and assigns protocol details to separate proposals.
The phase numbers reflect ONEchain's dependencies and allow work to proceed in parallel.
Transport and consensus research can start during Phase 0, and Phases 4 and 5 need joint design.
For each phase, the responsible maintainers should record the tested revisions, results, unresolved risks, and decision to proceed or defer.
Completion means the evidence is ready for review under [OIP-1](oip-1.md).

### Phase 0 — Inventory cryptographic dependencies

Start from a pinned client release, network configuration, and contract versions.
Identify the signatures, key exchanges, commitments, and proofs that each component relies on and the authority each one protects.
Include transaction senders and sponsors, account modules, validator and node keys, consensus messages, and signed system transactions under [OIP-19](oip-19.md).
List occupied precompile and contract addresses on each target network.

Track how bridges authenticate checkpoint roots separately from the membership proofs in [OIP-15](oip-15.md).
Keep blob KZG commitments and proofs under [OIP-10](oip-10.md) and [OIP-32](oip-32.md) on the inventory even after consensus signatures change.

**Phase 0 is complete** when every entry identifies its owner, verification path, replacement options, and residual risks.

### Phase 1 — Evaluate signature verification precompiles

Use the Phase 0 address inventory to check for collisions with precompiles, system contracts, and deployed code.
The [original BEP-736](https://github.com/bnb-chain/BEPs/blob/d3f81ee84b87b305e195ae89b2bd0d0305aad38e/BEPs/BEP-736.md) proposes ML-DSA-44.
Evaluate ML-DSA-65 from the [proposed revision in PR 743](https://github.com/bnb-chain/BEPs/blob/d8c0b84787f816bfdb718c51fd05564ae03163ea/BEPs/BEP-736.md) for the pilot and benchmark SLH-DSA-SHA2-128s as a hash-based alternative.
Compare the revision's fixed-length inputs with the variable-length messages in [EIP-8355](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-8355.md) and [EIP-8538](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-8538.md).

For the revised BEP interface, callers accept only a successful call returning exactly 32 bytes encoding one.
Reject empty output from an inactive address and the one-byte success value used by [OIP-27](oip-27.md).
Measure worst-case verification time, memory, and propagation for full blocks of valid and invalid calls on x86-64 and ARM64 before proposing gas costs.

**Phase 1 is complete** when reviewers have ruled out address collisions, assessed worst-case costs, and reproduced the expected results across clients.
Cover standard vectors, malformed inputs, gas exhaustion, and the active and warm address sets on both sides of a test fork.

### Phase 2 — Pilot sponsored smart account transfers

With the Phase 1 verifier available on the test network, install an [ERC-7579](https://eips.ethereum.org/EIPS/eip-7579) validator on the [ORC-40](../ORCs/orc-40.md) OneAccount Proxy.
Use [ERC-4337](https://eips.ethereum.org/EIPS/eip-4337) EntryPoint v0.9 as the pilot baseline across the account, wallet, bundler, and Paymaster.
The validator must verify both ECDSA and ML-DSA-65 signatures against the account's authorized keys and the same UserOperation digest bound to the chain, EntryPoint, account, and nonce.
Keep [ERC-1271](https://eips.ethereum.org/EIPS/eip-1271) message signatures separate.

Check balances and fees for successful, duplicate, and denied requests using the wallet flow in [ORC-44](../ORCs/orc-44.md).
Distinguish sponsorship from token charges under [ORC-43](../ORCs/orc-43.md).
Use the full encoded bundle to estimate sponsorship costs and apply the [OIP-30](oip-30.md) calldata floor as a minimum charge.
Compare the Paymaster's quote and spending limit with the actual gas charge.
The pilot leaves the bundler's submission key and Paymaster operator keys outside the account's two-signature policy.

**Phase 2 is complete** when a Paymaster funds a successful ZoneZero transfer and the account enforces the same protection during key rotation and recovery.
Verify that the account rejects either signature on its own, invalid signatures, signatures over different operations, and replays.
Check that alternate validators, executors, [ORC-41](../ORCs/orc-41.md) sessions, recovery permissions, and upgrades cannot bypass the policy.

### Phase 3 — Protect peer session confidentiality

Once the inventory identifies the transports in use, test the [BEP-708](https://github.com/bnb-chain/BEPs/blob/d8e696235008f1bbfcdb0f93909a74558c3d2440/BEPs/BEP-708.md) hybrid X25519 and ML-KEM-768 exchange for RLPx independently of the account pilot.
Assess QUIC, WebTransport, and validator-to-sentry links according to the protocol each connection actually uses.
Node identity signatures and [OIP-28](oip-28.md) peer admission require separate review.

Test mixed versions and verify that a malformed exchange or timeout cannot silently force a classical retry.
Report confidentiality coverage by transport, including any links still using classical key exchange.

**Phase 3 is complete** when compatible peers negotiate hybrid sessions and operators can identify legacy sessions and detect downgrades.

### Phase 4 — Evaluate native frame transactions

Use [EIP-8141](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-8141.md) type `0x06` as the reference for separating validation, payment approval, and execution.
Resolve its dependencies on [EIP-7851](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-7851.md) and gas accounting with Phase 5 before choosing which rules to activate together.
Keep proof-only protocol verifiers such as leanSPHINCS separate from Phase 1 EVM precompiles.
A contract verifying a `PROOF` frame must fail the call on an invalid proof because the frame checks call success and ignores a returned zero.

Trace who authorizes payment, pays, and receives refunds separately for frames, Paymaster sponsorship, and the [OIP-16](oip-16.md) GasAbs service.
Include sponsorship denial and execution failure.
Test that a proof alone cannot authorize an unapproved action or charge a different payer.

**Phase 4 is complete** when block production, import, and replay agree on validity, payer, nonces, charges, refunds, balances, receipts, and state root.

### Phase 5 — Migrate existing accounts at the same address

Under [OIP-29](oip-29.md) and [EIP-7702](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-7702.md), the original externally owned account (EOA) key can replace or clear a delegation.
This is why OneAccount7702 is outside the Proxy pilot.
Before an irreversible opt-in, demonstrate that the replacement key and recovery procedure work at the existing address.
Evaluate EIP-7851 for permanently disabling the old key's transaction and redelegation authority while allowing account code to manage subsequent delegation changes.

Test both signatures in [OIP-2](oip-2.md) independently.
In a `0x07` wrapper the sender signs the `0x02` operation and supplies the value, while the fee payer signs the sponsorship, pays for gas, and receives the unused gas refund.
Different wrappers can share the same transaction hash, so verify the complete wrapper each time.
A sender-only restriction would leave a migrated payer exposed.
Test the retired key in each role with the other signature valid, including pending transactions signed before migration.

Separately evaluate the account code check on `ecrecover` proposed by [EIP-8151](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-8151.md).
It still permits signer recovery for ordinary EIP-7702 delegations and lets account code vouch for individual signatures.
Review [ORC-42](../ORCs/orc-42.md) permits, [ORC-45](../ORCs/orc-45.md) transfers, [EIP-712](https://eips.ethereum.org/EIPS/eip-712) messages, ERC-1271, and custom verifiers for residual signing authority.

**Phase 5 is complete** when the retired key can no longer authorize transfers, redelegation, or sponsorship and recovery cannot restore its authority.
Verify normal use and recovery with replacement keys at the same address and disclose any incompatible contracts before users opt in.

### Phase 6 — Preregister validator keys and run shadow verification

Adapt [EIP-8483](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-8483.md) by preregistering validators' post-quantum public keys in StakeHub for the [OIP-22](oip-22.md) council.
Define how operator authorization and proof of possession bind a new key to the chain, operator, validator, and effective epoch.
Review registration and rotation alongside `geth validator authorize` and the existing BLS proof of possession.
Registration alone grants no vote.

Run post-quantum verification alongside existing checks and record missing signatures, quorum discrepancies, propagation delays, and round changes.
Missing or invalid shadow signatures must leave block validity and finality unchanged.

**Phase 6 is complete** when StakeHub rejects unauthorized changes and invalid proofs, nodes reconstruct the same epoch keys across rotations and restarts, and shadow checks have no effect on finality.

### Phase 7 — Migrate Istanbul PoSA consensus

Start from the shadow results and the [OIP-7](oip-7.md) message protocol.
In the [OIP-23](oip-23.md) PoSA profile, a `COMMIT` carries an outer ECDSA signature and an inner BLS seal.
The header carries one aggregate BLS signature and a signer bitset.
Cover both message authentication and header certificates, the [OIP-24](oip-24.md) random reveal, and the [OIP-35](oip-35.md) commitment to epoch signing keys.

Once shadow discrepancies are resolved, test **dual verification** on a fork that requires both legacy and post-quantum checks for the same decision.
Use the same authorized validator snapshot and [OIP-6](oip-6.md) quorum rule for both.
Count each validator once and reject a certificate that satisfies only one set of checks.

Before **legacy key retirement**, validate aggregation, key recovery, and historical synchronization independently.
If a stateful scheme such as XMSS is selected, demonstrate that backup, migration, and failover preserve signing history and prevent one-time key reuse.
Measure certificate size, verification time, and propagation against the one-second minimum block interval documented in [OIP-18](oip-18.md).

**Phase 7 is complete** when independent review and failure drills demonstrate safe finality and continued progress across epoch changes, duplicate signers, rotations, round changes, restarts, and recovery.
Verify synchronization and checkpoint consumers across both transitions.

### Follow-up proposals

This roadmap comes first in the drafting order.
The order of the remaining candidates does not reserve proposal numbers.

| Order | Proposal | Type | Scope and dependencies |
| --- | --- | --- | --- |
| 2 | [OIP-61](oip-61.md) Post-Quantum Signature Verification Precompiles | Core OIP | Verification and metering based on the Phase 0 inventory and Phase 1 benchmarks. |
| 3 | [ORC-62](../ORCs/orc-62.md) Post-Quantum Smart Account Validator | ORC | Hybrid authorization, recovery, and sponsorship using the Phase 1 interface and ORC-40. |
| 4 | Hybrid Post-Quantum P2P Key Exchange | Networking OIP | RLPx negotiation and downgrade handling based on the transport inventory. |
| 5 | Frame Transactions for ONEchain | Core OIP | Frame validity, payment, and replay in coordination with the EOA migration rules. |
| 6 | Quantum-Resistant EOA Migration | Core OIP | Opt-in retirement across OIP-29, both OIP-2 roles, contract signatures, and frames. |
| 7 | Validator Post-Quantum Key Registration | Core OIP | StakeHub authorization, rotation, and epoch snapshots under OIP-22. |
| 8 | Post-Quantum Istanbul Consensus | Core OIP | Message and certificate transition using registered keys and shadow results. |
| 9 | Post-Quantum Signature and Proof Aggregation | Core OIP | Evaluate aggregation against frame proofs and Istanbul certificates, with separate validity and performance tests. |

## Rationale

The Proxy pilot lets wallets measure the cost of requiring both signatures before users give up an existing signing key.
Accepting either signature would let a single compromised key authorize a transfer.
Requiring both increases the risk of lockout, which makes recovery testing part of the pilot.

Consensus has a different cost constraint.
For example, 15 individual ML-DSA-65 signatures occupy 49,635 bytes before metadata, compared with 96 bytes for one aggregate BLS seal.
This example illustrates propagation pressure without setting a quorum or choosing a validator algorithm.
Shadow verification lets operators measure this pressure before finality depends on the new signatures.

## Backwards Compatibility

This roadmap leaves existing transactions, contracts, peer protocols, and consensus rules unchanged.
Historical replay must reproduce the original results for transaction types `0x00` through `0x04` and `0x07`.
Verify historical certificates using the rules and validator keys in effect at their block heights.
The OIP-2 wrapper carries neither a type `0x04` authorization list nor a frame transaction.
Keep [OIP-13](oip-13.md) fee payer reporting consistent with the included wrapper.

At each fork and account migration boundary, revalidate pending and replacement transactions against the applicable state, including after a chain reorganization.
Compare the transaction pool, webtx, TxTracker, and RPC simulation with block production, import, and historical sync.
Keep local admission and sponsorship policies separate from block validity.

## Implementation and Activation

Use [go-cross v1.5.0](https://github.com/to-nexus/go-cross/releases/tag/v1.5.0), based on go-ethereum v1.17.10, as the proposed comparison baseline.
Record the exact client commit, specification revisions, algorithm parameters, and test vectors together.

Start on a local development network, then evaluate each change on ZoneZero before considering mainnet.
The Q1 2027 ZoneZero pilot is a development target.
This Draft records no PQC implementation, test result, adoption decision, or activation on either network.
Precompile addresses, gas schedules, fork groupings, and activation conditions remain open for the follow-up proposals.

Phases 1, 4, 5, and 7 require coordinated protocol upgrades.
Phase 2 needs no additional fork once its verifier is available, and Phase 3 can proceed through client releases.
For Phase 6, assess the [OIP-21](oip-21.md) system contract upgrade path and require a fork for any change to block validity.

Before mainnet activation, client and contract maintainers, wallet and sponsorship providers, and node operators should review the evidence relevant to their components.
Confirm that all target clients agree on valid and invalid vectors.
Use ZoneZero measurements to set acceptable limits for verification latency, propagation time, memory use, and sponsorship costs.
Review external audit findings and fixes, and rehearse upgrades and recovery.
Defer affected features with unresolved defects.
Record specification approval, code integration, testnet deployment, and mainnet activation separately under the applicable governance process.

## Security Considerations

A valid signature proves little if an attacker can substitute the registered key or change the verifier.
Review enrollment, privileged changes, and recovery while existing credentials are still trustworthy.
Proof of possession alone cannot establish the right to replace a validator key.
Recovery must never restore the authority of a retired key.

Large proofs can exhaust verification capacity, drain sponsorship budgets, or delay votes even when every signature is valid.
Test sustained load and malformed inputs before setting limits.
If dual verification stalls, operators need a coordinated recovery procedure.
An individual node that silently falls back to legacy checks can accept a block its peers reject.

## References

- [FIPS 203](https://csrc.nist.gov/pubs/fips/203/final), [FIPS 204](https://csrc.nist.gov/pubs/fips/204/final), and [FIPS 205](https://csrc.nist.gov/pubs/fips/205/final) define ML-KEM, ML-DSA, and SLH-DSA respectively.
- [EIP-8288](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-8288.md) explores frame proof aggregation. [EIP-8425](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-8425.md) considers wider key retirement and recovery for unmigrated accounts.
- [EIP-8530](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-8530.md) and [EIP-8559](https://github.com/ethereum/EIPs/blob/03339b653f312e688e106058f2fbffacfde95839/EIPS/eip-8559.md) provide comparison points for stateful consensus signatures and signing history migration.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
