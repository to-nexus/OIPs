# OIP-13 Implementation Verification

The [OIP-13](../../OIPs/oip-13.md) checks used [go-cross `4c0838f`](https://github.com/to-nexus/go-cross/commit/4c0838f828f3a6300a1bd09fc70fec474a07a156).

## Implementation Sources

| Area | Source |
| --- | --- |
| RPC submission, transaction objects, receipts, and estimation entry point | [api.go](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/internal/ethapi/api.go) |
| Construction and simulation argument schema | [transaction_args.go](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/internal/ethapi/transaction_args.go) |
| Sender-balance limits during gas estimation | [gasestimator.go](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/eth/gasestimator/gasestimator.go) |
| Optional sponsorship-service client and eligibility checks | [gasabs/client.go](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/internal/ethapi/gasabs/client.go) |

## RPC Checks

Temporary checks verified the [response excerpt](../../OIPs/oip-13.md#test-cases), pending and included gas prices, and receipt fields.
They also checked the raw-submission hash, rejection of an invalid payer signature, and construction of simulation arguments without a payer.
The existing [TestEstimateGas](https://github.com/to-nexus/go-cross/blob/4c0838f828f3a6300a1bd09fc70fec474a07a156/internal/ethapi/api_test.go#L722) test also passed.
To repeat that test, run the following command in the pinned go-cross checkout.

```sh
go test ./internal/ethapi -run '^TestEstimateGas$' -count=1
```

## Verification Limits

The submission checks used a capturing backend.
They did not exercise pool admission, mining, or a live RPC endpoint.
Testing optional sponsorship requires a configured service.
