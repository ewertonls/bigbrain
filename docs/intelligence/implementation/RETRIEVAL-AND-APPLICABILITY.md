# Task-aware retrieval and applicability

## Contract

The proposed advice operation takes a declared task, selected project, optional global inclusion, a bounded context object and a byte budget. It returns qualified guidance, conditional checks, conflicts and coverage gaps. It performs no learning write and does not count as successful application.

The provisional name `bigbrain advise` is illustrative. Prefer the actual source's command style after the API-design task. Do not claim the command exists today. Keep ordinary `query`, `context` and handoff behavior compatible.

[Selection and abstention diagram](../diagrams/06-applicability-and-recall.svg)

## Processing order

1. **Resolve visibility.** Use the same project/global resolution as the current CLI and daemon. Reject malformed or ambiguous explicit scopes before retrieval.
2. **Normalize task input.** Preserve the original goal and an adapter-origin label. Accept only documented context keys and typed values. Bound lengths and predicate complexity.
3. **Collect candidates with bounded refill.** Use existing lexical/vector/graph retrieval and apply scope, lifecycle, current-revision and qualification filters within candidate selection where supported. Fetch bounded ordered batches. After dynamic gates reject items, refill until the requested useful selection is available, the source is exhausted or the explicit inspection budget is reached. An ineligible high-ranked prefix must not consume every advice slot. Record model fallback; do not scan or synthesize all memories on this request.
4. **Apply hard gates and visible conflict expansion.** Enforce scope, record lifecycle, qualified knowledge lifecycle, current revision, evidence status, required prerequisites and excluded contexts. Follow known visible reconciliation links across logical knowledge IDs before accepting either side, even if the counterpart was absent from the initial retrieval. Bound this expansion; withhold an affected recommendation if its relevant visible conflict set cannot be resolved within the limit.
5. **Handle uncertainty.** Place missing-prerequisite or disputed items in an explicitly conditional section or withhold them with a reason. They must not compete as verified recommendations. Report candidate-budget exhaustion separately from an exhausted search with no eligible matches.
6. **Select useful diversity.** Preserve relevant hazards, procedural guidance and necessary constraints without repeating equivalent content. Group alternate versions by logical knowledge identity and visible conflicts by their recorded relationship. A known conflict can connect distinct identities.
7. **Render a bounded briefing.** Serialize UTF-8, then count exact bytes. Preserve the constraint and provenance of every included item. Explain omitted categories and provide drill-down IDs only when visible.
8. **Return a read receipt descriptor.** Include selected knowledge IDs/revisions and context fingerprint in the response. Persist an exposure only through a separately authorized application event, so read-only semantics remain intact.

## Applicability rules

Conditions should describe why the lesson transfers, not simply repeat keywords from the task. A matching embedding finds candidates; it does not establish applicability.

Example:

```json
{
  "all": [
    {"field": "language", "op": "eq", "value": "go"},
    {"field": "build.linkage", "op": "eq", "value": "dynamic-native"}
  ]
}
```

This condition supports a general relocation-test recommendation. A concrete macOS loader command additionally requires `target.os == macos` and any relevant architecture/toolchain constraints. In a Linux task, the generic principle may still apply while the platform-specific procedure does not.

| Required predicate | Exclusion predicate | Advice behavior |
| --- | --- | --- |
| Match | Mismatch | Eligible if all other gates pass |
| Match | Match | Excluded |
| Mismatch | Any value | Excluded |
| Unknown | Match | Excluded; a definite exclusion wins |
| Unknown | Mismatch | Conditional prerequisite check only |
| Match | Unknown | Conditional warning; no ready-to-apply procedure |
| Unknown | Unknown | Insufficient context; ask the adapter for specific missing facts |

`all`: any mismatch is mismatch, otherwise any unknown is unknown. `any`: any match is match, otherwise any unknown is unknown. `not`: invert match/mismatch and preserve unknown. An empty condition must mean explicitly unqualified, not unrestricted universal advice. Use an explicit reviewed `universal_within_scope` flag only if that behavior is truly needed and justified.

