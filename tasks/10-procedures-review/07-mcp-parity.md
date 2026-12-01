---
kadai: task
id: "BB-0094"
title: "Expose negotiated learning operations through optional MCP"
status: "blocked"
parent: BB-0063
depends_on: [BB-0077, BB-0080, BB-0072, BB-0090, BB-0032]
---
MCP clients should get the same guarantees as CLI callers without making MCP the required interface. Add supported new operations to MCP with shared domain validation and capability reporting.

Package INT-029 · F01, F03, F04, F08 · optional track.

## Implementation boundary

MCP derives schema/validation from Go request types, rejects unknown fields and calls the daemon. The Explorer panel is a distinct app-only interface.

[internal/mcp/server.go](../../internal/mcp/server.go) · [internal/mcp/server_test.go](../../internal/mcp/server_test.go) · [internal/daemon/server.go](../../internal/daemon/server.go) · [tests/acceptance/integration.go](../../tests/acceptance/integration.go)

Deferred until a consumer needs protocol parity beyond the CLI and existing panel. Register only operations advertised by the daemon, including only implemented skill-export behavior. Preserve the explicit project/global defaults.

Outside this slice — an independent MCP learning implementation.

## Prerequisites

- BB-0077 · Record exact-revision applications and their assessed usefulness.
- BB-0080 · Render bounded advice and actionable reasons to abstain.
- BB-0072 · Publish exactly the reviewed public fields of one revision.
- BB-0090 · Export a deterministic Markdown skill draft from a reviewed procedure.
- BB-0032 · Provide an optional MCP adapter.

## Acceptance criteria

- CLI and MCP agree on selected revisions, scopes and domain failures.
- MCP cannot bypass qualification, expected-revision or publication checks.
- CLI-only installation remains sufficient for the core loop.
- In the same-topic guidance fixture, only the qualified, current, compatible revision with all required facts can be recommended. Exercise an unreviewed candidate, a dispute, a superseded revision, incompatible context and a missing prerequisite. Preserve conditional or withheld status through this surface.

## Verification

Call the same scoped operation from CLI and MCP and compare revisions, stable errors and receipt identities. Check old daemon, hidden references, stale review and ineligible advice. Run the entire explicit path with MCP absent.

Existing checks to extend · [server_test.go](../../internal/mcp/server_test.go) · [integration.go](../../tests/acceptance/integration.go).

[Design scenarios E03, E10, E12, E20](../../docs/intelligence/evals/SCENARIOS.json). [Agent workflow](../../docs/intelligence/implementation/INTEGRATION-AND-UX.md#3-agent-workflow-and-lifecycle) · [Capability handshake and migration](../../docs/intelligence/implementation/MIGRATION-AND-COMPATIBILITY.md#2-capability-handshake-before-new-operations) · [Feature contracts](../../docs/intelligence/product/FEATURES.md).
