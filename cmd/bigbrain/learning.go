package main

import (
	"context"
	"flag"
	"os"
	"strconv"
	"syscall"
	"time"

	"github.com/ewertonls/bigbrain/internal/daemon"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

func learningOperation(group, action string) string {
	switch group + " " + action {
	case "evidence record":
		return "evidence-record-v1"
	case "experience start":
		return "experience-start-v1"
	case "experience attempt":
		return "attempt-record-v1"
	case "application record":
		return "application-record-v1"
	case "application read":
		return "application-read-v1"
	case "experience outcome", "application outcome":
		return "outcome-assess-v1"
	case "experience read":
		return "experience-read-v1"
	case "experience list":
		return "experience-list-v1"
	case "experience inspect":
		return "experience-inspect-v1"
	case "learning prepare":
		return "learning-prepare-v1"
	case "learning submit":
		return "learning-submit-v1"
	case "learning review":
		return "knowledge-qualify-v1"
	case "knowledge read":
		return "knowledge-read-v1"
	case "knowledge notices":
		return "knowledge-notices-v1"
	case "knowledge prepare-restore":
		return "knowledge-restore-prepare-v1"
	case "knowledge revise":
		return "knowledge-revise-v1"
	case "knowledge reconcile":
		return "knowledge-reconcile-v1"
	case "knowledge preview-publication":
		return "knowledge-publication-preview-v1"
	case "knowledge publish":
		return "knowledge-publish-v1"
	case "knowledge delete":
		return "knowledge-delete-v1"
	case "preference declare":
		return "preference-declare-v1"
	case "preference read":
		return "preference-read-v1"
	case "preference delete":
		return "preference-delete-v1"
	case "skill export":
		return "skill-draft-v1"
	}
	return ""
}

func learningCommand(o *options, group *flag.FlagSet, args []string) (any, error) {
	if err := o.parse(group, args); err != nil {
		return parseError(group, err)
	}
	if group.NArg() == 0 {
		return helpText(group), nil
	}
	action := group.Arg(0)
	operation := learningOperation(group.Name(), action)
	args = group.Args()[1:]
	if operation == "" {
		o.json = requestsJSON(group, args, o.json)
		return nil, invalid("Run bigbrain help " + group.Name() + " for available commands.")
	}

	flags := newFlags(group.Name() + " " + action)
	o.register(flags)
	var scope scopeOptions
	flags.StringVar(&scope.project, "project", "", "select project `ID`")
	flags.BoolVar(&scope.current, "current-project", false, "use the project configured for this workspace")
	if operation == "skill-draft-v1" {
		return skillExportCommand(o, flags, &scope, args)
	}
	if operation == "evidence-record-v1" {
		flags.BoolVar(&scope.global, "global", false, "record global evidence explicitly")
	}
	if operation == "knowledge-delete-v1" {
		flags.BoolVar(&scope.global, "global", false, "delete a global knowledge family")
	}
	if group.Name() == "preference" {
		flags.BoolVar(&scope.global, "global", false, "select global user preferences")
	}
	if operation == "experience-list-v1" {
		var req protocol.ExperienceListRequest
		flags.StringVar(&req.Cursor, "cursor", "", "cursor from the previous experience page")
		flags.IntVar(&req.Limit, "limit", protocol.DefaultQueryLimit, "maximum experiences to list")
		path, err := o.parseDataRequest(flags, args, &scope, &req.Scope, &req)
		if err != nil {
			return parseError(flags, err)
		}
		if req.Limit < 1 {
			return nil, invalid("Pass a page limit from 1 to 100.")
		}
		return callDaemon[protocol.ExperienceListResult](context.Background(), path, operation, req)
	}
	if operation == "experience-read-v1" || operation == "experience-inspect-v1" {
		var req protocol.ExperienceReadRequest
		flags.StringVar(&req.ID, "id", "", "experience `ID` (required)")
		path, err := o.parseDataRequest(flags, args, &scope, &req.Scope, &req)
		if err != nil {
			return parseError(flags, err)
		}
		if operation == "experience-inspect-v1" {
			return callDaemon[protocol.ExperienceInspectResult](context.Background(), path, operation, req)
		}
		return callDaemon[protocol.ExperienceReadResult](context.Background(), path, operation, req)
	}
	if operation == "application-read-v1" {
		var req protocol.ApplicationReadRequest
		flags.StringVar(&req.ApplicationID, "id", "", "stable application ID")
		flags.StringVar(&req.EventID, "event", "", "exact application event ID")
		path, err := o.parseDataRequest(flags, args, &scope, &req.Scope, &req)
		if err != nil {
			return parseError(flags, err)
		}
		return callDaemon[protocol.ApplicationReadResult](context.Background(), path, operation, req)
	}
	if operation == "knowledge-read-v1" {
		var req protocol.KnowledgeReadRequest
		flags.StringVar(&req.KnowledgeID, "id", "", "knowledge family `ID` (required)")
		flags.Func("revision", "specific revision ordinal (defaults to the current head)", func(value string) error {
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil || n < 1 {
				return invalid("Pass a positive revision number.")
			}
			req.Revision = &n
			return nil
		})
		flags.BoolVar(&scope.global, "global", false, "read public knowledge only")
		flags.BoolVar(&req.IncludeGlobal, "include-global", false, "also include public knowledge in the project read")
		path, err := o.parseDataRequest(flags, args, &scope, &req.Scope, &req)
		if err != nil {
			return parseError(flags, err)
		}
		return callDaemon[protocol.KnowledgeReadResult](context.Background(), path, operation, req)
	}
	if operation == "knowledge-notices-v1" {
		var req protocol.PublicationNoticesRequest
		flags.StringVar(&req.After, "after", "", "cursor returned by the previous notice page")
		flags.IntVar(&req.Limit, "limit", protocol.DefaultQueryLimit, "maximum publications to list")
		path, err := o.parseDataRequest(flags, args, &scope, &req.Scope, &req)
		if err != nil {
			return parseError(flags, err)
		}
		return callDaemon[protocol.PublicationNoticesResult](context.Background(), path, operation, req)
	}
	if operation == "knowledge-restore-prepare-v1" {
		var req protocol.KnowledgeRestorePrepareRequest
		flags.StringVar(&req.KnowledgeID, "id", "", "knowledge family `ID` (required)")
		flags.Int64Var(&req.ExpectedRevision, "expected-revision", 0, "current revision of that knowledge family")
		flags.Int64Var(&req.RevertRevision, "revert-revision", 0, "earlier revision to restore")
		path, err := o.parseDataRequest(flags, args, &scope, &req.Scope, &req)
		if err != nil {
			return parseError(flags, err)
		}
		return callDaemon[protocol.LearningPrepareResult](context.Background(), path, operation, req)
	}
	if operation == "learning-prepare-v1" {
		var req protocol.LearningPrepareRequest
		var base protocol.KnowledgeBase
		flags.StringVar(&req.ExperienceID, "experience", "", "source experience `ID` (required)")
		flags.StringVar(&base.KnowledgeID, "knowledge", "", "existing knowledge family `ID` to revise")
		flags.Int64Var(&base.ExpectedRevision, "expected-revision", 0, "current revision of that knowledge family")
		if err := o.parseFlags(flags, args); err != nil {
			return parseError(flags, err)
		}
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "knowledge" || f.Name == "expected-revision" {
				req.Base = &base
			}
		})
		var err error
		if req.Scope, err = scope.resolve(flags); err != nil {
			return nil, err
		}
		if err := req.Validate(); err != nil {
			return nil, err
		}
		path, err := databasePath(o.db)
		if err != nil {
			return nil, err
		}
		return callDaemon[protocol.LearningPrepareResult](context.Background(), path, operation, req)
	}

	file := flags.String("request", "", "saved JSON request `FILE` for the selected scope")
	var approve bool
	if operation == "knowledge-publish-v1" {
		flags.BoolVar(&approve, "approve", false, "approve publishing the exact previewed public fields")
	}
	var expectedDB string
	flags.Func("database-id", "require the database `ID` from a prior status response", func(id string) error {
		if id == "" {
			return invalid("Pass the original nonempty database ID from bigbrain status.")
		}
		expectedDB = id
		return nil
	})
	if err := o.parseFlags(flags, args); err != nil {
		return parseError(flags, err)
	}
	if *file == "" {
		return nil, invalid("Save the complete JSON request and pass --request FILE.")
	}
	if operation == "knowledge-publish-v1" && !approve {
		return nil, invalid("Review the public fields with knowledge preview-publication, then pass --approve to publish them.")
	}
	if group.Name() == "preference" && scope.project == "" && !scope.current && !scope.global {
		return nil, protocol.NewError("INVALID_SCOPE", "Choose --global, --project ID or --current-project for this preference.")
	}
	selected, err := scope.resolve(flags)
	if err != nil {
		return nil, err
	}
	var req interface{ Validate() error }
	var savedScope *string
	switch operation {
	case "preference-declare-v1":
		r := new(protocol.PreferenceDeclareRequest)
		req, savedScope = r, &r.Scope
	case "preference-read-v1":
		r := new(protocol.PreferenceReadRequest)
		req, savedScope = r, &r.Scope
	case "preference-delete-v1":
		r := new(protocol.PreferenceDeleteRequest)
		req, savedScope = r, &r.Scope
	case "knowledge-reconcile-v1":
		r := new(protocol.KnowledgeReconcileRequest)
		req, savedScope = r, &r.Scope
	case "knowledge-publication-preview-v1":
		r := new(protocol.KnowledgePublicationPreviewRequest)
		req, savedScope = r, &r.Scope
	case "knowledge-publish-v1":
		r := new(protocol.KnowledgePublishRequest)
		req, savedScope = r, &r.Scope
	case "knowledge-revise-v1":
		r := new(protocol.KnowledgeReviseRequest)
		req, savedScope = r, &r.Scope
	case "knowledge-delete-v1":
		r := new(protocol.MemoryWriteRequest)
		req, savedScope = r, &r.Scope
	case "application-record-v1":
		r := new(protocol.ApplicationRecordRequest)
		req, savedScope = r, &r.Scope
	case "knowledge-qualify-v1":
		r := new(protocol.KnowledgeQualifyRequest)
		req, savedScope = r, &r.Scope
	case "learning-submit-v1":
		r := new(protocol.LearningSubmitRequest)
		req, savedScope = r, &r.Scope
	case "evidence-record-v1":
		r := new(protocol.EvidenceRecordRequest)
		req, savedScope = r, &r.Scope
	case "attempt-record-v1":
		r := new(protocol.AttemptRecordRequest)
		req, savedScope = r, &r.Scope
	case "outcome-assess-v1":
		r := new(protocol.OutcomeAssessRequest)
		req, savedScope = r, &r.Scope
	case "experience-start-v1":
		r := new(protocol.ExperienceStartRequest)
		req, savedScope = r, &r.Scope
	default:
		return nil, invalid("Unknown learning operation.")
	}
	if err := readLearningFile(*file, req); err != nil {
		return nil, err
	}
	if group.Name() == "application" && action == "outcome" && req.(*protocol.OutcomeAssessRequest).TargetKind != "application" {
		return nil, invalid("Set target_kind to application and target_id to the stable application ID.")
	}
	if *savedScope != selected {
		return nil, protocol.NewError("INVALID_SCOPE", "The saved scope differs from the selected scope. Select the scope of the saved request.")
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	path, err := databasePath(o.db)
	if err != nil {
		return nil, err
	}
	if application, ok := req.(*protocol.ApplicationRecordRequest); ok && application.KnowledgeScope == "global" {
		operation = "application-transfer-record-v1"
	}
	if proposal, ok := req.(*protocol.LearningSubmitRequest); ok && proposal.KnowledgeKind == "procedure" {
		operation = "procedure-submit-v1"
	}
	switch request := req.(type) {
	case *protocol.KnowledgePublicationPreviewRequest:
		if request.PublicFields.KnowledgeKind == "procedure" {
			operation = "procedure-publication-preview-v1"
		}
	case *protocol.KnowledgePublishRequest:
		if request.PublicFields.KnowledgeKind == "procedure" {
			operation = "procedure-publish-v1"
		}
	}
	if expectedDB != "" {
		// Reject a different directory before startup can migrate its database.
		if err := daemon.CheckDatabaseIdentity(path, expectedDB); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := daemon.Connect(ctx, path, true)
	if err != nil {
		return nil, err
	}
	if expectedDB != "" && client.Status().DatabaseID != expectedDB {
		return nil, protocol.NewError("DATABASE_MISMATCH", "The selected database has a different identity. Retry using the original --db and saved request.")
	}
	if operation == "knowledge-publication-preview-v1" || operation == "procedure-publication-preview-v1" {
		var result protocol.KnowledgePublicationPreviewResult
		err = client.Call(ctx, operation, req, &result)
		return result, err
	}
	if operation == "preference-read-v1" {
		var result protocol.PreferenceRevision
		err = client.Call(ctx, operation, req, &result)
		return result, err
	}
	var result protocol.WriteResult
	err = client.Call(ctx, operation, req, &result)
	return result, err
}

func readLearningFile(path string, dst any) error {
	// Opening a named pipe in blocking mode would wait before Stat can reject it.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return invalid("Cannot open the saved request file. Check --request and file permissions.")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return invalid("Pass a regular file containing the saved JSON request.")
	}
	return protocol.DecodeLearningRequest(file, dst)
}
