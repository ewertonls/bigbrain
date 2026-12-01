package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strconv"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type episodeBriefing struct {
	Scope               string                      `json:"scope"`
	ExperienceID        string                      `json:"experience_id"`
	IncludeGlobal       bool                        `json:"include_global"`
	MaxContentBytes     int                         `json:"max_content_bytes"`
	MaxItems            int                         `json:"max_items"`
	Preference          *protocol.PreferenceQuery   `json:"preference,omitempty"`
	ProcedureParameters *protocol.ProcedureBindings `json:"procedure_parameters,omitempty"`
}

type explorerRevisionRequest struct {
	Scope          string `json:"scope"`
	KnowledgeID    string `json:"knowledge_id"`
	Revision       *int64 `json:"revision,omitempty"`
	RevisionText   string `json:"revision_text,omitempty"`
	IncludeGlobal  bool   `json:"include_global"`
	KnowledgeScope string `json:"knowledge_scope,omitempty"`
}

func (q explorerRevisionRequest) exactRead() (protocol.KnowledgeReadRequest, error) {
	r := protocol.KnowledgeReadRequest{Scope: q.Scope, KnowledgeID: q.KnowledgeID, Revision: q.Revision, IncludeGlobal: q.IncludeGlobal}
	if (r.Revision == nil) == (q.RevisionText == "") {
		return r, invalid("Supply one exact revision ordinal in revision or revision_text.")
	}
	if q.RevisionText != "" {
		n, err := strconv.ParseInt(q.RevisionText, 10, 64)
		if err != nil || n < 1 || strconv.FormatInt(n, 10) != q.RevisionText {
			return r, invalid("Supply a positive canonical decimal int64 for revision_text.")
		}
		r.Revision = &n
	}
	if q.KnowledgeScope != "" {
		if q.KnowledgeScope != r.Scope && !(q.KnowledgeScope == "global" && r.IncludeGlobal) {
			return r, protocol.NewError("INVALID_SCOPE", "The cited owner must be visible in the selected project.")
		}
		r.Scope, r.IncludeGlobal = q.KnowledgeScope, false
	}
	return r, nil
}

func (q explorerRevisionRequest) Validate() error {
	r, err := q.exactRead()
	if err != nil {
		return err
	}
	return r.Validate()
}
func (v *viewer) learningScope(scope string, includeGlobal bool) error {
	if v.binding.ModelsOnly || v.binding.Scope != scope || scope == "global" || includeGlobal && !v.binding.IncludeGlobal {
		return protocol.NewError("INVALID_SCOPE", "Select the project and visibility bound to this Explorer.")
	}
	return nil
}

// HTTP and MCP use the same strict native JSON decoder and perform the same scoped reads.
// Both transports call checkBinding before dispatch to detect a changed workspace.
func (v *viewer) learningRead(ctx context.Context, name string, body io.Reader) (any, error) {
	if name == "briefing" {
		return v.learningBriefing(ctx, body)
	}
	var request interface{ Validate() error }
	var scope *string
	var operation string
	switch name {
	case "experiences":
		q := new(protocol.ExperienceListRequest)
		request, scope, operation = q, &q.Scope, "experience-list-v1"
	case "experience", "evidence":
		q := new(protocol.ExperienceReadRequest)
		request, scope, operation = q, &q.Scope, "experience-inspect-v1"
	case "application":
		q := new(protocol.ApplicationReadRequest)
		request, scope, operation = q, &q.Scope, "application-read-v1"
	case "revision":
		q := new(explorerRevisionRequest)
		request, scope, operation = q, &q.Scope, "knowledge-read-v1"
	default:
		return nil, invalid("Unknown learning view.")
	}
	if err := protocol.DecodeLearningRequest(body, request); err != nil {
		return nil, err
	}
	if err := request.Validate(); err != nil {
		return nil, err
	}
	revision, exact := request.(*explorerRevisionRequest)
	if err := v.learningScope(*scope, exact && revision.IncludeGlobal); err != nil {
		return nil, err
	}
	if name == "evidence" {
		return v.learningEvidence(ctx, *request.(*protocol.ExperienceReadRequest))
	}
	if exact {
		r, err := revision.exactRead()
		if err != nil {
			return nil, err
		}
		request = r
	}
	raw, err := callDaemon[json.RawMessage](ctx, v.binding.Database, operation, request)
	if err != nil {
		return nil, err
	}
	if exact {
		var identity struct {
			Revision struct {
				KnowledgeID string `json:"knowledge_id"`
				Scope       string `json:"scope"`
				Ordinal     int64  `json:"revision"`
			} `json:"revision"`
		}
		if json.Unmarshal(raw, &identity) != nil || identity.Revision.KnowledgeID != revision.KnowledgeID ||
			identity.Revision.Ordinal != *request.(protocol.KnowledgeReadRequest).Revision ||
			(revision.KnowledgeScope != "" && identity.Revision.Scope != revision.KnowledgeScope) ||
			(identity.Revision.Scope != *scope && !(identity.Revision.Scope == "global" && revision.IncludeGlobal)) {
			return nil, protocol.NewError("INVALID_RESPONSE", "The daemon returned a different revision from the one requested.")
		}
		if revision.RevisionText != "" {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				return nil, err
			}
			fields["revision_json"], err = json.Marshal(string(raw))
			if err != nil {
				return nil, err
			}
			return fields, nil
		}
	}
	return raw, nil
}

