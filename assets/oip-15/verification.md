# OIP-15 Implementation Verification

The original [OIP-15](../../OIPs/oip-15.md) checks used [go-cross revision 4c0838f][baseline].
The proof vectors were computed on 2026-10-28, and the test below was run on 2026-10-29.

## Implementation Sources

- [Method, range checks, tree, and proof](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/internal/ethapi/crossapi.go).
- [Namespace registration](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/internal/ethapi/backend.go).
- [Console binding](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/internal/web3ext/web3ext.go).
- [Merkle library `github.com/xsleonard/go-merkle` v1.1.0](https://github.com/xsleonard/go-merkle/blob/v1.1.0/merkle.go), used with hash sorting enabled and leaf hashing disabled.

## Format Change

On 2026-12-17, the method and test files at `4c0838f` matched those in [go-cross v1.4.2](https://github.com/to-nexus/go-cross/commit/68428b46ce976235eef9000a1b84f7ed1e03e43e) byte for byte.
[OIP-54](../oip-54/verification.md) compares the v1.4.3 and earlier roots for the same five synthetic hashes.

## Existing Regression Test

The following test passed in an isolated source snapshot of the reference revision:

| Package | Test | Checked behavior |
| --- | --- | --- |
| [internal/ethapi][crossapi-tests] | `TestCrossAPI_GetCheckpointProof` | Expected proofs for valid ranges, and the `invalid block number`, `invalid range`, `range too large`, and missing-header errors, including a range ending at the largest signed 64-bit value. |

To repeat this test from a checkout of the reference revision:

```sh
go test ./internal/ethapi -run '^TestCrossAPI_GetCheckpointProof$' -count=1
```

## Vectors

The proof vectors in the proposal were computed with the reference client's tree and proof functions in a temporary test.
That test also checked the proposal's verification algorithm against every leaf index for ranges of 2 to 70 blocks.
The roots for `c = 2` and `c = 3` were recomputed independently with `cast keccak` and matched the proposal.

## Verification Limits

The method was not called over a JSON-RPC transport, and JSON-RPC error codes were not checked.
Downstream checkpoint producers and verifiers were not tested against the proposal.
No provider exposure or production endpoint behavior was audited.

[baseline]: https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156
[crossapi-tests]: https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/internal/ethapi/crossapi_test.go
