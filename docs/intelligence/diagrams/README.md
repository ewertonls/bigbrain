# Architecture diagrams

Open an SVG to inspect the rendered diagram. Mermaid and Graphviz DOT are editable representations of the same decisions. Each SVG was rendered from the adjacent DOT source.

| Diagram | What it explains | Files |
| --- | --- | --- |
| Conceptual layers | Memory, experience, knowledge and intelligence share one local engine. | [Mermaid](01-conceptual-layers.mmd) · [DOT](01-conceptual-layers.dot) · [SVG](01-conceptual-layers.svg) |
| Learning cycle | A briefing follows declared intent. Scoped review qualifies revision 1. Record actual application and independently assessed usefulness. | [Mermaid](02-learning-cycle.mmd) · [DOT](02-learning-cycle.dot) · [SVG](02-learning-cycle.svg) |
| Experience transfer | The origin qualifies a local revision, then explicitly reviews the public projection. The target owns its application and outcomes. | [Mermaid](03-experience-transfer.mmd) · [DOT](03-experience-transfer.dot) · [SVG](03-experience-transfer.svg) |
| Runtime boundaries | CLI and host adapters call the daemon. The connected agent performs synthesis outside the store transaction. | [Mermaid](04-runtime-boundaries.mmd) · [DOT](04-runtime-boundaries.dot) · [SVG](04-runtime-boundaries.svg) |
| Knowledge lifecycle | Keep source evidence, review candidates and advance revisions monotonically. A counterexample prompts review. Eligibility uses current support. | [Mermaid](05-knowledge-lifecycle.mmd) · [DOT](05-knowledge-lifecycle.dot) · [SVG](05-knowledge-lifecycle.svg) |
| Applicability and recall | Apply visible conflict, qualification, freshness and three-valued context gates. Refill within the inspection cap and expose incomplete coverage. Rank and render up to five items in 8,192 UTF-8 bytes. | [Mermaid](06-applicability-and-recall.mmd) · [DOT](06-applicability-and-recall.dot) · [SVG](06-applicability-and-recall.svg) |
| Delivery phases | Read the capability dependencies across phases 08–11. The exact task DAG is in Kadai. Failed milestone checks stay open until corrected and rerun. Deferred inference, MCP parity and leased jobs are outside the required release closure. | [Mermaid](07-delivery-phases.mmd) · [DOT](07-delivery-phases.dot) · [SVG](07-delivery-phases.svg) |

Keep both source formats in sync when a decision changes. To regenerate an SVG with Graphviz, run this from this directory, substituting the relevant basename.

```sh
dot -Tsvg 07-delivery-phases.dot -o 07-delivery-phases.svg
```

[Target architecture](../architecture/TARGET-ARCHITECTURE.md) · [Retrieval policy and output budgets](../implementation/RETRIEVAL-AND-APPLICABILITY.md) · [Milestones and native dependencies](../README.md#execution-order)