func (v *viewer) learningBriefing(ctx context.Context, body io.Reader) (json.RawMessage, error) {
	raw, err := io.ReadAll(io.LimitReader(body, protocol.MaxLearningBytes+1))
	if err != nil || len(raw) > protocol.MaxLearningBytes {
		return nil, invalid("The briefing input exceeds the native request limit.")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, invalid("Supply one briefing request object.")
	}
	var task protocol.ProcedureAdviceRequest
	if _, ok := fields["experience_id"]; ok {
		var from episodeBriefing
		if err := protocol.DecodeLearningRequest(bytes.NewReader(raw), &from); err != nil {
			return nil, err
		}
		if err := v.learningScope(from.Scope, from.IncludeGlobal); err != nil {
			return nil, err
		}
		read := protocol.ExperienceReadRequest{Scope: from.Scope, ID: from.ExperienceID}
		if err := read.Validate(); err != nil {
			return nil, err
		}
		history, err := callDaemon[protocol.ExperienceReadResult](ctx, v.binding.Database, "experience-read-v1", read)
		if err != nil {
			return nil, err
		}
		var episode protocol.ExperienceRecord
		decoder := json.NewDecoder(bytes.NewReader(history.Experience))
		decoder.UseNumber()
		if decoder.Decode(&episode) != nil || episode.ID != read.ID || episode.Scope != read.Scope {
			return nil, protocol.NewError("INVALID_RESPONSE", "The daemon returned a different experience from the one requested.")
		}
		task = protocol.ProcedureAdviceRequest{TaskAdviceRequest: protocol.TaskAdviceRequest{
			Scope: from.Scope, IncludeGlobal: from.IncludeGlobal, TaskID: episode.TaskID, Goal: episode.Goal,
			Context: episode.Context, ContextOrigins: episode.ContextOrigins, MaxContentBytes: from.MaxContentBytes, MaxItems: from.MaxItems,
		}, Preference: from.Preference, ProcedureParameters: from.ProcedureParameters}
	} else {
		if err := protocol.DecodeLearningRequest(bytes.NewReader(raw), &task); err != nil {
			return nil, err
		}
		if err := v.learningScope(task.Scope, task.IncludeGlobal); err != nil {
			return nil, err
		}
	}
	operation, request := taskAdviceOperation(task)
	if err := request.Validate(); err != nil {
		return nil, err
	}
	return callDaemon[json.RawMessage](ctx, v.binding.Database, operation, request)
}

func explorerInputSchema[T any]() *jsonschema.Schema {
	s, err := jsonschema.For[T](nil)
	if err != nil {
		panic(err)
	}
	return s
}

func addExplorerLearningTools(server *mcp.Server, v *viewer, appOnly mcp.Meta) {
	brief := explorerInputSchema[protocol.ProcedureAdviceRequest]()
	brief.Properties["experience_id"] = &jsonschema.Schema{Type: "string"}
	brief.Required = []string{"scope", "include_global", "max_content_bytes", "max_items"}
	brief.OneOf = []*jsonschema.Schema{{Required: []string{"experience_id"}}, {Required: []string{"task_id", "goal", "context", "context_origins"}}}
	revision := explorerInputSchema[explorerRevisionRequest]()
	revision.OneOf = []*jsonschema.Schema{{Required: []string{"revision"}}, {Required: []string{"revision_text"}}}
	for _, view := range []struct {
		name, description string
		schema            *jsonschema.Schema
	}{
		{"experiences", "Page through experiences in the bound project.", explorerInputSchema[protocol.ExperienceListRequest]()},
		{"experience", "Inspect an experience with its attempts, assessments and candidates.", explorerInputSchema[protocol.ExperienceReadRequest]()},
		{"evidence", "Inspect an original in the bound project.", explorerInputSchema[protocol.ExperienceReadRequest]()},
		{"application", "Inspect an application or an exact event.", explorerInputSchema[protocol.ApplicationReadRequest]()},
		{"revision", "Read the exact owner and revision cited in an application or briefing.", revision},
		{"briefing", "Preview native guidance for a saved experience or an explicit task.", brief},
	} {
		addExplorerRawTool(server, v, &mcp.Tool{Name: "explorer_" + view.name, Description: view.description, Meta: appOnly,
			InputSchema: view.schema, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, func(ctx context.Context, body io.Reader) (any, error) {
			return v.learningRead(ctx, view.name, body)
		})
	}
}

// The high-level SDK can normalize numbers during schema validation. Decode
// the original bytes to retain exact ordinals, saved requests and bindings.
func addExplorerRawTool(server *mcp.Server, v *viewer, tool *mcp.Tool, handle func(context.Context, io.Reader) (any, error)) {
	server.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		var result mcp.CallToolResult
		if err := v.checkBinding(ctx); err != nil {
			result.SetError(err)
			return &result, nil
		}
		data, err := handle(ctx, bytes.NewReader(req.Params.Arguments))
		if err != nil {
			result.SetError(err)
			return &result, nil
		}
		result.Content = []mcp.Content{&mcp.TextContent{Text: "BigBrain view ready."}}
		result.Meta = mcp.Meta{"bigbrain": data}
		return &result, nil
	})
}
