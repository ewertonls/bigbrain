package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func verifyExplorerPanel(c cli) {
	defer shutdown(c)
	check(os.Mkdir(c.dir, 0700))
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	auto := startMCPClient(ctx, c, "--explorer-workspace", ".")
	defer auto.Close()
	browse := func(scope string) *mcp.CallToolResult {
		r, err := auto.CallTool(ctx, &mcp.CallToolParams{Name: "explorer_browse", Arguments: map[string]any{"scope": scope}})
		check(err)
		return r
	}
	require(browse("global").IsError, "unconfigured workspace exposed global memories")
	learningTools := []string{"explorer_experiences", "explorer_experience", "explorer_evidence", "explorer_application", "explorer_revision", "explorer_briefing", "explorer_review_candidate", "explorer_publication_preview"}
	for _, name := range learningTools {
		result, err := auto.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: map[string]any{"scope": "project:A"}})
		check(err)
		require(result.IsError, "unbound workspace exposed %s", name)
	}
	global, err := auto.CallTool(ctx, &mcp.CallToolParams{Name: "explorer_model_status", Arguments: map[string]any{"scope": "global"}})
	check(err)
	payload, err := json.Marshal(global.Meta["bigbrain"])
	check(err)
	require(!global.IsError && strings.Contains(string(payload), `"active":null`), "unbound global model settings started a daemon: %s", payload)
	decode[json.RawMessage](c.run("project", "init", "A"))
	id := write(c, recordArgs("transport", "Use a local socket.", "docs/transport.md")...).ID
	result := browse("project:A")
	page, err := json.Marshal(result.Meta["bigbrain"])
	check(err)
	require(!result.IsError && strings.Contains(string(page), id), "automatic Explorer missed its newly configured project")
	c.env = []string{"BIGBRAIN_CODEX_STATE=" + c.db + "-state", "CODEX_THREAD_ID=panel-session"}
	decode[json.RawMessage](c.run("context", "--id", id))
	draft := decode[struct {
		ID       string
		Revision int
	}](c.invokeInput(strings.NewReader(`{"producer":"panel fixture","memory":{"type":"decision","text":"Approve this version.","source":"fixture/review"}}`), "--json", "handoff", "stage"))
	workspace := c.dir
	c.dir = filepath.Dir(workspace) // MCP can start in a plugin cache outside the project.
	session := startMCPClient(ctx, c, "--explorer-workspace", workspace)
	defer session.Close()
	list, err := session.ListTools(ctx, nil)
	check(err)
	require(len(list.Tools) == 19+len(learningTools), "panel registered unexpected tools: %v", list.Tools)
	var uri string
	for _, tool := range list.Tools {
		write := tool.Name == "explorer_model_edit" || tool.Name == "explorer_model_install" || tool.Name == "explorer_model_cancel" || tool.Name == "explorer_policy"
		require(tool.Annotations != nil && tool.Annotations.ReadOnlyHint != write, "unexpected write annotation for %s", tool.Name)
		if strings.HasPrefix(tool.Name, "explorer_model_") || tool.Name == "explorer_activity" || tool.Name == "explorer_policy" || slices.Contains(learningTools, tool.Name) {
			meta, err := json.Marshal(tool.Meta)
			check(err)
			require(strings.Contains(string(meta), `"visibility":["app"]`), "model tool exposed outside the app: %s", tool.Name)
		}
		if tool.Name == "explorer" {
			metadata, err := json.Marshal(tool.Meta)
			check(err)
			var advertised struct {
				UI struct {
					ResourceURI string `json:"resourceUri"`
				} `json:"ui"`
				OpenAI struct{ Entrypoints []struct{ Type string } } `json:"openai/ui"`
			}
			check(json.Unmarshal(metadata, &advertised))
			require(len(advertised.OpenAI.Entrypoints) == 1 && advertised.OpenAI.Entrypoints[0].Type == "thread", "missing conversation entrypoint")
			uri = advertised.UI.ResourceURI
		}
	}
	resource, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
	check(err)
	require(len(resource.Contents) == 1 && resource.Contents[0].MIMEType == "text/html;profile=mcp-app" && strings.Contains(resource.Contents[0].Text, "Knowledge network"), "missing bundled Explorer")
	for _, previous := range []string{"ui://bigbrain/explorer-v3.html", "ui://bigbrain/explorer-v2.html", "ui://bigbrain/card-v1.html"} {
		resource, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: previous})
		check(err)
		require(len(resource.Contents) == 1 && resource.Contents[0].URI == previous, "old conversation resource unavailable")
	}
	call := func(name string, input any) *mcp.CallToolResult {
		r, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: input})
		check(err)
		return r
	}
	require(!call("explorer", map[string]any{}).IsError, "desktop entrypoint rejected empty input")
	verifyExplorerSessionBinding(ctx, session)
	require(call("explorer_model_edit", map[string]any{"scope": "project:B", "action": "inherit"}).IsError, "allowed another project's model edit")
	require(!call("explorer_model_status", map[string]any{"scope": "project:A"}).IsError, "model status unavailable")
	q := protocol.QueryRequest{Scope: "project:A", ID: id, Limit: 1}
	got := call("explorer_query", q)
	payload, err = json.Marshal(got.Meta["bigbrain"])
	check(err)
	var data protocol.QueryResult
	check(json.Unmarshal(payload, &data))
	require(!got.IsError && len(data.Matches) == 1 && data.Matches[0].Source == "docs/transport.md", "missing source in panel")
	visible, err := json.Marshal(got.Content)
	check(err)
	require(got.StructuredContent == nil && !strings.Contains(string(visible), "docs/transport.md"), "panel leaked the source to model content")
	card := call("recall_card", map[string]any{"text": "socket"})
	raw, err := json.Marshal(card.Meta["bigbrain"])
	check(err)
	require(!card.IsError && strings.Contains(string(raw), "docs/transport.md") && strings.Contains(string(raw), `"preview":true`), "missing contextual recall preview: %s", raw)
	require(call("explorer_browse", map[string]any{"scope": "project:B"}).IsError, "browse allowed another project")
	local := c
	local.dir = workspace
	verifyExplorerLearning(local, call)
	for _, writable := range []bool{false, true} {
		flags := []string{"--explorer-workspace", workspace, "--explorer-session", "panel-session"}
		if writable {
			flags = append(flags, "--explorer-review")
		}
		pinned := startMCPClient(ctx, c, flags...)
		pcall := func(tool string, input any) *mcp.CallToolResult {
			r, err := pinned.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: input})
			check(err)
			return r
		}
		card := pcall("recall_card", map[string]any{})
		raw, err := json.Marshal(card.Meta["bigbrain"])
		check(err)
		require(!card.IsError && strings.Contains(string(raw), "docs/transport.md") && strings.Contains(string(raw), `"preview":false`), "missing session receipt")
		card = pcall("review_card", map[string]any{})
		raw, err = json.Marshal(card.Meta["bigbrain"])
		check(err)
		require(!card.IsError && strings.Contains(string(raw), draft.ID), "missing staged card")
		list, err := pinned.ListTools(ctx, nil)
		check(err)
		hasSave, hasReviews := false, false
		for _, tool := range list.Tools {
			if tool.Name == "explorer_review_batch" {
				hasReviews = true
				meta, _ := json.Marshal(tool.Meta)
				require(!tool.Annotations.ReadOnlyHint && strings.Contains(string(meta), `"visibility":["app"]`), "knowledge review writes exposed outside the panel")
			}
			if tool.Name == "explorer_save" {
				hasSave = true
				meta, _ := json.Marshal(tool.Meta)
				require(!tool.Annotations.ReadOnlyHint && strings.Contains(string(meta), `"visibility":["app"]`), "review writes exposed to model")
			}
		}
		require(hasSave == writable && hasReviews == writable, "review capability mismatch")
		if writable {
			verifyPanelReviewBatch(local, pcall)
			require(pcall("explorer_save", map[string]any{"id": draft.ID, "revision": draft.Revision + 1}).IsError, "accepted an unreviewed revision")
			for range 2 {
				require(!pcall("explorer_save", map[string]any{"id": draft.ID, "revision": draft.Revision}).IsError, "save or replay failed")
			}
			require(queryText(cli{bin: c.bin, db: c.db, dir: workspace}, "Approve", "text", "5").Count == 1, "replay duplicated a reviewed memory")
		}
		pinned.Close()
	}

	activity := func(scope, session string) string {
		r := call("explorer_activity", map[string]any{"scope": scope, "session_id": session})
		require(!r.IsError, "activity failed: %+v", r.Content)
		data, err := json.Marshal(r.Meta["bigbrain"])
		check(err)
		return string(data)
	}
	events := activity("project:A", "panel-session")
	require(strings.Count(events, "handoff_saved") == 1 && strings.Count(events, "context_emitted") == 1 && !strings.Contains(events, "docs/transport.md"), "unexpected activity or private source in metadata: %s", events)
	require(activity("project:A", "") == events && activity("project:A", "panel-session") == events, "activity changed on read")
	require(!strings.Contains(activity("project:A", "another-session"), "context_emitted"), "session filter leaked an event")
	require(call("explorer_activity", map[string]any{"scope": "project:B"}).IsError, "activity allowed another project")

	q.Scope = "project:B"
	require(call("explorer_query", q).IsError, "panel accepted another project")
	check(os.WriteFile(filepath.Join(workspace, ".bigbrain-project"), []byte("B\n"), 0600))
	require(call("explorer_query", q).IsError, "panel followed a changed project binding")
	require(call("explorer_experiences", map[string]any{"scope": "project:B"}).IsError, "experience list followed a changed binding")
	require(browse("project:B").IsError, "automatic Explorer followed a changed project binding")
}

