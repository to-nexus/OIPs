---
oip: 28
title: Validator Peer Admission
description: How Istanbul nodes check authenticated peers at the eth handshake and while connected.
author: ONEchain Contributors
status: Final
type: Standards Track
category: Networking
created: 2026-10-29
requires: 12, 22
---

# OIP-28: Validator Peer Admission

## Abstract

An eligible Istanbul node restricts `eth` connections to eligible peers, trusted peers and outbound static dials.
A node that cannot establish its own eligibility stays open for synchronization.

## Motivation

A validator may need to keep signing after its operator rotates keys.
A replacement may need to synchronize before it joins the signing set.
Operators need to know which identities can connect during that interval.

## Specification

### Identity and Eligibility

Use the last 20 bytes of each authenticated devp2p node ID as the node key address.
Read the local head separately for each address lookup.
A missing head returns false without an error.

Check the [OIP-22 snapshot](oip-22.md#periods-and-epochs) at that head first.
Members qualify immediately, including a previous validator address that still has signing duties.
Before PoSA, return the membership result or the snapshot error.
Under PoSA, consult StakeHub for a nonmember or when the snapshot lookup fails.

On a cache miss, call `isEligibleValidator(address)` at the head's block number.
Use either boolean result directly.
Only an error containing `execution reverted` triggers the following fallback at that height.
Other lookup errors propagate to the admission decision.

1. Resolve a nonzero operator with `validatorToOperator` and require `getValidatorAddress(operator)` to match the node address.
2. Require `isBlackListed(operator)` to be false.
3. Require `getStakedAmount(operator) >= minValidatorStake()`.
   The [OIP-57 pool](oip-57.md#account-balances) excludes pending withdrawals.

The direct query in StakeHub v2.0.8 checks the operator mapping, blacklist and stake but omits the current-address comparison.
After [rotation](oip-55.md#key-rotation), the retained mapping can therefore keep the previous address eligible.
[StakeHub v2.0.10 and the later revisions checked](../assets/oip-28/verification.md#address-rotation) require the current address too.
[OIP-56 suspension, jail or revocation](oip-56.md#activity-and-membership) alone does not disqualify an otherwise eligible address.

### Admission Decision

Apply the first matching row before reading or writing [OIP-12 Status](oip-12.md) and again when rechecking a connected peer.

| Condition | Decision |
| --- | --- |
| Trusted connection or outbound static dial | Allow without eligibility checks. |
| Checker absent, local node ineligible or local lookup fails | Allow without checking the remote address. |
| Local node eligible and peer eligible | Allow. |
| Local node eligible and peer ineligible or peer lookup fails | Reject. |

An inbound connection gets no exception from the static list.
Bootnode status suppresses the generic rejection warning only.
A rejected peer may already have sent its own Status.
A failed recheck disconnects the peer with `DiscUselessPeer`.
Redialing repeats the same decision.

### Reference Timing

The client rechecks connected peers every 30 seconds, with at most eight checks in parallel.
It caches positive and negative StakeHub results for one minute by address across head changes.
The client leaves errors uncached and gives snapshot membership precedence over any cached result.
Only the fallback shares a ten-minute minimum stake cache across addresses.
These timers set no fixed disconnection deadline.

## Rationale

Checking the snapshot first preserves connectivity for validators still responsible for signing.
Allowing a local lookup failure lets a syncing node recover state.
Once the node knows it is eligible, it requires a positive peer result unless a connection exception applies.

## Backwards Compatibility

Admission changes no message encoding, signing authority or block validity rule.
Other handshake and capacity checks still apply.
[OIP-59](oip-59.md#browser-admission) separately describes anonymous browser access.

## Test Cases

| Case | Expected result |
| --- | --- |
| Local state unavailable, then restored with an ineligible peer | Allow synchronization, then disconnect on recheck. |
| Eligible node receives an untrusted inbound static-listed peer whose lookup fails | Reject before local Status I/O. |
| Previous key in the snapshot and a replacement eligible through StakeHub | Allow both. Recheck the previous key through StakeHub once it leaves the snapshot. |
| Stake falls below the minimum while a positive result is cached | Keep the peer until a check observes ineligibility. Reject a redial while the negative result holds. |
| A peer with a cached negative joins the snapshot | Allow immediately. |

## Reference Implementation

[go-cross v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/protocols/eth/permission.go#L71-L191) applies the same decision at admission and revalidation.
The [verification record](../assets/oip-28/verification.md) links the client and contract revisions, archive queries and reproducible tests.

## Implementation and Activation

OIP-28 records existing node policy under [OIP-1's retrospective registration process](oip-1.md#documenting-existing-deployed-behavior).
The handler enables it when the Istanbul engine exposes `IsValidatorAt`.
Mainnet and ZoneZero archive endpoints reported go-cross v1.4.3 with connected peers.
The [corresponding sources](../assets/oip-28/verification.md#implementation-review) match v1.5.0 on the admission decision and sweep.
Individual operators' settings, deployed binaries and the first rollout remain unverified.
Registration schedules no network activation.

## Security Considerations

Trusted peers, outbound static dials and local lookup failures can admit ineligible peers.
Rotation alone cannot guarantee immediate disconnection of an old key.
Nodes must still verify signatures and blocks independently of peer admission.

## Copyright

Copyright and related rights waived via [CC0](../LICENSE.md).
