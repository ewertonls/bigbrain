package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/ewertonls/bigbrain/internal/daemon"
	"github.com/ewertonls/bigbrain/internal/protocol"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const reviewEnvelopeBytes = 1 << 20
const maxReviewItems = 16

type publicationPreviewInput struct {
	Scope       string `json:"scope"`
	RequestJSON string `json:"request_json"`
}

type publicationPreviewView struct {
	protocol.KnowledgePublicationPreviewResult
	ExpectedRevisionText string `json:"expected_revision_text"`
	PublicFieldsJSON     string `json:"public_fields_json"`
}

type reviewBatchHeader struct {
	Scope      string `json:"scope"`
	SessionID  string `json:"session_id"`
	DatabaseID string `json:"database_id"`
}

type reviewItem struct {
	ID          string `json:"id"`
	Operation   string `json:"operation"`
	RequestJSON string `json:"request_json"`
	Approve     *bool  `json:"approve,omitempty"`
}

type reviewBatchInput struct {
	reviewBatchHeader
	Items []reviewItem `json:"items"`
}

type reviewItemResult struct {
	ID     string                `json:"id"`
	Result *protocol.WriteResult `json:"result,omitempty"`
	Error  *protocol.Error       `json:"error,omitempty"`
}

type reviewBatchResult struct {
	Items []reviewItemResult `json:"items"`
}

func (v *viewer) reviewWritable(b binding) bool {
	return v.learningReview && sessionReviewBinding(b)
}

func sessionReviewBinding(b binding) bool {
	return strings.TrimSpace(b.Session) != "" && !b.ModelsOnly && strings.HasPrefix(b.Scope, "project:")
}

func (v *viewer) confirmReviewDatabase(id string) error {
	v.bindingMu.Lock()
	defer v.bindingMu.Unlock()
	if id == "" || v.reviewDatabase != "" && v.reviewDatabase != id {
		return changedReviewDatabase()
	}
	v.reviewDatabase = id
	return nil
}

func changedReviewDatabase() error {
	return protocol.NewError("DATABASE_MISMATCH", "The review database changed. Reopen Explorer with the original database.")
}

// A frozen request names the database previously shown by the daemon. Check
// it before an auto-start, then verify the peer used for all calls in this batch.
func (v *viewer) reviewClient(ctx context.Context, expected string) (*daemon.Client, error) {
	v.bindingMu.Lock()
	pinned := v.reviewDatabase
	v.bindingMu.Unlock()
	if pinned != "" {
		if expected != "" && expected != pinned {
			return nil, changedReviewDatabase()
		}
		expected = pinned
	}
	if expected != "" {
		if err := daemon.CheckDatabaseIdentity(v.binding.Database, expected); err != nil {
			return nil, err
		}
	}
	client, err := daemon.Connect(ctx, v.binding.Database, true)
	if err != nil {
		return nil, err
	}
	id := client.Status().DatabaseID
	if expected != "" && expected != id {
		return nil, changedReviewDatabase()
	}
	if v.reviewWritable(v.binding) {
		if err := v.confirmReviewDatabase(id); err != nil {
			return nil, err
		}
	}
	return client, nil
}

func (v *viewer) explorerReview(ctx context.Context, name string, body io.Reader) (any, error) {
	switch name {
	case "review_candidate":
		var q reviewCandidateInput
		if err := protocol.DecodeLearningRequest(body, &q); err != nil {
			return nil, err
		}
		return v.reviewCandidate(ctx, q)
	case "publication_preview":
		var q publicationPreviewInput
		if err := protocol.DecodeLearningEnvelope(body, &q, reviewEnvelopeBytes); err != nil {
			return nil, err
		}
		if err := v.learningScope(q.Scope, false); err != nil {
			return nil, err
		}
		var req protocol.KnowledgePublicationPreviewRequest
		if err := protocol.DecodeLearningRequest(strings.NewReader(q.RequestJSON), &req); err != nil {
			return nil, err
		}
		if req.Scope != q.Scope {
			return nil, protocol.NewError("INVALID_SCOPE", "Select the project that owns the saved publication preview.")
		}
		if err := req.Validate(); err != nil {
			return nil, err
		}
		op := "knowledge-publication-preview-v1"
		if req.PublicFields.KnowledgeKind == "procedure" {
			op = "procedure-publication-preview-v1"
		}
		client, err := v.reviewClient(ctx, "")
		if err != nil {
			return nil, err
		}
		var preview protocol.KnowledgePublicationPreviewResult
		if err := client.Call(ctx, op, req, &preview); err != nil {
			return nil, err
		}
		if preview.KnowledgeID != req.KnowledgeID || preview.ExpectedRevision != req.ExpectedRevision {
			return nil, protocol.NewError("INVALID_RESPONSE", "The publication preview identifies a different revision.")
		}
		fields, err := protocol.CanonicalLearningJSON(preview.PublicFields)
		if err != nil {
			return nil, err
		}
		return publicationPreviewView{preview, strconv.FormatInt(preview.ExpectedRevision, 10), string(fields)}, nil
	case "review_batch":
		if !v.reviewWritable(v.binding) {
			return nil, protocol.NewError("REVIEW_REQUIRED", "Open Explorer in review mode for the selected project and session.")
		}
		return v.reviewBatch(ctx, body)
	}
	return nil, invalid("Unknown learning review operation.")
}