func verifyExplorerSessionBinding(ctx context.Context, client *mcp.ClientSession) {
	first, second := "chat-first", "chat-second"
	call := func(thread, tool string, args any) *mcp.CallToolResult {
		r, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tool, Meta: mcp.Meta{"threadId": thread}, Arguments: args})
		check(err)
		return r
	}
	for _, thread := range []string{first, second, first, ""} {
		r := call(thread, "explorer", struct{}{})
		var opened struct {
			Binding struct {
				SessionID string `json:"session_id"`
			}
			Writable bool `json:"session_policy_writable"`
		}
		raw, err := json.Marshal(r.Meta["bigbrain"])
		check(err)
		check(json.Unmarshal(raw, &opened))
		require(!r.IsError && opened.Binding.SessionID == thread && opened.Writable == (thread != ""), "panel bound the wrong session: %s", raw)
	}
	read := func(thread string) (bool, bool) {
		r := call(thread, "explorer_automation", struct{}{})
		var state struct {
			Policy struct {
				Paused           bool `json:"paused"`
				DisableBootstrap bool `json:"disable_bootstrap"`
			}
		}
		raw, err := json.Marshal(r.Meta["bigbrain"])
		check(err)
		check(json.Unmarshal(raw, &state))
		require(!r.IsError, "panel could not read automation: %s", raw)
		return state.Policy.Paused, state.Policy.DisableBootstrap
	}
	change := func(thread, expected, setting string, enabled bool) *mcp.CallToolResult {
		return call(thread, "explorer_policy", map[string]any{"session_id": expected, "setting": setting, "enabled": enabled})
	}

	require(change(second, first, "paused", true).IsError, "stale panel changed another chat's policy")
	require(change("", first, "paused", true).IsError, "session argument authorized a policy without host metadata")
	require(!change(first, first, "paused", true).IsError, "first chat could not pause its automation")
	paused, bootstrapDisabled := read(second)
	require(!paused && !bootstrapDisabled, "second chat inherited the first chat's policy")
	require(!change(second, second, "bootstrap", false).IsError, "second chat could not disable handoff bootstrap")
	paused, bootstrapDisabled = read(first)
	require(paused && !bootstrapDisabled, "second chat changed the first chat's policy")
	paused, bootstrapDisabled = read(second)
	require(!paused && bootstrapDisabled, "second chat did not retain its own policy")
}

