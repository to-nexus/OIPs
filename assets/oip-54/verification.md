# OIP-54 Implementation Verification

Checks for [OIP-54](../../OIPs/oip-54.md) ran on 2026-12-17.

## Release Boundary

| go-cross source | `cross_getCheckpointProof` behavior |
| --- | --- |
| [v1.4.2](https://github.com/to-nexus/go-cross/blob/68428b46ce976235eef9000a1b84f7ed1e03e43e/internal/ethapi/crossapi.go) | The method uses raw block hashes and includes absent siblings as in [OIP-15](../../OIPs/oip-15.md). |
| [v1.4.3](https://github.com/to-nexus/go-cross/blob/023a1feb21abfe5aca67a9502e262b3f399a521f/internal/ethapi/crossapi.go) | The method calls `checkpointLeaf` with the absolute block number and skips siblings with a nil hash. |
| [v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/crossapi.go) | The implementation file is byte-for-byte identical to v1.4.3. |

The [change introducing the new format](https://github.com/to-nexus/go-cross/commit/32d63eb0dd9f2f2d69419617cf3fabf76fefa704) retained the method signature and the inclusive range limit.
The [RPC registration](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/backend.go) and [console binding](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/web3ext/web3ext.go) still expose the `cross` method with three arguments.
The [block number decoder](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/rpc/types.go) caps heights at `2^63 - 1`.
The method rejects the negative values used internally for block tags.

## Client Test

The [existing regression test](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/crossapi_test.go) passed on go-cross v1.5.0 with Go 1.27.1 on darwin/arm64.

```sh
go test -mod=readonly -count=1 -v ./internal/ethapi -run '^TestCrossAPI_GetCheckpointProof$'
```

The test covers a 100-block range, range errors, an unavailable header, iteration through the largest signed 64-bit height and the five-block example in OIP-54.

## Independent Calculation

The following commands reproduce the client's single-leaf vector with Foundry.

```sh
encoded=$(cast abi-encode 'f(uint256,bytes32)' 1000000 \
  0x1111111111111111111111111111111111111111111111111111111111111111)
cast keccak "$(cast keccak "$encoded")"
```

The result was `0xaa040d2e337b40490365f32debbf80fd48474d6750fc750de6e0e5cd01357723`.

A separate tree calculation with `cast keccak` used the [five synthetic block hashes](../../OIPs/oip-54.md#test-cases) at heights 100 through 104.

| Value | Result |
| --- | --- |
| OIP-15 root | `0x87a1549615a817527af1266eecdda4c1f6353f5e4e775f54f0583ab3e6b5d0a6` |
| OIP-54 root | `0x2840dff574efea4e4fd15d64a1954654b4a2afede395bbfbc40a9c5a083d24ed` |
| OIP-54 leaf at 102 | `0x9ceb79b3e13b394dbe87a21aec0e13687f616721f057829224708ceafec3ced3` |
| OIP-54 leaf at 104 | `0xb72083f4d9efb21669172034e1940cc4afb5f0ed3ce394761d4871e1139cfcfd` |

All five new proofs reproduced the OIP-54 root.
The verifier rejected the old root, old sibling paths, a changed block number or hash, reversed siblings and the malformed proofs for block 104.

## Additional Local Checks

For every range length from 2 to 70 starting at height 100, a temporary Go test verified proof lengths, sibling widths and the reconstructed root for all 2,484 proofs.

A separate subtest used the in-process JSON-RPC HTTP handler with synthetic headers.
It checked both example proof lengths, retention of the zero node, the 2- and 86,400-block limits and a range ending at `2^63 - 1`.
The handler rejected all five block tags, malformed quantities, a height above the signed limit, invalid range ordering, targets outside the range and a range of 86,401 blocks.

## Live RPC Checks

`eth_chainId` identified each network.
For each hexadecimal height `n` from `0x64` through `0x68`, the check requested `eth_getBlockByNumber(n, false)` and `cross_getCheckpointProof(n, "0x64", "0x68")`.
After checking block numbers and parent links, the test rebuilt each tree from the returned hashes using `cast keccak`.

| Network | RPC endpoint | Locally computed root for blocks 100–104 |
| --- | --- | --- |
| ONEchain mainnet (`612055`) | `https://mainnet.onechain.nexus:22001` | `0x0d8264cc57fcedff6a54a1c30142d1633028458ad35a92199b0c051259640250` |
| ZoneZero (`612044`) | `https://testnet.onechain.nexus:22001` | `0xbf09c4176a8cd635d91a06e6d5b2e4907dcf5a124bb20322afd8f5eefbac3901` |

All ten proofs matched the computed siblings byte for byte and reconstructed the corresponding root.
On both networks, blocks 100 through 103 had three siblings each and block 104 had two, starting with the zero node.
ZoneZero reported `Geth/v1.4.3-stable-023a1feb/linux-arm64/go1.25.0` through `web3_clientVersion`.
Mainnet returned error `-32601` for that method, so its client version remains unverified.

## Checkpoint Producer and Verifier

References to `to-nexus/checkpoint-validator` and `to-nexus/cross-check-contracts` are [internal verification sources](../../README.md#verification-sources) and require repository access.
Run each command from the corresponding repository root.

Both [checkpoint-validator tests at `bbd9e82`](https://github.com/to-nexus/checkpoint-validator/blob/bbd9e82c3d5778e30c13c6e573ee0619e34de5a6/internal/checkpoint/cpimpl/hash_test.go) passed, reproducing the single leaf, the five-block root and both example proofs.

```sh
go test -mod=readonly -count=1 -v ./internal/checkpoint/cpimpl -run '^(TestBuildRootHash|TestLeafHash)$'
```

All five [CrossCheck v1.2.1 tests](https://github.com/to-nexus/cross-check-contracts/blob/eb4e22119f5937d3ced8d60b81d3811fbeecf194/test/CrossCheck.t.sol#L270-L349) selected below passed with Foundry 1.9.0 and Solidity 0.8.28.

```sh
forge test --offline --match-contract '^CrossCheckTest$' --match-test '^test_verifyBlock'
```

The validator-tree test accepted the example proofs for blocks 102 and 104 and rejected the claim for 103 using the hash and proof for 102.
Its [fixture](https://github.com/to-nexus/cross-check-contracts/blob/eb4e22119f5937d3ced8d60b81d3811fbeecf194/test/CrossCheck.t.sol#L856-L864) assigns the five-block root to the range 0–86,399.
[`verifyBlock`](https://github.com/to-nexus/cross-check-contracts/blob/eb4e22119f5937d3ced8d60b81d3811fbeecf194/src/CrossCheck.sol#L138-L147) checks membership against that root without enforcing the RPC sibling count for the stored range.

## Verification Limits

The release tests and live proofs agree on the leaf encoding, sibling order and padding rules, supporting retrospective registration of the RPC format.
Each endpoint supplied both hashes and proofs, so these checks did not authenticate a published checkpoint.
The client release excludes the temporary harness.
The contract tests ran locally.
Deployed verifier versions and the first use of this format by each service remain unverified.