// Decode only the framing fields together. Each item retains its original bytes
// so an unknown field, duplicate key or bad saved request affects only that item.
func decodeReviewBatch(body io.Reader) (reviewBatchHeader, []json.RawMessage, error) {
	var header reviewBatchHeader
	data, err := io.ReadAll(io.LimitReader(body, reviewEnvelopeBytes+1))
	if err != nil || len(data) > reviewEnvelopeBytes {
		return header, nil, invalid("Supply a review batch of at most 1 MiB.")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	start, err := dec.Token()
	if err != nil || start != json.Delim('{') {
		return header, nil, invalid("Supply a review batch object.")
	}
	fields := make(map[string]json.RawMessage)
	for dec.More() {
		name, err := dec.Token()
		key, ok := name.(string)
		if err != nil || !ok || fields[key] != nil {
			return header, nil, invalid("Use unique review batch field names.")
		}
		if key != "scope" && key != "session_id" && key != "database_id" && key != "items" {
			return header, nil, invalid("Unexpected review batch field.")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return header, nil, invalid("Invalid review batch JSON.")
		}
		fields[key] = value
	}
	if _, err := dec.Token(); err != nil {
		return header, nil, invalid("Incomplete review batch.")
	}
	if _, err := dec.Token(); err != io.EOF {
		return header, nil, invalid("Expected exactly one review batch.")
	}
	// Check the count before allocating a result or decoding untrusted item objects.
	itemsReader := json.NewDecoder(bytes.NewReader(fields["items"]))
	start, err = itemsReader.Token()
	if err != nil || start != json.Delim('[') {
		return header, nil, invalid("Supply an array of review items.")
	}
	var items []json.RawMessage
	for itemsReader.More() {
		var raw json.RawMessage
		if len(items) >= maxReviewItems || itemsReader.Decode(&raw) != nil {
			return header, nil, invalid("Supply 1 to 16 review items.")
		}
		items = append(items, raw)
	}
	if len(items) == 0 {
		return header, nil, invalid("Select at least one review item.")
	}
	delete(fields, "items")
	rawHeader, err := json.Marshal(fields)
	if err != nil {
		return header, nil, err
	}
	if err := protocol.DecodeLearningRequest(bytes.NewReader(rawHeader), &header); err != nil {
		return header, nil, err
	}
	return header, items, nil
}

func (v *viewer) reviewBatch(ctx context.Context, body io.Reader) (reviewBatchResult, error) {
	var response reviewBatchResult
	header, entries, err := decodeReviewBatch(body)
	if err != nil {
		return response, err
	}
	if err := v.learningScope(header.Scope, false); err != nil {
		return response, err
	}
	if header.SessionID != v.binding.Session {
		return response, protocol.NewError("SESSION_MISMATCH", "The learning review belongs to a different session.")
	}
	if strings.TrimSpace(header.DatabaseID) == "" {
		return response, invalid("Supply the database identity from the frozen review selection.")
	}
	client, err := v.reviewClient(ctx, header.DatabaseID)
	if err != nil {
		return response, err
	}
	return v.submitReviewItems(ctx, header.Scope, entries, client.Call), nil
}

func (v *viewer) submitReviewItems(ctx context.Context, scope string, entries []json.RawMessage, call func(context.Context, string, any, any) error) reviewBatchResult {
	var response reviewBatchResult
	items := make([]reviewItem, len(entries))
	counts := map[string]int{}
	response.Items = make([]reviewItemResult, len(entries))
	for i, raw := range entries {
		item := &items[i]
		err := protocol.DecodeLearningEnvelope(bytes.NewReader(raw), item, reviewEnvelopeBytes)
		if err != nil && item.ID == "" {
			// Keep the selection label on a malformed item for a per-row error.
			var keys map[string]json.RawMessage
			if json.Unmarshal(raw, &keys) == nil {
				_ = json.Unmarshal(keys["id"], &item.ID)
			}
		}
		if strings.TrimSpace(item.ID) == "" || len(item.ID) > 256 {
			err = invalid("Supply a review item ID of 1 to 256 bytes.")
			item.ID = ""
		}
		response.Items[i].ID = item.ID
		if err != nil {
			response.Items[i].Error = reviewError(err)
		}
		counts[item.ID]++
	}
	for i, item := range items {
		row := &response.Items[i]
		if row.Error != nil {
			continue
		}
		if counts[item.ID] != 1 {
			row.Error = protocol.NewError("INVALID_REQUEST", "Use a distinct selection ID for each review item.")
			continue
		}
		op, request, err := item.savedRequest(scope)
		if err == nil {
			err = ctx.Err()
		}
		if err == nil {
			err = v.checkBinding(ctx)
		}
		if err == nil {
			var receipt protocol.WriteResult
			err = call(ctx, op, request, &receipt)
			if err == nil && receipt.ID == "" {
				err = protocol.NewError("INVALID_RESPONSE", "The daemon returned an empty review receipt. Retry the saved item with its original key.")
			}
			if err == nil {
				row.Result = &receipt
			}
		}
		if err != nil {
			row.Error = reviewError(err)
		}
	}
	return response
}

func reviewError(err error) *protocol.Error {
	var failure *protocol.Error
	if errors.As(err, &failure) {
		return failure
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return protocol.NewError("DAEMON_UNAVAILABLE", "Review acknowledgement was interrupted. Retry the exact saved item and key.")
	}
	return protocol.NewError("INTERNAL", "The review item failed. Check the daemon log and retry the exact saved item.")
}

func (item reviewItem) savedRequest(selected string) (string, interface{ Validate() error }, error) {
	var req interface{ Validate() error }
	var scope *string
	var op string
	if item.Approve != nil && item.Operation != "publish" {
		return "", nil, invalid("Approval belongs only on a publication selection.")
	}
	switch item.Operation {
	case "qualify":
		r := new(protocol.KnowledgeQualifyRequest)
		req, scope, op = r, &r.Scope, "knowledge-qualify-v1"
	case "revise":
		r := new(protocol.KnowledgeReviseRequest)
		req, scope, op = r, &r.Scope, "knowledge-revise-v1"
	case "publish":
		if item.Approve == nil || !*item.Approve {
			return "", nil, protocol.NewError("REVIEW_REQUIRED", "Approve the exact public fields for this publication item.")
		}
		r := new(protocol.KnowledgePublishRequest)
		req, scope, op = r, &r.Scope, "knowledge-publish-v1"
	default:
		return "", nil, invalid("Select qualify, revise or publish for the review item.")
	}
	if err := protocol.DecodeLearningRequest(strings.NewReader(item.RequestJSON), req); err != nil {
		return "", nil, err
	}
	if *scope != selected {
		return "", nil, protocol.NewError("INVALID_SCOPE", "The saved review item belongs to a different project.")
	}
	if err := req.Validate(); err != nil {
		return "", nil, err
	}
	if publish, ok := req.(*protocol.KnowledgePublishRequest); ok && publish.PublicFields.KnowledgeKind == "procedure" {
		op = "procedure-publish-v1"
	}
	return op, req, nil
}

func addExplorerReviewTools(server *mcp.Server, v *viewer, appOnly mcp.Meta) {
	for _, tool := range []struct {
		name, description string
		schema            *jsonschema.Schema
		write             bool
	}{
		{"review_candidate", "Read the candidate, evidence references and exact revisions for review.", explorerInputSchema[reviewCandidateInput](), false},
		{"publication_preview", "Preview the exact fields selected for public release.", explorerInputSchema[publicationPreviewInput](), false},
		{"review_batch", "Submit selected frozen review items and inspect each receipt.", explorerInputSchema[reviewBatchInput](), true},
	} {
		if tool.write && !v.reviewWritable(v.binding) {
			continue
		}
		addExplorerRawTool(server, v, &mcp.Tool{Name: "explorer_" + tool.name, Description: tool.description, InputSchema: tool.schema, Meta: appOnly,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: !tool.write}}, func(ctx context.Context, body io.Reader) (any, error) {
			return v.explorerReview(ctx, tool.name, body)
		})
	}
}