func verifyPanelReviewBatch(c cli, call func(string, any) *mcp.CallToolResult) {
	t := revisionTrial{cli: c, pin: status(c).DatabaseID}
	draft := t.propose("panel-review", "Inspect the package outside the source tree.", nil)
	detail := call("explorer_review_candidate", map[string]any{"scope": revisionScope, "proposal_id": draft.id})
	data, err := json.Marshal(detail.Meta["bigbrain"])
	check(err)
	require(!detail.IsError && strings.Contains(string(data), draft.snapshot), "panel missed the reviewed snapshot")
	req := protocol.KnowledgeQualifyRequest{Scope: revisionScope, Key: "panel-decision", ProposalID: draft.id, SourceSnapshot: draft.snapshot, Decision: "narrow",
		Rationale: "Record the target platform before offering the rule.", ReviewAttribution: protocol.ReviewAttribution{Reviewer: "reader", PolicyVersion: "panel-v1", ReviewedAt: revisionTime}}
	raw, err := json.Marshal(req)
	check(err)
	batch := map[string]any{"scope": revisionScope, "database_id": t.pin, "session_id": "panel-session", "items": []map[string]any{
		{"id": "invalid", "operation": "qualify", "request_json": "{}"}, {"id": "selected", "operation": "qualify", "request_json": string(raw)},
	}}
	var saved string
	for i := range 2 {
		answer := call("explorer_review_batch", batch)
		data, err := json.Marshal(answer.Meta["bigbrain"])
		check(err)
		var result struct {
			Items []struct {
				ID     string
				Result protocol.WriteResult
				Error  *protocol.Error
			}
		}
		check(json.Unmarshal(data, &result))
		require(!answer.IsError && len(result.Items) == 2 && result.Items[0].Error != nil &&
			result.Items[1].ID == "selected" && result.Items[1].Result.ID != "" && result.Items[1].Result.Replayed == (i == 1), "panel batch outcomes: %s", data)
		if i == 1 {
			require(result.Items[1].Result.ID == saved, "panel retry changed the review identity")
		}
		saved = result.Items[1].Result.ID
	}
}

