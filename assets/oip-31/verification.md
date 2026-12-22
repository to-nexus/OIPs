# OIP-31 Implementation Verification

On 2026-12-18, the checks reproduced the Prague boundary on ONEchain mainnet and ZoneZero, queried archived state through the first overwrite and exercised the [OIP-31](../../OIPs/oip-31.md) runtime on [go-cross v1.5.0][release].

## Implementation Review

The [parent-hash call review](https://github.com/to-nexus/go-cross/pull/43#pullrequestreview-3204028909) covered the processor, miner and runtime constants.
The [installation review](https://github.com/to-nexus/go-cross/pull/53#pullrequestreview-3914250815) covered the Prague registry.
The approved revisions differed from the respective merges only in `version/version.go` and `cmd/utils/flags.go`.
[OIP-21](../oip-21/verification.md#implementation-review) records the network-specific registry reviews.

go-cross v1.5.0 uses the same [pre-execution hook](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L224-L241) for [assembly](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/miner/worker.go#L394) and [import](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L118).
The [processor](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L224-L241) runs the call before ordinary transactions.
[Istanbul finalization](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go#L1033) applies the [Prague entry](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go#L300-L313) afterwards.
[Genesis construction](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/genesis_cross.go#L451-L453) supplies the runtime when Prague is active and no code was supplied.

The [runtime](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/protocol_params.go#L271-L273) matches [EIP-2935](https://eips.ethereum.org/EIPS/eip-2935) after removing its deployment prefix.
Its Keccak-256 hash is `0x6e49e66782037c0555897870e29fa5e552daf4719552131a0abce779daec0a5d`.
The installation order leaves one missing parent hash compared with a contract present before the fork.
The [opcode](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/instructions.go#L407-L428) still reads at most 256 previous blocks.

## Historical Replay

The [replay tests](replay_test.go) used each network's historical registry and the following archive endpoints.

| Network | Endpoint | go-cross revision | First Prague block `H` | Timestamp |
| --- | --- | --- | ---: | ---: |
| Mainnet (612055) | `https://mainnet-archive.onechain.nexus:22001` | [`1646df7`](https://github.com/to-nexus/go-cross/commit/1646df77cdfcf32e5f5c828560672f1384f590d2) | 34,808,967 | 1780282800 |
| ZoneZero (612044) | `https://testnet-archive.onechain.nexus:22001` | [`bbfcdb4`](https://github.com/to-nexus/go-cross/commit/bbfcdb49559801ed8a5bcefa3a312359897489aa) | 29,365,581 | 1778814000 |

Each test pins the hash of `H + 1` and checks the parent links, Prague predicates and transaction roots.
It executes both raw blocks from their respective parent state roots, including the [four signed initializers](../oip-19/verification.md#historical-initializers) in `H`.
All four blocks matched header gas usage, logs bloom, receipt root and state root.

`debug_getRawBlock` supplied the blocks and `debug_executionWitness` supplied trie nodes and code for three of them.
The older processors also touched the empty beacon roots account, so the tests added its parent-state proof.
For ZoneZero at `H`, the witness request failed on the ValidatorSet initializer at `0x1001`.
The [later registry](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go#L74-L78) uses different initialization data.
The test traces the five ordinary transactions with `prestateTracer`, adds the upgrade accounts and retrieves parent-state nodes and code with `eth_getProof` and `eth_getCode`.
The original ZoneZero registry executes the complete block locally.

The processors at these two revisions call the beacon roots address first and the history address second.
A static call on a state copy immediately after the second call queried the parent height.
At `H` it returned empty bytes.
At `H + 1` it returned the hash of `H` from the [mainnet](../oip-21/mainnet.json) or [ZoneZero](../oip-21/zonezero.json) vector.
These probes leave the archived transactions and their receipts unchanged.

## Archive Queries

At `H - 1` the history address had no code.
At `H` both archives reported nonce 1, the runtime hash above and the empty storage trie root.
The following checks used block-end state, including finalization.

For each row, use `eth_getStorageAt` for slots `(H - 1) mod 8191` and `H mod 8191`.
The slot pairs are 5407 and 5408 on mainnet and 845 and 846 on ZoneZero.
Call the history address with `eth_call` at the same block tag, encoding each query height as a 32-byte word.
Compare nonzero results with the hash from `eth_getBlockByNumber` at the requested height.

| Block tag | First slot | Second slot | Query for `H - 1` | Query for `H` |
| --- | --- | --- | --- | --- |
| `H - 1` | Zero | Zero | Empty bytes | Empty bytes |
| `H` | Zero | Zero | Zero word | Revert |
| `H + 1` | Zero | Hash of `H` | Zero word | Hash of `H` |
| `H + 8190` | Zero | Hash of `H` | Zero word | Hash of `H` |
| `H + 8191` | Hash of `H + 8190` | Hash of `H` | Revert | Hash of `H` |
| `H + 8192` | Hash of `H + 8190` | Hash of `H + 8191` | Revert | Revert |

Both networks matched every row.
At each sampled height from `H` onwards, querying the current height reverted.
From `H + 1` onwards, the parent query matched the header's parent hash.

## Reproduction

Run from the OIPs root with Go 1.27.1 and a go-cross repository containing all three commits.
The [runtime test](history_test.go) runs locally.
The two replay tests need the archive methods listed above.

```sh
(
  set -eu
  base="$PWD/assets/oip-31"
  work=$(mktemp -d)
  verify_oip31() {
    src="$work/$2"
    mkdir "$src"
    git -C "${GO_CROSS:-../go-cross}" archive "$2" | tar -xf - -C "$src"
    printf '{"Replace":{"%s/core/oip31_test.go":"%s/%s_test.go"}}\n' \
      "$src" "$base" "$3" > "$src/overlay.json"
    (cd "$src" && go test -mod=readonly -count=1 -v -overlay=overlay.json ./core -run "^TestOIP31_${1}$")
  }
  verify_oip31 ProcessParentBlockHash 49654822814fd36be7ff209c7956074eb36673d9 history
  verify_oip31 Replay/Mainnet 1646df77cdfcf32e5f5c828560672f1384f590d2 replay
  verify_oip31 Replay/ZoneZero bbfcdb49559801ed8a5bcefa3a312359897489aa replay
)
```

All three tests passed.
The runtime test committed a Prague-active genesis and checked the block 1 write, access-list reset, empty slots, both query bounds, malformed calldata and the first overwrite.
It used synthetic parent hashes at blocks 8191 and 8192.
A replacement runtime wrote to slot zero and reverted.
[v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/state_processor.go#L473-L505) continued with the original slot value.
The [earlier panic path](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/core/state_processor.go#L295-L321) was checked in source only.

## Verification Limits

The replay establishes execution order and agreement with historical roots.
Archive queries cover the first wrap, and local tests cover invalid inputs and genesis behavior.
Together they support [retrospective registration](../../OIPs/oip-1.md#documenting-existing-deployed-behavior).

The checks did not validate consensus seals, run a full sync or execute the upstream conformance suite.
The v1.5.0 ZoneZero replay limitation still applies.
Exact deployed binaries and minimum compatible releases remain unverified.

[release]: https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9
