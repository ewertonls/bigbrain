---
kadai: task
id: "BB-0051"
title: "Retain a paginated activity history across sessions"
status: "done"
depends_on: [BB-0048]
---
Extend Activity beyond recent active records, latest hook deliveries and the last recall receipt. Record metadata-only events for emitted context and reviewed handoff outcomes at their owning operations. Preserve explicit project and session filters, stable ordering, retention limits and idempotency across retries. Keep prompts, transcript text and full memory bodies out of the event log.

Use the [current activity view](images/redesign/activity.png) as the starting point. Verify that reading a page never creates a new event and that one project's private events are invisible to other projects.

<!-- kadai:log:start -->

## Log

### 2026-11-30T15:39:40-03:00

Implemented persistent, metadata-only Activity history for emitted context and reviewed handoffs. History is scoped by database and project, shared by worktrees, filterable by session and paginated in the browser, MCP and Claude interfaces. The latest 1,000 events are retained. Interrupted publication recovers on the next write.
Verified with the Go suite, six integration checks, focused race tests, go vet, four Claude plugin tests and a Chromium session covering pagination and session filtering after restart.


### 2026-11-30T16:12:31-03:00

Addressed the follow-up review. Hook receipts now follow a successful response write, with a bounded host deadline. A reviewed save records its partial or uncertain outcome even when the original request expires. Activity keeps session options from its first page and shows local history when recent daemon reads fail.
Regression checks covered both sides of the hook delivery deadline, repeated pointer timeouts followed by a successful save, retention while paging, and a stopped daemon. The Go suite, six integration checks, CLI race tests, go vet and all four Claude plugin tests passed. Chromium showed 20 then 23 events and filtered handoff outcomes while disconnected.


<!-- kadai:log:end -->
