---
kadai: task
id: "BB-0070"
title: "Evaluate bounded task conditions with three-valued logic"
status: "done"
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

<!-- kadai:log:start -->

## Log

### 2026-11-30T22:09:37-03:00

Using golang.org/x/mod/semver v0.34.0 (already selected transitively), with a wire check requiring all three numeric components and the SemVer 2.0.0 spelling. Raw context retains malformed textual version observations for an unknown evaluation. The AST validates the combined tree/exclusions before evaluating any branch. Pending boundary fixtures and three-valued truth table.

### 2026-11-30T22:10:26-03:00

First matrix run exposed invalid test inputs: several cases supplied nil exclusions, so tests rejected the missing array before exercising the intended branch. Using explicit [] in valid and negative-control fixtures; reserving nil for the missing-array rejection. Recheck all bounded and SemVer cases after the test correction.

### 2026-11-30T22:10:54-03:00

Verified pure evaluation via the strict wire decoder with the relocation proposal and target-task design fixtures. Matched dynamic Linux, excluded macOS/static, and reported missing OS/linkage/version. Covered all/any/not, unknown/false, decisive exclusions, empty exclusions, malformed/duplicate keys, combined 64/65 predicates, 8/9 levels, SemVer precedence and malformed observations. Go 1.27.4 macOS arm64: go test -race -count=3 ./internal/protocol, go mod verify, and make test passed. Retrieval integration consumes this pure evaluator in BB-0078.

<!-- kadai:log:end -->
