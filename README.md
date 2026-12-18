# ONEchain Improvement Proposals (OIPs)

ONEchain Improvement Proposals describe changes to the ONEchain protocol, shared client interfaces, and development processes.
This repository keeps proposal specifications, technical reasoning, discussion references, and revision history together.

See [OIP-1: OIP Purpose and Guidelines](OIPs/oip-1.md) for proposal registration, review, and maintenance.
Application-level standards are maintained separately in [ORCs](ORCs/README.md).
Publishing an OIP does not approve its technical design or activate a change on ONEchain.

## Verification Sources

Verification records identify the source revisions and limits of each check.
References marked as internal verification sources require permission to the cited implementation repository.
These citations preserve the evidence used for internal verification; publishing this repository does not make those source snapshots publicly accessible or the checks independently reproducible.

## Document Validation

The [documentation workflow](.github/workflows/docs.yml) runs on pull requests, pushes, and manual dispatches.
Run the same checks locally with Python 3.10 or later:

```sh
python3 -m venv .venv
.venv/bin/python -m pip install -r scripts/requirements.txt
.venv/bin/python -B -m unittest discover -s scripts -p 'test_*.py' -v
.venv/bin/python -B scripts/check_docs.py
```

The [validator](scripts/check_docs.py) checks proposal metadata, shared numbering, required section presence and order, dependency existence and cycles, dependency statuses, and index rows against [OIP-1](OIPs/oip-1.md).
It also checks relative Markdown links, heading anchors, and labels for known internal implementation sources in tracked and non-ignored new documents.
Unnumbered submissions must receive their assigned number and index entry before this merge check passes; templates are excluded from proposal metadata checks.
External URLs are not fetched, and the known internal repository list in the validator must be updated when source visibility changes.
Raw HTML links and anchors, technical correctness, review periods, and runtime conformance evidence require separate review.

## Proposals

