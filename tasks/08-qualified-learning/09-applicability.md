---
kadai: task
id: "BB-0070"
title: "Evaluate bounded task conditions with three-valued logic"
status: "todo"
parent: BB-0061
depends_on: [BB-0067]
---
Semantic similarity cannot establish that an old solution applies to the current environment. Implement the agreed condition AST with match/mismatch/unknown and complexity limits.

Package INT-010 · F02, F03, F09 · core track.

## Implementation boundary

Validation already uses byte bounds and scope checks, but proposal and review applicability are plain strings. A pure typed evaluator can be tested independently of schema installation.

[internal/protocol/protocol.go](../../internal/protocol/protocol.go) · [internal/protocol/consolidation.go](../../internal/protocol/consolidation.go) · [internal/protocol/reconciliation.go](../../internal/protocol/reconciliation.go)

Start with documented typed keys and eq/in. Admit version operators only for a named parser and test vectors. Reject unknown operations and malformed trees. Preserve unknown through negation and default unqualified legacy text to conditional or absent advice.

Outside this slice — arbitrary expression execution, a generic rules platform.

## Prerequisites

- BB-0067 · Prove the storage and wire contracts for the first learning loop.

## Acceptance criteria

- Negation preserves unknown and a definitely matching exclusion wins.
- Missing OS/linkage/version does not become a wildcard match.
- Malformed, excessive-depth or unsupported predicates fail without code execution.

## Verification

Table-test all/any/not, empty exclusions, missing versus observed false, invalid versions, unknown exclusion, and definite exclusion plus unknown prerequisite. Exercise max depth, total predicate count and a same-word/different-platform case from the fixture.

Existing checks to extend · [consolidation_test.go](../../internal/protocol/consolidation_test.go) · [reconciliation_test.go](../../internal/protocol/reconciliation_test.go).

[Design scenarios E04, E07, E16](../../docs/intelligence/evals/SCENARIOS.json). [Predicate semantics](../../docs/intelligence/implementation/RETRIEVAL-AND-APPLICABILITY.md#applicability-rules) · [Domain checks](../../docs/intelligence/contracts/README.md#semantic-checks-beyond-json-schema) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).

[Illustrative record schema](../../docs/intelligence/contracts/schemas/learning-contract.schema.json).
