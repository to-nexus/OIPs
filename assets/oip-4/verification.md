# OIP-4 Implementation Verification

[OIP-4](../../OIPs/oip-4.md) describes the Istanbul rules in [go-cross v1.5.0](https://github.com/to-nexus/go-cross/commit/49654822814fd36be7ff209c7956074eb36673d9).
The release comparisons, tests and RPC checks below ran on 2026-12-17.

## Implementation Review

The initial inspection on 2026-10-28 used [revision `4c0838f`](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156).
On 2026-10-29, `TestVerifyHeader` rejected difficulty `2` and a temporary test reproduced the proposal's `PREVRANDAO` vector.
That revision relied on Adventure to keep Shanghai from selecting Ethereum post-merge preparation.

[go-cross PR #94](https://github.com/to-nexus/go-cross/pull/94) routed Istanbul header verification, preparation, sealing and finalization through the Istanbul engine and added a zero-difficulty block import guard.
The [maintainer approval](https://github.com/to-nexus/go-cross/pull/94#pullrequestreview-5823460313) covered revision `c582d74`.
Its Git tree matches [v1.4.2](https://github.com/to-nexus/go-cross/commit/68428b46ce976235eef9000a1b84f7ed1e03e43e).
That approval applies only to the client implementation.

| v1.5.0 path | Observed behavior |
| --- | --- |
| [Engine setup](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/ethconfig/config.go#L245-L266) and [wrapper](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/beacon/consensus.go) | Startup requires `terminalTotalDifficulty`. The wrapper selects Istanbul even when `IsPostMerge` returns true. |
| [Preparation and verification](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go) | `Prepare` writes difficulty `1` and header verification enforces it. The separate `CalcDifficulty` helper returns zero and does not supply the prepared header's difficulty. |
| [Announcements](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/handler.go#L280-L307) and [imports](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/blockchain.go) | The fetcher rejects zero difficulty. Full import checks the whole batch before execution. Header, cutoff and receipt imports call [`ValidateHeaderChain`](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/headerchain.go#L287-L321). |
| [Mining](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/miner/worker_cross.go#L925-L950) and [legacy sync](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/downloader/legacy_sync.go) | The worker checks the parent's total difficulty before sealing. Legacy sync stops at the transition threshold. |
| [Execution rules](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config.go#L1472-L1496), [block context](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/evm.go#L49-L76), [instruction selection](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/vm/evm.go), and [network presets](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/config_cross.go) | Istanbul permits timestamp forks without a Merge transition. Difficulty `1` sets the random value to Keccak-256 of the digest. |

## Reproducing the Tests

From the OIPs repository root, use a clean go-cross v1.5.0 checkout at `../go-cross` or set `GO_CROSS` to its path.
The Go overlay adds [three tests](istanbul_test.go) to the client's backend package without modifying the checkout.

```sh
testfile="$PWD/assets/oip-4/istanbul_test.go"
cd "${GO_CROSS:-../go-cross}"
overlay=$(mktemp)
printf '{"Replace":{"%s/consensus/istanbul/backend/oip4_test.go":"%s"}}\n' "$PWD" "$testfile" > "$overlay"
go test -mod=readonly -overlay="$overlay" -count=1 -v ./consensus/istanbul/backend \
  -run '^(TestOIP4_.*|TestBeacon_.*|TestBlockChain_.*Istanbul|TestVerifyHeader)$'
```

All ten tests passed with Go 1.27.1 on darwin/arm64.
The seven release tests also passed on v1.4.2 with the same selector and no overlay.

| Tests | Coverage |
| --- | --- |
| [`TestBeacon_*`](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/beacon_test.go) | Valid Istanbul headers, a header accepted under Ethereum PoS rules but rejected under Istanbul, mixed batches, preparation and both finalization methods around Shanghai. |
| [`TestBlockChain_*Istanbul`](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/beacon_test.go#L192-L265) | Valid insertion and rejection of a zero-difficulty block at index 0 or 1 before storing the batch. The direct writer test checks safe and finalized pointers separately. |
| [`TestVerifyHeader`](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/backend/engine_test.go#L275-L330) | Invalid seals, malformed extra data and difficulty `2`. |
| `TestOIP4_Presets` | Both [genesis hashes](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/cross_params.go), difficulty, terminal total difficulty, active Shanghai and Adventure rules, and the digest vector. |
| `TestOIP4_Shanghai` | One-validator chains with Shanghai at time 2 and Adventure at 2, at 3 or unset. Each chain prepared, signed, verified and imported blocks at times 1, 2 and 3. The test checked total difficulty, the inactive Cancun predicate, `PUSH0` availability and `PREVRANDAO`. |
| `TestOIP4_InvalidDifficulty` | Changing only the signed header's difficulty to `0` or `2` failed single-header verification, header and cutoff imports, receipt import and full block insertion with and without a head update. |

## Live RPC Checks

The checks identified each network with `eth_chainId` and queried `eth_getBlockByNumber` at genesis, heights 1 and 100, and the observed head.
All eight headers had difficulty `1` and total difficulty equal to height plus one.
The genesis hashes matched the client presets.

| Endpoint | Chain ID | Observed head | `PREVRANDAO` at that height |
| --- | --- | --- | --- |
| `https://mainnet.onechain.nexus:22001` | 612055 | 52,018,852 | `0xbdb714e8f406320df0b87845684ce13d25cf0c57972e97860552ce27ae66ae5e` |
| `https://testnet.onechain.nexus:22001` | 612044 | 48,041,732 | `0x68071a2d49557cb8f3c52446af055e8d9f56b86d9b2cfe9c6df6e6c29425d833` |

At each fixed head height, a second header lookup returned the same block hash.
An `eth_call` with creation data `0x445f5260205ff3` and gas `0x186a0` returned the 32-byte result of opcode `0x44` using `PUSH0` for the memory offsets.
Both results matched `cast keccak` on the corresponding header's `mixHash`.

## Verification Limits

The reviewed routing change, repeatable import and activation tests, and live header and opcode results support retrospective registration of the existing Istanbul behavior.
The tests restore fixture timestamps after preparation and sign locally with one validator.
They did not run a peer session, a multi-validator network or a historical replay.

[`WriteBlockAndSetHead`](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/blockchain.go#L1989-L2055) trusts its caller.
The direct writer test intentionally bypasses validation and can move the local head to a zero-difficulty block while leaving the safe and finalized pointers unchanged.
The rejection results above apply to validated imports.

ZoneZero reported `Geth/v1.4.3-stable-023a1feb/linux-arm64/go1.25.0` through `web3_clientVersion`.
Mainnet returned `-32601` for that method.
These observations do not establish deployed binaries, minimum releases or historical fork times.
