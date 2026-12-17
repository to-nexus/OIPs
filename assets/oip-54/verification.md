# OIP-54 Implementation Verification

These checks support [OIP-54](../../OIPs/oip-54.md) and were performed on 2026-12-17.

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
Run this command from the root of that release.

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

A temporary Go test generated every proof for ranges of 2 through 70 blocks starting at height 100.
All 2,484 proofs had the expected length and element widths and reconstructed the client tree root.

A separate subtest used the in-process JSON-RPC HTTP handler with synthetic headers.
It checked both example proof lengths, retention of the zero node, the 2- and 86,400-block limits and a range ending at `2^63 - 1`.
The handler rejected all five block tags, malformed quantities, a height above the signed limit, invalid range ordering, targets outside the range and a range of 86,401 blocks.

## Verification Limits

The additional tests used a temporary harness outside the client release.
The checks did not contact a live provider, verify a published checkpoint, execute a downstream verifier contract or establish when any service switched formats.
