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
	file := flags.String("task", "", "saved task JSON with scope, goal, facts, origins, briefing limits and optional preference query")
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
	var request protocol.PreferenceAdviceRequest
	if err := readLearningFile(*file, &request); err != nil {
		return nil, err
	}
	if selected != request.Scope {
		return nil, protocol.NewError("INVALID_SCOPE", "Select the project named in the task file.")
	}
	query := request.TaskAdviceRequest
	var body any = query
	operation := "task-advice-v1"
	if request.Preference != nil {
		if err := request.Validate(); err != nil {
			return nil, err
		}
		operation, body = "task-preference-advice-v1", request
	} else if err := query.Validate(); err != nil {
		return nil, err
	} else if query.IncludeGlobal {
		operation = "task-transfer-advice-v1"
	}
	db, err := databasePath(o.db)
	if err != nil {
		return nil, err
	}
	return callDaemon[protocol.TaskAdviceResult](context.Background(), db, operation, body)
}
