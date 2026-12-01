# BigBrain persistent expertise

The product goals below guide the [F01–F09 feature contracts](FEATURES.md). The fictional cross-project example spans two milestones. Phase 08 proves the loop in one project; phase 09 demonstrates reviewed transfer and a narrowed successor revision. [Delivery sequence](../README.md#execution-order)

## Product decision

Build a local engine that turns verified development experience into reusable knowledge and task-specific guidance. The user-visible outcome is an agent that needs fewer repeated corrections and avoids previously established failure paths, across sessions, compatible agents and appropriately scoped projects.

The working positioning is **persistent expertise for AI agents**. “Persistent Intelligence Engine” is a useful category hypothesis. Neither phrase should imply that BigBrain trains the weights of the connected model, independently reasons without a model, or guarantees continual improvement.

The intended adaptation happens through external knowledge, selection of relevant experience and revised strategies in the agent's context. The underlying LLM can remain unchanged. When the model changes, knowledge can travel with the user; its effectiveness on the new model still requires evaluation.

## Preserve the eight-part product thesis

| Original point | Decision in this package | Main document |
| --- | --- | --- |
| 1. Differentiation | Demonstrate better subsequent decisions through outcome-aware learning | This document and [Comparative synthesis](../research/SYNTHESIS.md) |
| 2. Cognitive architecture | Four conceptual layers over one local store | [Target architecture](../architecture/TARGET-ARCHITECTURE.md) |
| 3. Learn the painful paths | Capture attempts, context, verification and qualified failure knowledge | [Learning lifecycle](../implementation/LEARNING-LOOP.md) |
| 4. Learning cycle | Observe, propose, validate, apply, measure and revise | [Learning lifecycle](../implementation/LEARNING-LOOP.md) |
| 5. Product capabilities | Nine capabilities with behavioral contracts and staged delivery | [Feature contracts](FEATURES.md) |
| 6. Research | Five separate primary-source analyses and a comparison | [Research bibliography](../research/SOURCES.md) |
| 7. Existing foundation | Extend the actual Go/LadybugDB source | [Original source audit](../architecture/CURRENT-BASELINE.md) |
| 8. Positioning | Portable, inspectable expertise with simple installation | This document and [Integration and UX](../implementation/INTEGRATION-AND-UX.md) |

## What the user should experience

In an early task, an agent discovers that a program with a native library launches on its build machine but fails after relocation. It records the target platform, failed approach, repair and a successful clean-environment check. BigBrain retains the original observations and a qualified lesson about relocation testing.

In a later, genuinely different project, the user asks another connected agent to package an application that uses a native library. The agent receives a short briefing before choosing a packaging strategy: inspect loader resolution on this target and test the copied package without the development environment. The guidance explicitly distinguishes the transferable principle from platform-specific commands. A macOS command is not silently replayed on Linux.

The second task produces an application receipt and an observed outcome. If the lesson was irrelevant or harmful, that result becomes visible and can narrow its applicability. If the second agent only saw the lesson and ignored it, there is no invented success signal.

This is a fictional demonstration scenario, not a claim about an incident observed in the user's private work.

## Differentiation that can survive a competitor update

Simple installation, graph storage, automatic capture, consolidation and cross-agent memory are valuable capabilities, but cannot by themselves establish a unique product category. The current ai-memory README already documents native installation and optional consolidation features. Hindsight, ExpeL, ACE, MemP and AWM overlap different parts of the learning idea. See [ai-memory at the inspected revision](https://github.com/akitaonrails/ai-memory/blob/10acfdf10f48b0e787ebb74f9fab0d04dc53624e/README.md) and the research notes.

The proposed advantage is the combination of:

1. **Useful experience at the moment of a decision.** The briefing answers which previous lessons apply, what checks matter and which assumptions remain unverified.
2. **Results, not retrieval popularity.** The system tracks whether guidance was applied and the resulting evidence. Seeing a lesson does not make it stronger.
3. **Inspectable limits.** Every recommendation has scope, applicability, evidence and a revision history.
4. **Low operational burden.** Keep the Go executable, embedded LadybugDB, local model support and agent integrations. No new required server stack.
5. **Portable ownership.** Knowledge belongs to the user's store. Agent-specific hooks adapt the same conceptual contract.

These are product hypotheses. Demonstrate them with paired tasks and correction counts before claiming superior intelligence.

## Target user and first release

The initial user is an individual developer running coding agents across projects. Optimize this workflow before adding teams, synchronization, social knowledge sharing or general-purpose personal-assistant memory.

The first release should deliver one complete vertical path: record an experience, produce a scoped lesson with evidence, provide it before a similar task, record what happened and inspect the history. The advanced features extend that path; they should not turn into nine separate engines.

Operational memory remains a useful supporting function. Existing handoffs, compacted-session recovery and queries must keep working while the new capabilities mature.

## Product promises and boundaries

| Promise | Honest interpretation |
| --- | --- |
| Learns from use | Updates external knowledge from attributable observations and outcomes |
| Knows recurring problems | Retrieves previously evidenced hazards when the current conditions match |
| Works across models | Carries explicit knowledge and procedures through documented adapters; does not transfer model weights |
| Local engine | Storage, validation and deterministic retrieval work locally; remote connected agents may still receive selected context |
| No mandatory Docker runtime | Installation bundles necessary native components; development packaging can still use containers |
| Gets better | A measured target on held-out tasks, with documented regressions and limitations |
| Personalization | Scoped explicit preferences and reviewable inferred defaults, subordinate to current instructions |

## Initial release demonstration

Show two independent agent sessions and a third context with a deliberate mismatch. In the matching session, display the lesson before execution and connect it to an outcome. In the mismatching session, show why the lesson was withheld or presented as uncertain. Include one counterexample that changes the lesson's next revision.

A successful demo should make the learning visible in less than a page of briefing. A graph explorer can explain the provenance after the user opens it; graph density is not the primary success metric.
