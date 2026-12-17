---
oip: 28
title: Validator Peer Admission
description: Istanbul peer eligibility, static and trusted exceptions, and connected-peer revalidation.
author: ONEchain Contributors
status: Draft
type: Standards Track
category: Networking
created: 2026-10-29
requires: 12, 22
---

# OIP-28: Validator Peer Admission

## Abstract

This proposal documents the reference Istanbul node's peer admission policy.
It distinguishes consensus snapshot membership from StakeHub eligibility and local connection exceptions.

## Motivation

Operators need predictable connectivity during sync, validator rotation, and stake changes.
A council rule alone does not describe which peers a validator node accepts.

## Specification

### Identity and Eligibility

Derive the node key address from the last 20 bytes of the authenticated devp2p node ID.
Check the local head's [OIP-22](oip-22.md) consensus snapshot first.
Members remain eligible through address rotation while they still have signing duties.
Before PoSA, snapshot membership is the only eligibility test.

After PoSA activation, a nonmember must meet all three StakeHub conditions.

1. The address maps to a nonzero operator and matches its current validator address.
   An old mapping retained after [OIP-55 rotation](oip-55.md#key-rotation) is insufficient.
2. The operator is outside the blacklist.
3. Its stake meets `minValidatorStake`.
   The [OIP-57 pool](oip-57.md#account-balances) excludes pending withdrawals from `balanceOf(operator)` and restores the payout on cancellation.

[OIP-56](oip-56.md#activity-and-membership) suspension, jail or revocation alone does not disqualify an otherwise eligible address.

### Admission Decision

Check authenticated peers before the [OIP-12](oip-12.md) status exchange and on each revalidation.
Rejected peers exchange no status message at admission.

| Local or peer condition | Decision |
| --- | --- |
| Outbound connection dialed as a static peer, or a trusted peer | Allow before eligibility lookups. |
| Permission checker absent | Allow. |
| Local node is not an eligible validator | Allow. |
| Local eligibility lookup fails | Allow; the node may be syncing without usable local state. |
| Local node is eligible; peer is eligible | Allow. |
| Local node is eligible; peer is ineligible or its lookup fails | Reject. |

The static exception covers outbound dials only.
Inbound static peers need trusted status to bypass the check.
Bootnodes follow the same rules, though the reference client suppresses their handshake rejection log.
Admission grants no consensus vote or transaction validity exception.

For [OIP-59 browser submissions](oip-59.md#browser-admission), check local eligibility both at protocol start and before pool admission.
An eligible local address or a lookup error blocks anonymous access.

### Reference Timing

The reference sweeps connected peers every 30 seconds with up to eight concurrent checks.
It caches both positive and negative per-address eligibility for one minute and the minimum stake for ten minutes.
These local timers can delay enforcement after stake, blacklist or rotation changes.
They impose no block-validity rule or fixed disconnection deadline.

## Rationale

Snapshot membership keeps currently responsible validators connected through rotation.
Failing open for unknown local status allows synchronization, while a known validator rejects a peer whose eligibility cannot be established.

## Backwards Compatibility

This changes no wire message encoding or consensus validity rule.
Static/trusted configuration remains an operator choice and can admit nodes that would otherwise fail eligibility.

## Test Cases

| Case | Expected result |
| --- | --- |
| Snapshot validator with a rotated operator address | Allow until it ceases to be a snapshot member. |
| Suspended nonmember with the current address, sufficient stake and no blacklist entry | Pass the StakeHub eligibility check even with zero election power. |
| Static nonvalidator peer dialed by the local node | Allow. |
| Inbound connection from a static-listed nonvalidator | Check eligibility as for another peer. |
| Unknown local eligibility during sync | Allow. |
| Eligible local node; peer lookup error | Reject that peer. |
| Bootnode without eligibility or an explicit exception | Reject as for another peer. |
| Stake changes while cached | Apply the documented cache behavior, then re-evaluate and disconnect if required. |

## Reference Implementation

The reference client is [go-cross at revision 4c0838f](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156).

- [Admission decision and handshake](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/protocols/eth/permission.go).
- [Admission before the status exchange](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/protocols/eth/handshake.go).
- [Periodic revalidation](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/handler.go).
- [Snapshot-first eligibility](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/backend/backend.go).
- [StakeHub lookups and caches](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/consensus/istanbul/engine/consensus.go).
- [Existing admission tests](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/protocols/eth/permission_test.go).

See the [verification record](../assets/oip-28/verification.md) for tested cases and limits.

## Implementation and Activation

The handler enables this policy for an Istanbul engine exposing validator eligibility.

This Draft schedules no activation.
Deployed versions and activation history remain unverified.

The following checks remain before advancing beyond Draft.

- Verify identity derivation, rotation, sync-time lookup failures, and cache expiry with actual peers.
- Test that disconnected ineligible peers cannot regain permission solely by redialing.

## Security Considerations

Trusted/static exceptions and local-status lookup failures broaden connectivity.
Eligibility must be derived from authenticated identities, and cache staleness must not be confused with consensus authority.
Connection filtering does not replace message signature or block verification.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