OIPs and [ORCs](ORCs/README.md#proposals) share a single proposal number sequence.

| Number | Title | Type | Category | Status |
| --- | --- | --- | --- | --- |
| [OIP-1](OIPs/oip-1.md) | OIP Purpose and Guidelines | Meta | — | Living |
| [OIP-2](OIPs/oip-2.md) | Fee-Delegated Dynamic Fee Transactions | Standards Track | Core | Final |
| [OIP-3](OIPs/oip-3.md) | Native Coin Transfer Logs | Standards Track | Core | Final |
| [OIP-4](OIPs/oip-4.md) | Istanbul Chains Without the Merge Transition | Standards Track | Core | Final |
| [OIP-5](OIPs/oip-5.md) | Istanbul Block Format | Standards Track | Core | Final |
| [OIP-6](OIPs/oip-6.md) | Istanbul QBFT Consensus | Standards Track | Core | Final |
| [OIP-7](OIPs/oip-7.md) | Istanbul Consensus Protocol | Standards Track | Networking | Final |
| [OIP-8](OIPs/oip-8.md) | Validator Random Reveal and PREVRANDAO | Standards Track | Core | Final |
| [OIP-9](OIPs/oip-9.md) | Base Fee and Block Gas Limit Rules | Standards Track | Core | Final |
| [OIP-10](OIPs/oip-10.md) | Blob Execution and Availability in Istanbul | Standards Track | Core | Final |
| [OIP-11](OIPs/oip-11.md) | Istanbul Execution Fee Collection | Standards Track | Core | Final |
| [OIP-12](OIPs/oip-12.md) | eth Wire Protocol Profile | Standards Track | Networking | Final |
| [OIP-13](OIPs/oip-13.md) | Fee Delegation JSON-RPC Extensions | Standards Track | Interface | Final |
| [OIP-14](OIPs/oip-14.md) | ONEchain RPC Compatibility Profile | Standards Track | Interface | Final |
| [OIP-15](OIPs/oip-15.md) | Checkpoint Merkle Proof RPC | Standards Track | Interface | Final |
| [OIP-16](OIPs/oip-16.md) | Gas Abstraction Sponsorship Service | Standards Track | Interface | Final |
| [OIP-17](OIPs/oip-17.md) | Adventure Hardfork | Meta | — | Final |
| [OIP-18](OIPs/oip-18.md) | ONEchain Network Parameters and Genesis | Informational | — | Final |
| [OIP-19](OIPs/oip-19.md) | Deterministic Istanbul System Transactions | Standards Track | Core | Final |
| [OIP-21](OIPs/oip-21.md) | System Contract Upgrades at Fork Boundaries | Standards Track | Core | Final |
| [OIP-22](OIPs/oip-22.md) | Stake-Based Validator Council Selection | Standards Track | Core | Final |
| [OIP-23](OIPs/oip-23.md) | BLS Istanbul Consensus and Header Extensions | Standards Track | Core | Draft |
| [OIP-24](OIPs/oip-24.md) | PoSA Random Reveal | Standards Track | Core | Draft |
| [OIP-25](OIPs/oip-25.md) | PoSA Fee Routing and Reward Distribution | Standards Track | Core | Final |
| [OIP-26](OIPs/oip-26.md) | Offline Validator Penalties and Mitigation | Standards Track | Core | Draft |
| [OIP-27](OIPs/oip-27.md) | BLS Signature Verification Precompile | Standards Track | Core | Final |
| [OIP-28](OIPs/oip-28.md) | Validator Peer Admission | Standards Track | Networking | Draft |
| [OIP-29](OIPs/oip-29.md) | EOA Code Delegation Transactions | Standards Track | Core | Draft |
| [OIP-30](OIPs/oip-30.md) | Calldata Gas Floor | Standards Track | Core | Draft |
| [OIP-31](OIPs/oip-31.md) | Historical Block Hash Storage | Standards Track | Core | Final |
| [OIP-32](OIPs/oip-32.md) | Blob Upgrade Compatibility for Istanbul | Standards Track | Core | Final |
| [OIP-33](OIPs/oip-33.md) | Beacon Interface Adaptations for Istanbul | Standards Track | Core | Final |
| [OIP-34](OIPs/oip-34.md) | Breakpoint Hardfork | Meta | — | Draft |
| [OIP-35](OIPs/oip-35.md) | Istanbul Digest V2 | Standards Track | Core | Draft |
| [OIP-36](OIPs/oip-36.md) | Optional System Call Omission Check | Standards Track | Core | Draft |
| [OIP-37](OIPs/oip-37.md) | BreakpointBravo Hardfork | Meta | — | Draft |
| [OIP-38](OIPs/oip-38.md) | Transaction Gas Limit Cap | Standards Track | Core | Draft |
| [OIP-39](OIPs/oip-39.md) | Osaka Execution Profile | Meta | — | Draft |
| [OIP-53](OIPs/oip-53.md) | Parent Commit Certificates for Istanbul | Standards Track | Core | Draft |
| [OIP-54](OIPs/oip-54.md) | Checkpoint Merkle Proofs Bound to Block Numbers | Standards Track | Interface | Final |
| [OIP-55](OIPs/oip-55.md) | Validator Registration and Key Authorization | Standards Track | Core | Draft |
| [OIP-56](OIPs/oip-56.md) | Validator Lifecycle and Maintenance | Standards Track | Core | Draft |
| [OIP-57](OIPs/oip-57.md) | Delegation Pool Staking and Reward Accounting | Standards Track | Core | Draft |
| [OIP-58](OIPs/oip-58.md) | Istanbul Validator Suspension RPC | Standards Track | Interface | Draft |
| [OIP-59](OIPs/oip-59.md) | Browser Transaction Submission over WebTransport | Standards Track | Networking | Draft |

## License

Repository contributions are made available under [CC0 1.0 Universal](LICENSE.md).