The first predicate set uses `eq`, `in` and only explicitly supported version operators. Defer `exists`: a missing input key means unknown rather than evidence of absence. If the adapter actually checked for a dependency, it can provide a documented boolean such as `native_library.available: false`, which a condition matches through `eq: false`. Record the source of that observation. Missing, false and an unparseable value must remain distinguishable.

Version comparisons require a known version scheme. Do not compare arbitrary version strings lexicographically. If a version cannot be parsed under the selected scheme, return unknown. Keep the first predicate set small; add version ranges only when a fixture demonstrates the need.

Combine `excluded_when` entries with three-valued `any`: any definite match blocks selection; otherwise an unknown keeps the exclusion result unknown. An explicitly empty list evaluates to mismatch because no exclusions were recorded; it is not a promise that no real-world exception exists. A missing or malformed required applicability condition never becomes an automatic match. The schema task must keep those two cases distinguishable.

## Ranking policy for the first slice

Preserve current hybrid relevance for candidate ordering. Use explicit category slots for a high-relevance applicable warning, lesson/procedure and unresolved constraint. Within a category, use deterministic relevance order with stable ID/revision ties. Do not allow a high access count to defeat a context mismatch or a lifecycle exclusion.

Keep source support and application usefulness visible as explanations before using them to alter ranking. Once enough evaluations exist, test a separate usefulness tie-breaker. Compare it with the simple ranker on held-out tasks and check whether popular but wrong lessons become overrepresented.

Do not retrieve a candidate's private source to score a global item in another project. An independent global revision uses its public review and approved public evidence for eligibility. Origin-private invalidation, deletion and review notices must not influence another project's selection, ranking, counts, reasons or fingerprints. Ranking must obey the same visibility rule as the displayed explanation. Only a separate authorized public update changes that published state.

## Briefing format

Suggested sections:

1. **Applicable guidance:** up to a few concise recommendations, each with revision, applicability and verification step.
2. **Known hazards:** qualified failure paths relevant to the task.
3. **Conditional checks:** missing context or stale support that needs a check.
4. **Conflicts and omissions:** unresolved disputes or important content excluded by limits.

A concise plain-text rendering and structured JSON should describe the same selection. The recipient can request full history for a visible ID. The engine should never need to generate a prose answer to provide this packet.

## Byte-budget behavior

Reuse the current defaults as initial proposed advice caps: total rendered content at most 8,192 UTF-8 bytes, at most five included items, text at most 1,200 bytes/item and source excerpt at most 350 bytes/item. These are ceilings, not an obligation to fill the packet. Metadata and section overhead count toward the total.

Truncate only on Unicode character boundaries. Prefer whole items. Never cut a sentence after “do not” or remove a condition while retaining its recommended action. If an indivisible recommendation with its constraints cannot fit, omit that recommendation and return an omission reason. A conflict pair is one selection unit; do not include one side while silently dropping the other.

If the minimum rendered briefing skeleton itself exceeds its requested content budget, return a stable budget-too-small error with the minimum bytes needed for that representation. Treat caps for rendered context separately from ordinary full JSON diagnostic responses; define which representation each endpoint caps. The packaged example makes the advice content budget explicit and does not claim its pretty-printed JSON envelope is within that limit.

## Trigger behavior

Use a task-start skill invocation once the user's goal is understood. Refresh only when a relevant assumption changes, a materially new subtask begins or the agent reports an unexpected failure. Avoid injecting the same briefing after every tool call.

Record a task-context fingerprint and last shown knowledge revisions in adapter state to avoid repeated prompts. Derive it only from the explicit context and visible material selection inputs; exclude usage counters, cache state and inaccessible records. Do not store a “last shown” update as evidence of success. Existing short hook deadlines remain; optional advice can be retried explicitly after a timeout.

## Coverage gaps

