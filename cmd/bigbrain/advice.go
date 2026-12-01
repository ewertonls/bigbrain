package main

import (
	"context"
	"flag"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func adviseCommand(o *options, flags *flag.FlagSet, args []string) (any, error) {
	var scope scopeOptions
	flags.StringVar(&scope.project, "project", "", "select project ID")
	flags.BoolVar(&scope.current, "current-project", false, "use the project configured for this workspace")
	file := flags.String("task", "", "saved task JSON with scope, goal, facts, origins, limits and optional preference or procedure parameters")
	if err := o.parseFlags(flags, args); err != nil {
		return parseError(flags, err)
	}
	if *file == "" {
		return nil, invalid("Pass the declared task with --task FILE.")
	}
	selected, err := scope.resolve(flags)
	if err != nil {
		return nil, err
	}
	var request protocol.ProcedureAdviceRequest
	if err := readLearningFile(*file, &request); err != nil {
		return nil, err
	}
	if selected != request.Scope {
		return nil, protocol.NewError("INVALID_SCOPE", "Select the project named in the task file.")
	}
	operation, body := taskAdviceOperation(request)
	if err := body.Validate(); err != nil {
		return nil, err
	}
	db, err := databasePath(o.db)
	if err != nil {
		return nil, err
	}
	return callDaemon[protocol.TaskAdviceResult](context.Background(), db, operation, body)
}

func taskAdviceOperation(request protocol.ProcedureAdviceRequest) (string, interface{ Validate() error }) {
	var body interface{ Validate() error } = request.TaskAdviceRequest
	operation := "task-advice-v1"
	switch {
	case request.ProcedureParameters != nil:
		operation, body = "task-procedure-advice-v1", request
	case request.Preference != nil:
		operation = "task-preference-advice-v1"
		body = protocol.PreferenceAdviceRequest{TaskAdviceRequest: request.TaskAdviceRequest, Preference: request.Preference}
	case request.IncludeGlobal:
		operation = "task-transfer-advice-v1"
	}
	return operation, body
}