// Exercise each app-only read against the same scoped native data and retain
// a before/after graph snapshot, including receipt rows and edge usage counts.
func verifyExplorerLearning(c cli, call func(string, any) *mcp.CallToolResult) {
	t := revisionTrial{cli: c, pin: status(c).DatabaseID}
	check(os.WriteFile(filepath.Join(c.db, "review-policy.json"), []byte(`{"policy_version":"panel-v1","grants":[{"scope":"project:A","reviewer":"reader","reviewer_origin":"authorized_agent","knowledge_kinds":["warning"]}]}`), 0600))
	draft := t.propose("panel-source", "Ship the external resource file with each Linux package.", nil)
	family := write(c, t.command("learning", "review", "panel-approve", protocol.KnowledgeQualifyRequest{
		Scope: revisionScope, Key: "panel-approve", ProposalID: draft.id, SourceSnapshot: draft.snapshot, Decision: "accept",
		Rationale: "The relocated reader requires its resource.", ReviewAttribution: protocol.ReviewAttribution{
			Reviewer: "reader", PolicyVersion: "panel-v1", ReviewedAt: revisionTime},
	})...).ID
	checkUse := t.applyFirstRevision(t.checkAdvice(family, 1, draft.statement))
	native := func(args ...string) json.RawMessage { return decode[json.RawMessage](c.run(args...)) }
	app := native("application", "read", "--project", "A", "--id", "target-install")
	var use protocol.ApplicationReadResult
	check(json.Unmarshal(app, &use))
	event := use.Events[0]
	timeline := native("experience", "inspect", "--project", "A", "--id", event.ExperienceID)
	var detail protocol.ExperienceInspectResult
	check(json.Unmarshal(timeline, &detail))
	var episode protocol.ExperienceRecord
	check(json.Unmarshal(detail.Experience, &episode))
	require(len(detail.Applications) == 1 && len(detail.Assessments) > 0 && len(detail.EvidenceIDs) > 0, "incomplete applied episode fixture")
	task := protocol.TaskAdviceRequest{Scope: revisionScope, TaskID: episode.TaskID, Goal: episode.Goal, Context: episode.Context,
		ContextOrigins: episode.ContextOrigins, MaxContentBytes: 8192, MaxItems: 5}
	// A value one above JavaScript's safe range makes a float conversion
	// observable in the native context fingerprint, even without a procedure.
	bindings := protocol.ProcedureBindings{"line_count": json.Number("9007199254740993")}
	explicit := protocol.ProcedureAdviceRequest{TaskAdviceRequest: task, ProcedureParameters: &bindings}
	advice := native("advise", "--project", "A", "--task", saveLearningRequest(c.db+"-panel-intent.json", explicit))
	read := protocol.ExperienceReadRequest{Scope: revisionScope, ID: event.ExperienceID}
	candidate := native("experience", "inspect", "--project", "A", "--id", draft.episode)
	list := native("experience", "list", "--project", "A", "--limit", "1")
	revision := native("knowledge", "read", "--project", "A", "--id", family, "--revision", "1")
	ordinal := int64(1)
	stored := map[string]any{"scope": revisionScope, "experience_id": read.ID, "include_global": false,
		"max_content_bytes": 8192, "max_items": 5, "procedure_parameters": bindings}
	shutdown(c)
	before := snapshot(c)
	for _, test := range []struct {
		name string
		req  any
		want json.RawMessage
	}{
		{"experiences", protocol.ExperienceListRequest{Scope: revisionScope, Limit: 1}, list},
		{"experience", read, timeline},
		{"experience", protocol.ExperienceReadRequest{Scope: revisionScope, ID: draft.episode}, candidate},
		{"application", protocol.ApplicationReadRequest{Scope: revisionScope, EventID: event.ID}, app},
		{"revision", protocol.KnowledgeReadRequest{Scope: revisionScope, KnowledgeID: family, Revision: &ordinal}, revision},
		{"revision", map[string]any{"scope": revisionScope, "knowledge_id": family, "revision": ordinal, "include_global": true, "knowledge_scope": revisionScope}, revision},
		{"briefing", explicit, advice},
		{"briefing", stored, advice},
	} {
		result := call("explorer_"+test.name, test.req)
		var want any
		check(json.Unmarshal(test.want, &want))
		require(!result.IsError && reflect.DeepEqual(result.Meta["bigbrain"], want), "%s differs from the native reader: %+v", test.name, result)
		require(result.StructuredContent == nil && len(result.Content) == 1 && result.Content[0].(*mcp.TextContent).Text == "BigBrain view ready.", "panel %s exposed private data to model content", test.name)
		input, err := json.Marshal(test.req)
		check(err)
		var other map[string]json.RawMessage
		check(json.Unmarshal(input, &other))
		other["scope"] = json.RawMessage(`"project:B"`)
		require(call("explorer_"+test.name, other).IsError, "panel %s accepted another project", test.name)
	}
	proof := protocol.ExperienceReadRequest{Scope: revisionScope, ID: detail.EvidenceIDs[0]}
	evidence := call("explorer_evidence", proof)
	require(!evidence.IsError && evidence.Meta["bigbrain"] != nil, "panel original unavailable: %+v", evidence)
	proof.Scope = "project:B"
	require(call("explorer_evidence", proof).IsError, "panel evidence accepted a foreign project")
	require(call("explorer_revision", protocol.KnowledgeReadRequest{Scope: revisionScope, KnowledgeID: family}).IsError, "panel followed the current head without an ordinal")
	// A dangling citation to a withdrawn global revision cannot resolve to a
	// private family that happens to have the same imported identifier.
	require(call("explorer_revision", map[string]any{"scope": revisionScope, "knowledge_id": family, "revision": ordinal,
		"include_global": true, "knowledge_scope": "global"}).IsError, "a missing public revision resolved to a private homonym")
	stored["goal"] = "Unexpected task override"
	require(call("explorer_briefing", stored).IsError, "panel mixed an experience receipt with invented task facts")
	checkUse()
	require(reflect.DeepEqual(native("experience", "inspect", "--project", "A", "--id", read.ID), timeline), "panel reads changed experience or assessment receipts")
	shutdown(c)
	require(reflect.DeepEqual(before, snapshot(c)), "Explorer learning reads changed memories, evidence weights or write receipts")
}
