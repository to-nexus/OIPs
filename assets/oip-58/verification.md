# OIP-58 Implementation Verification

These checks support [OIP-58](../../OIPs/oip-58.md) and were performed on 2026-12-17.
References to `to-nexus/cross-contracts` are [internal verification sources](../../README.md#verification-sources) and require repository access.

## Release Boundary

| Source | Finding |
| --- | --- |
| Admin API in [go-cross v1.4.1](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/api_admin.go) and [v1.4.2](https://github.com/to-nexus/go-cross/blob/68428b46ce976235eef9000a1b84f7ed1e03e43e/eth/api_admin.go) | v1.4.2 adds `SuspendIstanbulValidator` with a shared 30-second timeout and up to three attempts. |
| [Admin API in v1.5.0](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/api_admin.go), [node key](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/node/config.go) and [contract addresses](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/const.go) | The local node key signs a call to StakeHub at `0x1002`. The method checks inclusion by hash before comparing nonces. |
| [RPC decoder](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/rpc/json.go), [handler](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/rpc/handler.go) and [error codes](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/rpc/errors.go) | The argument is decoded as a Go `uint64`. A callback error suppresses the result, even if the Go method returned a hash alongside the error. |
| [Transaction defaults](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/internal/ethapi/transaction_args.go), [system transaction classifier](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine.go) and [replay state](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/state_accessor.go) | The initial nonce comes from the pool. The dynamic-fee transaction follows ordinary execution. Failure diagnosis reconstructs state before the included transaction. |
| [Breakpoint registry](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/upgrade.go) and [StakeHub at 5cbc608](https://github.com/to-nexus/cross-contracts/blob/5cbc608bd77ef186120308ec8219a016197efba2/src/StakeHub.sol) | The recorded StakeHub supports the operator's `suspend` call and lacks `suspendByValidator`. |
| StakeHub in [v2.0.8](https://github.com/to-nexus/cross-contracts/blob/b93e2c5102dc793bdc1bced34554e98e66cb9ed7/src/StakeHub.sol), [v2.0.9](https://github.com/to-nexus/cross-contracts/blob/3905c3a02fd4825739f2cc61dc8c9a11a3670fc2/src/StakeHub.sol) and [v2.0.12](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/src/StakeHub.sol) | The validator entry point is absent in v2.0.8 and present in both later revisions. v2.0.12 checks the current validator address and applies the OIP-56 lifecycle rules. |

## Release Tests

Run from go-cross v1.5.0 with the Go dependencies available.
The node fixture needs permission to open a UDP socket for discovery.

```sh
go test -mod=readonly -count=1 -v ./eth -run '^TestAdminAPI_SuspendIstanbulValidator$'
go test -mod=readonly -count=1 -v ./consensus/istanbul/engine ./rpc \
  -run '^Test(IsSystemTransaction|ParsePositionalArguments|ParsePositionalArgumentsEmpty)$'
```

All four top-level Go tests passed with Go 1.27.1 on darwin/arm64.
The first run of the [admin test](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/eth/api_admin_test.go) stopped at the sandbox's UDP bind restriction.
The unchanged test passed all five cases when the node could open its socket.
It checked the signer, transaction type, calldata, waiting for inclusion, nonce conflicts before and after pool admission, a failed receipt and an unregistered node's estimation error.
The [engine test](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/consensus/istanbul/engine/engine_test.go) checked classification and the [RPC tests](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/rpc/jsonscan_test.go) checked positional argument parsing.

Run from cross-contracts v2.0.12 with locked dependencies installed.

```sh
forge test --offline --match-contract '^(StakeHubTest|ValidatorSetTest)$' --match-test '^test_suspend'
```

All 15 [StakeHub tests](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/StakeHub.t.sol) and four [ValidatorSet tests](https://github.com/to-nexus/cross-contracts/blob/180efbbbf54838097759aa245c21b1a15451bfa9/test/ValidatorSet.t.sol) passed with Foundry 1.9.0 and Solidity 0.8.30.
They cover current-address authorization, replacement and clearing of a deadline, last-member protection and the need for reelection after removal.

## Local RPC Checks

A temporary Go test overlay reused the two-validator genesis fixture with discovery and outbound dialing disabled.
It attached an in-process RPC client to the node's registered APIs.
All eight cases passed.

| Case | Observed result |
| --- | --- |
| Set `2000000000` and clear with `0` using the client's embedded contracts | Both calls returned the included hash. Reading `getValidatorSuspendInfo(operator)` through `eth_call` returned `(2000000000, true)` and then `(0, false)`. |
| Repeat with the v2.0.12 StakeHub and ValidatorSet runtimes | The signed inputs and both state transitions matched the embedded-contract case. |
| Invalid arguments and checked conversion | Omitted, null, quoted hexadecimal, quoted decimal, negative, fractional, extra and overflowing arguments returned `-32602`. Both `2^48` and `2^64 - 1` reached estimation and returned code `3` with `SafeCastOverflowedUintDowncast(uint8,uint256)`. The pool remained empty. |
| Remove the StakeHub proxy from genesis | The RPC returned `-32000` with `stake hub is not deployed` and added no transaction. |
| Consume nonces 0, 1 and 2 with other transactions | All three signed requests carried identical calldata. The RPC returned `-32000` with `suspend tx is dropped 3 times`. |
| Suspend the other validator first in the same block | The RPC returned `-32000` with the included hash and `NotEnoughValidators()` in the message. |
| Cancel the Go method's context after pool admission | It returned the pending hash and a cancellation error. Including that transaction later produced a successful receipt. |
| Wait for the RPC deadline without producing a block | After 30 seconds the RPC returned `-32000` with the pending hash and `context deadline exceeded` in the message. The same transaction subsequently succeeded. |

The [custom genesis builder](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/core/genesis_cross.go) uses [predeploy allocations](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/params/predeploy/predeploy.go).
The [embedded StakeHub](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/latest/stake_hub.go) and [embedded ValidatorSet](https://github.com/to-nexus/go-cross/blob/49654822814fd36be7ff209c7956074eb36673d9/contracts/latest/validator_set.go) runtime bytes differed from the locally compiled v2.0.12 artifacts.
The second case substituted only those two implementation runtimes before genesis initialization.
It exercised a fresh configuration without migrating existing storage.

## Encoding Checks

These Foundry commands reproduce the calldata and unregistered-validator error selector.

```sh
cast calldata 'suspendByValidator(uint256)' 2000000000
cast sig 'ValidatorNotExists()'
```

The outputs matched the [OIP-58 test vector](../../OIPs/oip-58.md#test-cases) and `0x5926e0c3` respectively.

## Verification Limits

The release commands exclude the temporary overlay.
The Go tests imported synthetic blocks and used ordinary signed transfers to consume nonces.
They did not run a live Istanbul proposer, observe an epoch change, inspect deployed proxies or test a public transport.
The missing-receipt and unavailable-replay-state paths were inspected in source only.
