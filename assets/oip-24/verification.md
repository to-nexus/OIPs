# OIP-24 Implementation Verification

On 2026-12-18, the checks compared [OIP-24](../../OIPs/oip-24.md) with [go-cross v1.5.0][release], archived headers, EVM calls and two mined StakeHub registrations.

## Implementation Review

The original inspection on 2026-10-29 used [revision 4c0838f](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156) and hand calculations.
The [BLS review](https://github.com/to-nexus/go-cross/pull/53#pullrequestreview-3914250815) covered direct signing, reveal verification and parent mixing.
The approved revision differed from the merge only in `cmd/utils/flags.go`.
The approved [v1.4.2 tree](https://github.com/to-nexus/go-cross/pull/94#pullrequestreview-5823460313) matched its merge.
These approvals cover client changes.

| v1.5.0 path | Behavior checked |
| --- | --- |
| [PoSA predicate](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L810-L818) and [network settings](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go#L30-L93) | With PoSA configured, a non-genesis block must satisfy Breakpoint and reach at least its timestamp plus one second. |
| [Preparation](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L812-L880) and [signing](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/backend.go#L298-L318) | ECDSA signs the Keccak-256 hash of the payload. BLS signs the payload directly. |
| [VerifySeal](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L797-L809) and [proposer verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L542-L617) | Check difficulty, membership, signature and the entire digest against the supplied set and parent. |
| [Digest versions](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/types/istanbul.go#L122-L153), [block context](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/evm.go#L70-L75) and [opcode](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/instructions.go#L457-L460) | At Istanbul difficulty 1, the EVM exposes the hash of the full digest. The difficulty-zero branch uses the digest directly. |

## Archive Checks

The [11 vectors](vectors.json) include two ECDSA and nine BLS reveals.
At Breakpoint height `H`, each chain still used ECDSA.
Its next two blocks followed at one-second intervals and used BLS.

| Archive | Chain ID | H | Timestamp at H | Other sampled blocks |
| --- | ---: | ---: | ---: | --- |
| [Mainnet](https://mainnet-archive.onechain.nexus:22001) | 612055 | 34,808,967 | 1780282800 | 35,575,816 |
| [ZoneZero](https://testnet-archive.onechain.nexus:22001) | 612044 | 29,365,581 | 1778814000 | 31,168,503 and 44,834,405–44,834,407 |

On ZoneZero, block 44,834,406 at timestamp 1794286800 carried the first version 2 prefix.
It mixed the last 16 bytes of the version 1 parent digest into the new tail.

To compare a vector with the archive, check `eth_chainId` and fetch the block and parent with `eth_getBlockByNumber(height, false)`.
Check the block hash, parent link and timestamp.
Read the proposer from `miner`, the digest from `mixHash` and the reveal from the sixth RLP element of `extraData`.
Use the [initial keys](../oip-21/verification.md#archive-rpc-checks) for the first BLS blocks.
For later samples, pair the validator addresses and keys in positions 2 and 8 of the preceding epoch header, including ZoneZero block 44,834,400.

At each sampled height, `eth_getCode` returned `0x` for `0x0000000000000000000000000000000000024024`.
An `eth_call` to that address at the same height used a state override setting its code to `0x445f5260205ff3`.
The code returns the 32-byte result of `PREVRANDAO`.
All 11 results matched both `cast keccak` of the reconstructed digest and local EVM execution.
The [OIP-23 checks](../oip-23/verification.md#archive-checks) cover full header verification across the transitions.

## Signer Registration

At each `H`, the ERC-1967 implementation slot of StakeHub at `0x1002` pointed to `0xa002`.
Both runtime hashes matched the [OIP-21 builds](../oip-21/verification.md#runtime-builds).
The implementation code also matched at each sampled registration.
Calls to `getSignerAddress(address)` at `H` matched all 21 mainnet and seven ZoneZero keys in the initial configurations.

The following links are [internal verification sources](../../README.md#verification-sources).
Initialization checks addresses and key length before adding configured validators without individual proofs.
Subsequent registrations and key updates call `_checkSigner`.

| Network | Initial keys | Registration | Key update | Proof check |
| --- | --- | --- | --- | --- |
| Mainnet | [initialize](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol#L106-L149) | [applyValidator](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol#L243-L282) | [updateSigner](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol#L316-L333) | [_checkSigner](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol#L924-L950) |
| ZoneZero | [initialize](https://github.com/to-nexus/cross-contracts/blob/c6d634a6b498d3babd21992082b95c1714030241/src/StakeHub.sol#L106-L149) | [applyValidator](https://github.com/to-nexus/cross-contracts/blob/c6d634a6b498d3babd21992082b95c1714030241/src/StakeHub.sol#L240-L279) | [updateSigner](https://github.com/to-nexus/cross-contracts/blob/c6d634a6b498d3babd21992082b95c1714030241/src/StakeHub.sol#L313-L330) | [_checkSigner](https://github.com/to-nexus/cross-contracts/blob/c6d634a6b498d3babd21992082b95c1714030241/src/StakeHub.sol#L894-L920) |

The two `registration` entries in [vectors.json](vectors.json) identify successful `applyValidator(address,bytes,bytes,string)` transactions (`0x4eb97e1b`).
Each receipt contained a matching `ValidatorApplied` log.
The epoch header paired the registered key with the validator that later proposed the sampled block.
The key also matched the operator's StakeHub entry at that block.

| Network | Registration block | Epoch | Proposer block |
| --- | ---: | ---: | ---: |
| Mainnet | 35,524,406 | 35,575,800 | 35,575,816 |
| ZoneZero | 29,815,655 | 31,168,500 | 31,168,503 |

In both `debug_traceTransaction` call traces, StakeHub delegated to `0xa002` and the [BLS precompile](../oip-27/verification.md#independent-vectors) at `0xc0` returned `0x01` for the following input.

```text
digest = Keccak256(operator[20] || publicKey[48] || uint256BE(chainId))
input  = digest[32] || proof[96] || publicKey[48]
```

At the parent height, `eth_call` with the original sender, target, value and calldata succeeded.
Replacing only the proof with 96 zero bytes returned `InvalidSignerProof()` (`0x110c1bd5`).

Separate `updateSigner(bytes,bytes)` simulations at `H` used the first configured operator on each network and a test BLS key with scalar 24.
Signing the digest above with `protolambda/bls12-381-util` v0.1.0 produced a successful call and a precompile result of `0x01` in `debug_traceCall`.
The second operator, the other network's proof for its own operator and a 95-byte proof each triggered `InvalidSignerProof()`.
A 47-byte key triggered `InvalidSignerAddress()` (`0x4501a919`).
No transaction was submitted.

## Local Tests

Run from the OIPs root with `GO_CROSS` pointing to a clean [v1.5.0][release] checkout.

```sh
(
  set -eu
  base="$PWD/assets/oip-24"
  cd "${GO_CROSS:-../go-cross}"
  export OIP24_VECTORS="$base/vectors.json"
  overlay=$(mktemp)
  printf '{"Replace":{"%s/consensus/istanbul/engine/oip24_test.go":"%s/reveal_test.go"}}\n' \
    "$PWD" "$base" > "$overlay"
  go test -mod=readonly -count=1 -v -overlay="$overlay" \
    ./consensus/istanbul/engine ./core/types \
    -run '^(TestOIP24_Reveal|TestEnginePrepare|TestMakeMixHashBLS|TestMakeIstanbulDigest|TestIsIstanbulDigest|TestEngineVerifyCommittedSeals)$'
)
```

All six tests passed with Go 1.27.1.
The [overlay](reveal_test.go) reconstructs minimal headers and a one-proposer set for `VerifySeal`.
It recovers the ECDSA addresses and independently verifies all nine BLS reveals and both registration proofs with `protolambda/bls12-381-util`.
An extra Keccak-256 step invalidated each BLS message.
The test recomputes the digest and passes the random word from `core.NewEVMBlockContext` into `runtime.Execute`.

An unauthorized proposer, a swapped prefix and a flipped digest bit each failed verification.
Changing the parent tail invalidated only the PoSA digests.
A missing key, another validator's key, a different chain ID and a 95-byte reveal all failed BLS verification.

## Verification Limits

The overlay uses fixed inputs and leaves block hashes and transaction identifiers for archive lookup.
It does not replay full blocks, reconstruct council elections or run a live validator.
The registration samples predate [OIP-55's ECDSA authorization](../../OIPs/oip-55.md).
The checks establish neither historical proofs for the initial keys nor a mined key update.
Mainnet Bravo activation, deployed client versions, minimum releases and independent-client agreement remain unverified.

The [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior) pull request must record the evidence, limits and author and editor accuracy checks.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