Suggested stable reasons: `NO_APPLICABLE_KNOWLEDGE`, `CONTEXT_MISSING`, `EVIDENCE_STALE`, `CONFLICT_UNRESOLVED`, `LEGACY_UNQUALIFIED`, `TRANSFER_UNTESTED`, `BUDGET_EXCLUDED`, `CANDIDATE_BUDGET_EXHAUSTED` and `RETRIEVAL_FALLBACK`.

Use `NO_APPLICABLE_KNOWLEDGE` for no eligible match within the selected, completed search, not as a claim that the whole database or world has no useful knowledge. If candidate inspection or visible conflict expansion reaches its cap, include `CANDIDATE_BUDGET_EXHAUSTED` and a bounded-search status instead. Report only visible counts and limits; hidden candidates must not change the returned diagnostic count.

Names are proposals and should be reconciled with existing protocol conventions. Return only information allowed in the selected scope. A gap means the system cannot currently justify a recommendation; it does not mean the real world has no solution.

## Native condition evaluation (BB-0070)

The protocol validates the required condition and all exclusions together. Each root starts at depth one. The combined limit is 64 predicates, with eight levels, 16 children per group, 16 exclusion roots and 32 distinct values per membership predicate. A context can contain up to 32 facts from the wire contract. `native_library.available` is boolean. The other admitted keys take strings of at most 256 UTF-8 bytes.

Version ordering uses `golang.org/x/mod/semver` v0.34.0 with a complete, unprefixed SemVer 2.0.0 wire value such as `2.10.0-rc.1+build.2`. Malformed predicate versions fail admission. Missing or unparseable observed versions produce an unknown result. The result identifies the facts needed to resolve an outstanding condition. A definite mismatch or exclusion resolves applicability even when another branch has missing facts.

[Wire field registry](../contracts/learning-wire-v1.md) · [Evaluator](../../../internal/protocol/learning_condition.go)

## Native selection (BB-0078)

Use `bigbrain advise --project ID --task FILE` for a read-only task briefing. The task file explicitly chooses global inclusion. The reader evaluates scoped, current qualified heads in batches of 16 with a 128-head inspection limit. It considers statement terms, optional embedding similarity and a match in the first eight visible local supporting sources. It inspects up to 16 relevant visible reconciliation pairs per revision. A conflict or an incomplete conflict expansion withholds the affected item even when its counterpart falls outside the retrieval page.

The response marks missing conditions, incompatible targets, stale evidence and unresolved conflicts. A search that reaches its inspection limit reports `CANDIDATE_BUDGET_EXHAUSTED`. A completed search with no recommendations reports `NO_APPLICABLE_KNOWLEDGE`. The context fingerprint binds the declared task, typed facts and origins to the selected visible revisions and their dispositions. The same selection retains its fingerprint when an embedding model becomes unavailable or an unused rendering budget changes.

## Reading the bounded CLI briefing (BB-0080)

The JSON result's `content` is the exact plain CLI output. `content_bytes` counts its UTF-8 bytes, including separators, quoted fields, reasons and checks. The packet includes at most five items in 8,192 bytes. The statement and verification steps together may use 1,200 bytes per recommendation. A longer action is omitted intact. An approved source longer than 350 bytes has a Unicode-safe excerpt ending in an ellipsis. Read the exact revision for the full citation. Conditions and exclusions must fit in full.

A withheld conflict lists the visible review ID and both claim IDs together. Conditional or withheld items show the next check. Their action and recipe are suppressed. A caller can inspect a visible review with `history` or a family with `knowledge read`. The renderer reserves room for reason codes and counts only omitted, visible items from the inspected set in `omitted_items`. An omitted conflict retains both `BUDGET_EXCLUDED` and `CONFLICT_UNRESOLVED`.

`coverage_state` is `INCOMPLETE` on candidate or conflict inspection exhaustion, `NO_APPLICABLE` after a completed search without an eligible recommendation, and `MATCHED` when the selector found eligible guidance. An eligible item can still exceed the rendering limit. The smallest empty briefing is the 12 bytes of “No guidance.” Additional required diagnostics can raise this minimum. `BUDGET_TOO_SMALL` reports the required size. Previewing either representation preserves application counts, prior context emission and activity receipts.
