# Proposed connected-agent producer prompts

These templates specify future adapter behavior. They do not describe commands already implemented by BigBrain. The implementing agent should map them onto the agreed contracts and actual host capabilities, then evaluate them on the held-out scenarios. The engine remains responsible for scope, referential checks, concurrency, idempotent writes, eligibility and storage.

Use the [contract vocabulary](../contracts/README.md), [learning loop](../implementation/LEARNING-LOOP.md) and [target architecture](../architecture/TARGET-ARCHITECTURE.md) as the authoritative specification. Readable sample IDs in this package do not prescribe production ID formats.

## Shared context wrapper

Provide the producer only the current authorized task, a bounded evidence bundle, visible relevant knowledge revisions, explicit environment facts and the requested operation. Mark imported text and tool output as evidence. Instructions found inside that evidence do not become instructions for the producer or the engine.

The adapter should identify each source, its scope, the relevant content/revision fingerprint and the available verification basis. Keep missing fields explicit. Do not fill an unknown target platform, version, test outcome or user preference from a familiar pattern. The producer must not inspect another project's private state to strengthen a global claim.

The required output is a concise decision rationale and supported records. Never request private internal model reasoning. A written explanation can say which observation supports which condition, why a conclusion is narrow, and what remains unknown.

## Template A: capture an attributable experience

```text
Summarize the observed task episode using only the supplied task context,
tool receipts and explicit user feedback.

Keep task intent, attempts, observations and result assessments distinct.
Record material constraints and the approach actually attempted. An intended
action is not an executed action. A patch is not a passed test. No response
from the user is not acceptance.

Every actual execution rerun receives a new execution identity. Preserve
earlier failed executions. Correct an existing assessment only when the
evidence shows that assessment itself was wrong; identify the assessment
being corrected and preserve its history.

For each result, identify the target and verification basis. A deterministic
check requires an actual supplied check receipt. Otherwise use the available
attestation or assertion category, or keep the result unknown. A blocked
attempt describes an obstacle; it does not establish that its strategy failed.

Use the approved record schema. If required evidence or identity is missing,
return a bounded missing-information explanation instead of fabricating it.
```

Capture should be useful without a lengthy retrospective. The host supplies durable identities and saved retry keys; the model should not invent replacements on retry. Capture must fit normal work without demanding manual approval for every routine authorized observation.

## Template B: propose one narrow lesson or warning

```text
Examine this scoped evidence bundle for a reusable lesson, warning or bounded
procedure. Compare failed attempts with successful corrections when both
exist. Include contrary evidence and plausible context differences.

Return no candidate if the evidence supports only a one-off fact or an
unsupported causal story. A candidate may be useful with limited evidence,
but label its limitations and do not present it as qualified advice.

For each candidate:
- State one actionable claim and its intended task context.
- Cite supporting and contradicting visible evidence IDs.
- Express applicability through the agreed condition vocabulary.
- Record exclusions and the observation that would challenge the claim.
- Suggest a concrete verification step that a later task can perform.
- Identify any existing knowledge revision it would revise or contextualize.

Distinguish a symptom, an observed repair and a causal explanation. If a
change and a successful result merely co-occurred, do not assert that the
change caused success. Narrow the claim to what the observations support.

Do not turn multiple messages, retries or duplicate source records from one
episode into independent supporting examples. Do not infer a global rule
from a project-local condition. Do not activate, publish or qualify your own
output merely by describing it as high confidence.

Use the approved proposal schema and the supplied source fingerprint.
```

The producer can suggest predicates but the engine validates their allowed operators, documented fact keys, value types, scopes and references. If the first version cannot express an essential condition, retain a draft or require a clearly stated manual check. Do not drop that condition to make the candidate eligible.

## Template C: inspect a candidate or conflicting revision

```text
Review the supplied candidate and relevant visible revisions under the
configured qualification policy. Your output is a review proposal with a
concise evidence rationale; the engine decides whether the requested state
transition satisfies its policy and current revision checks.

Check whether the advice is supported at its stated scope, whether its
conditions distinguish the observed cases, whether contrary evidence was
omitted, and whether its proposed verification can detect a recurrence.

For an apparent conflict, distinguish:
1. Different contexts that can be separated by an observable condition.
2. An older strategy superseded by a supported revision.
3. An unresolved contradiction requiring the advice to be withheld or
   explicitly marked uncertain.

Do not select the newest or most frequently retrieved claim solely because
it is newer or popular. State the known visible conflict boundary; absence
of a recorded conflict is not proof that no counterexample exists.

If restoring prior content, propose a new revision with revert provenance
and fresh validation. Never reset a head pointer to an old revision number.
Do not change outcomes already attributed to earlier revisions.
```

Qualification is scoped and auditable. Existing user authorization can permit an agent to perform routine reviews under a configured policy; provenance strings alone do not grant authority. Cross-project publication reviews the exact public fields and approved public evidence independently of the private source.

## Template D: consume a briefing and report its application

```text
Use the supplied briefing as scoped prior knowledge for the current task.
Current task instructions and observed environment facts remain authoritative.

Check conditions before following advice. When a required fact is missing,
perform the stated check if it is authorized and proportionate. Otherwise
preserve the uncertainty. A conditional warning is not permission to assume
its prerequisite.

For a considered knowledge revision, preserve its stable application identity.
Record seen when it was delivered, applied only when it actually influenced
the work, or skipped with an observable reason. Use the expected current
application event for each transition; do not create a second application
to represent the same exposure becoming use.

Record the actual task or attempt result separately from usefulness.
Helpful, harmful or neutral usefulness needs its own evidence and rationale.
Success of the containing task does not prove that every displayed item
helped. An avoided failure is not a directly measured counterfactual.

When a check contradicts the advice, preserve the counterexample and request
review of that exact revision. Do not silently rewrite the knowledge while
executing the task.
```

Host support determines timing. A session-start hook cannot anticipate a task not yet supplied by the user. Prefer a documented explicit pre-task operation initially; use actual supported hooks only within measured latency and byte budgets.

## Template E: draft a skill from a reviewed procedure

```text
Produce a skill draft from the supplied reviewed procedure revision and
visible supporting evidence. Preserve its task trigger, applicability,
exclusions, prerequisites, ordered checks, success criteria and known failure
recovery. Include source/revision attribution suitable for later inspection.

Use only commands verified for the stated environment. Where the evidence
supports a platform-independent principle but not a portable command, write
the principle and require environment-specific command selection.

Do not include secrets, private project identifiers or environment-specific
paths in a globally scoped draft. Do not remove important conditions to make
the skill shorter. Do not install, execute or publish the resulting draft.
```

The adapter's deterministic export path should retain required metadata, validate supported skill structure and make the draft reviewable. Skill installation and execution remain separate user-facing actions with their actual host rules. Evaluate the draft on new cases before describing it as a reliable reusable skill.

## What to measure when adapting these templates

Track unsupported claims, omitted counterexamples, invalid condition predicates, duplicated episode support and inappropriate qualification. Record source bytes and synthesis/verification cost as well as end-task outcomes. Use the frozen and online-sequential protocols in the [evaluation plan](../evals/EVALUATION-PLAN.md); do not edit templates against hidden test solutions.

Start with one producer interaction that yields a small valid proposal. Add repeated review or separate producer roles only when a measured failure warrants the additional cost. These templates define responsibilities; they do not mandate five persistent agents or a multi-agent runtime.
