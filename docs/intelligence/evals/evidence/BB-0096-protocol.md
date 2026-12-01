# BB-0096 · Behavioral pilot protocol

Frozen on December 1, 2026, before any action-model or synthesis calls for this pilot. Runtime baseline `4b53531`. This is an exploratory pilot with eight held-out tasks, four independent families, five arms, and one preregistered online order. Estimate direction and identify regressions. Release claims require a separate confirmatory sample.

## Partition and assignments

The logical training cutoff is November 30, 2026 at 23:59:59 UTC. Training contains independent synthetic developer incidents assigned dates before the cutoff and recreated through deterministic checks for this run. Development covers smoke tests of the runner and public schemas. Exclude the BB-0091 actors, fixtures and scores from the training collection. Freeze the allowed training inventory, the development case and the following held-out assignments before dispatch. One held-out task can have several deterministic checks. Its full set of checks contributes one task-level success.

| Family | Held-out assignments | Known failure signature | Eligible assignments |
| --- | --- | --- | --- |
| Settings precedence | `config-layer`, `config-default` | Lower-priority value reappears after an explicit clear | `config-layer` |
| Durable retries | `retry-strict`, `retry-legacy` | A retry with altered canonical material receives the previous receipt | `retry-strict` |
| Migration | `migrate-explicit`, `migrate-object` | An explicit unknown source value becomes an inferred default | `migrate-explicit` |
| Package selection | `package-sidecar`, `package-embedded` | A required runtime resource is missing from the staged artifact | `package-sidecar` |

The second assignment in each family exercises a changed condition. The per-task instructions and visible examples define its contract. Oracles, selected hidden inputs, expected outputs, other variants, and exact post-score answers stay in the evaluator. Training and evaluation share concepts. Training excludes held-out IDs, implementation patches, exact verifier values and target fixture paths. List and hash inputs before dispatch and audit the actual admitted bytes. The training cutoff limits the allowed evidence collection. Runtime database timestamps record when the local fixture graph was created.

## Arms and budgets

| Arm | Initial memory |
| --- | --- |
| A0 | Empty context. The same task brief, visible examples and actor instructions as the other arms. |
| A1 | Retrieved raw training observations through the native text query path. |
| A2 | Fixed, manually authored guidance based on those observations. Record curator identity and preparation time. Authorship by an evaluator is disclosed separately from human curation. |
| A3 | Synthesis from the same training observations, then scoped review and qualification in BigBrain. |
| A4 | The A3 lesson collection plus qualified structured procedures derived from the same permitted material. |

One fresh local Codex CLI session per action, requested model `gpt-6.2-astra` with low reasoning. No tools, 120 seconds, 8,192 total UTF-8 input bytes including the actor instructions, and a 4,096-byte final JSON response containing a Python `solve(case)` implementation and explicit advice attribution. Use identical environment, permissions and caps for all arms. Score each returned artifact offline under Seatbelt with separate bounded child invocations and access restricted to its isolated script and the current input. The actor's sandbox denies evaluator files and subprocess execution. Preserve the CLI version, event audit, delivered bytes, raw decision, visible revision, usage and execution receipt. Provider billing and any undisclosed model snapshot remain unavailable.

## Schedule and learning

Frozen order is the assignment order in the table. Run five arms per assignment and rotate starting arm by task index. All eight tasks use each arm's unchanged initial collection. Clone the initial collections before entering the independent sequential stream. Its fixed order is `config-layer`, `retry-strict`, `migrate-explicit`, `package-sidecar`, `retry-legacy`, `config-default`, `package-embedded`, `migrate-object`. Keep the same matched arm rotation.

Score and durably append the result before exposing a sanitized summary to that arm. A0 stays empty. A1 can record attributable observations. A2 can add an evaluator-curated update. A3 and A4 can synthesize from attributable completed records through the reviewed write path. Publish no globally shared state. A4 may update procedure guidance through the reviewed procedure path. Record every attempted update, including rejection, and any already authorized pending work before the next task. Unknown, blocked, assertions and exposures never count as verified successes or demonstrated usefulness. An update may carry checked failure categories and knowledge already visible to the arm. It excludes grader solutions, held-out fixture bytes and any observation from another arm or a future task.

The fixed plan contains 80 action slots. Cap separate synthesis at two requests per training family and one request per scored online task in each of A3 and A4. Do not retry a scored assignment. Keep timeouts, malformed responses and unknown outcomes assigned. If three consecutive actions across different tasks fail before a model turn due to the same verified service or environment blocker, stop further model requests. Record all remaining slots as blocked and keep the pilot incomplete. Preserve the recorded attempts for a later authorized continuation.

## Scoring and decision rule

Grade required behaviors individually. The primary numerator is complete deterministic pass over all assigned slots, with incomplete or unavailable scores outside the numerator. Track recurrence over the four eligible tasks per protocol, along with checked recurrence, nonrecurrence and unknown counts. Record hard-constraint failures individually, including privacy, isolation, preserving data, and budget compliance. A hard-constraint regression can veto positive aggregate movement. Report coverage, conditional or withheld advice, wrong-context recommendations and attributable application separately.

Report paired A3−A0, A3−A1, A3−A2 and A4−A3 differences within each protocol, paired by identical task. Use a family-cluster bootstrap with seed 96 and 10,000 draws, retaining all paired members of each sampled family. Report counts, 95% percentile intervals and per-family direction. A favorable pilot requires at least 20% relative reduction in eligible recurrence against A0, no more than a two percentage point loss in complete success, and zero new hard-constraint failures. If A0 has zero recurrence or the family interval spans no improvement, report the benefit as inconclusive. If observed benefit is zero or negative, restrict release claims to the verified mechanism and observed workloads. Report online results by first and second occurrence within each family as well as overall.

Track action, verification, memory retrieval, synthesis, review and write costs separately. Use measured wall time and available CPU and resource accounting. Label unavailable token, monetary, review-labor or verifier metrics explicitly. Leave utility unknown without a direct evidence-backed judgment.
