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
	file := flags.String("task", "", "saved task JSON with scope, goal, facts, origins and briefing limits")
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
	var request protocol.TaskAdviceRequest
	if err := readLearningFile(*file, &request); err != nil {
		return nil, err
	}
	if selected != request.Scope {
		return nil, protocol.NewError("INVALID_SCOPE", "Select the project named in the task file.")
	}
	if err := request.Validate(); err != nil {
		return nil, err
	}
	db, err := databasePath(o.db)
	if err != nil {
		return nil, err
	}
	operation := "task-advice-v1"
	if request.IncludeGlobal {
		operation = "task-transfer-advice-v1"
	}
	return callDaemon[protocol.TaskAdviceResult](context.Background(), db, operation, request)
}
