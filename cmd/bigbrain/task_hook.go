package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/ewertonls/bigbrain/internal/daemon"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

const adviceLabel = "BigBrain task advice\n"
const adviceHeaderBytes = len(adviceLabel) + 64 + 1 // SHA-256 in hex and a newline.
const maxTaskDeliveries = 64

type taskDelivery struct {
	Event    string `json:"event"`
	Material string `json:"material"`
}

func (b binding) taskDeliveries(dir, databaseID string) string {
	return b.sessionFile(dir, "task-deliveries-"+stateKey(databaseID))
}

func (e hookEvent) promptIdentity() string {
	id, host := e.PromptID, "claude"
	if e.TurnID != "" {
		if id != "" {
			return ""
		}
		id, host = e.TurnID, "codex"
	}
	if len(id) > 256 || strings.TrimSpace(id) == "" {
		return ""
	}
	return stateKey(host, id)
}

type resultTrigger struct {
	Scope        string `json:"scope"`
	ExperienceID string `json:"experience_id"`
	AssessmentID string `json:"assessment_id"`
}

func taskPromptContext(ctx context.Context, b binding, dir string, policy sessionPolicy, e hookEvent) string {
	header, body, ok := strings.Cut(e.Prompt, "\n")
	task := header == "BigBrain task" && policy.TaskIntent
	result := header == "BigBrain result" && policy.PrepareResult
	if !ok || (!task && !result) || policy.TriggerDatabase == "" {
		return ""
	}

	event := e.promptIdentity()
	path := b.taskDeliveries(dir, policy.TriggerDatabase)
	seen, err := readState[[]taskDelivery](path)
	if err != nil || deliveryClosed(seen, event) {
		return ""
	}
	client, err := daemon.Connect(ctx, b.Database, false)
	if err != nil || client == nil || client.Status().DatabaseID != policy.TriggerDatabase {
		return ""
	}

	var material, message string
	if task {
		material, message = intentAdvice(ctx, client, b, policy, body)
	} else {
		material, message = prepareResult(ctx, client, b, body)
	}
	if message == "" || len(message) > protocol.MaxAdviceContentBytes {
		return ""
	}
	// Reserve before returning stdout. A crash can miss one automatic message,
	// but a late redelivery cannot send it twice. Explicit reads always work.
	policyPath := b.sessionFile(dir, "policy")
	err = withStateLock(ctx, policyPath, func() error {
		current, err := readState[sessionPolicy](policyPath)
		if err != nil || current != policy {
			return errSkip
		}
		if err := daemon.CheckDatabaseIdentity(b.Database, policy.TriggerDatabase); err != nil {
			return err
		}
		// All reservations for this session pass through the same policy lock.
		keys, err := readState[[]taskDelivery](path)
		if err != nil || deliveryClosed(keys, event) {
			return errSkip
		}
		if slices.ContainsFunc(keys, func(k taskDelivery) bool { return k.Material == material }) {
			message = ""
		}
		return writeState(path, append(keys, taskDelivery{event, material}))
	})
	if err != nil {
		return ""
	}
	return message
}

func deliveryClosed(keys []taskDelivery, event string) bool {
	return len(keys) >= maxTaskDeliveries || slices.ContainsFunc(keys, func(k taskDelivery) bool { return k.Event == event })
}

func intentAdvice(ctx context.Context, client *daemon.Client, b binding, policy sessionPolicy, body string) (string, string) {
	var task protocol.ProcedureAdviceRequest
	if protocol.DecodeLearningRequest(strings.NewReader(body), &task) != nil || task.Scope != b.Scope || task.IncludeGlobal && policy.ProjectOnly {
		return "", ""
	}
	if task.MaxContentBytes <= adviceHeaderBytes || task.MaxContentBytes > protocol.MaxAdviceContentBytes {
		return "", ""
	}
	task.MaxContentBytes -= adviceHeaderBytes
	operation, req := taskAdviceOperation(task)
	if req.Validate() != nil {
		return "", ""
	}
	var packet protocol.TaskAdviceResult
	if err := client.Call(ctx, operation, req, &packet); err != nil {
		return "", ""
	}
	return stateKey("task", packet.ContextFingerprint, packet.CoverageState), adviceLabel + packet.ContextFingerprint + "\n" + packet.Content
}

func prepareResult(ctx context.Context, client *daemon.Client, b binding, body string) (string, string) {
	var result resultTrigger
	if protocol.DecodeLearningRequest(strings.NewReader(body), &result) != nil || result.Scope != b.Scope ||
		len(result.AssessmentID) > 256 || strings.TrimSpace(result.AssessmentID) == "" {
		return "", ""
	}
	req := protocol.LearningPrepareRequest{Scope: b.Scope, ExperienceID: result.ExperienceID}
	if req.Validate() != nil {
		return "", ""
	}
	var bundle protocol.LearningPrepareResult
	if err := client.Call(ctx, "learning-prepare-v1", req, &bundle); err != nil {
		return "", ""
	}
	return verifiedResultContext(result, bundle)
}

func verifiedResultContext(r resultTrigger, b protocol.LearningPrepareResult) (string, string) {
	if b.Truncated || b.ExperienceID != r.ExperienceID {
		return "", ""
	}
	for _, raw := range b.Records {
		var record protocol.OutcomeReadRecord
		if json.Unmarshal(raw, &record) != nil || record.Kind != "outcome" || record.ID != r.AssessmentID || record.Scope != r.Scope ||
			!record.Effective || !record.IndependentlyVerified || record.Verification.Kind != "deterministic_check" ||
			(record.Result != "success" && record.Result != "failure" && record.Result != "partial") {
			continue
		}
		ref := struct {
			resultTrigger
			SourceSnapshot string `json:"source_snapshot"`
			Result         string `json:"result"`
			ExecutionID    string `json:"execution_id"`
			TargetKind     string `json:"target_kind"`
			TargetID       string `json:"target_id"`
		}{r, b.SourceSnapshot, record.Result, record.ExecutionID, record.TargetKind, record.TargetID}
		data, _ := json.Marshal(ref)
		return stateKey("result", r.AssessmentID, b.SourceSnapshot), "BigBrain verified result\n" + string(data)
	}
	return "", ""
}
