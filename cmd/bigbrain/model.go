package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ewertonls/bigbrain/internal/modelcatalog"
	"github.com/ewertonls/bigbrain/internal/modelsettings"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

func isModelAction(s string) bool {
	switch s {
	case "search", "install", "list", "use", "inherit", "reset", "dir", "cutoff", "status":
		return true
	}
	return false
}

func modelCommand(o *options, flags *flag.FlagSet, args []string) (any, error) {
	if err := o.parse(flags, args); err != nil {
		return parseError(flags, err)
	}
	action := flags.Arg(0)
	if flags.NArg() == 0 {
		return helpText(flags), nil
	}
	if !isModelAction(action) {
		o.json = requestsJSON(flags, flags.Args()[1:], o.json)
		return nil, invalid("Run bigbrain help model for available commands.")
	}
	args = flags.Args()[1:]
	flags = newFlags("model " + action)
	o.register(flags)
	var scope scopeOptions
	var reset bool
	var cutoff *string
	switch action {
	case "cutoff":
		flags.Func("set", "set the minimum cosine to a finite value in [-1, 1]", func(value string) error {
			cutoff = &value
			return nil
		})
		flags.BoolVar(&reset, "reset", false, "clear this scope's cutoff override")
		fallthrough
	case "use", "inherit", "reset", "status":
		if action != "inherit" {
			flags.BoolVar(&scope.global, "global", false, "select the global model setting")
		}
		flags.StringVar(&scope.project, "project", "", "select a project by ID")
		flags.BoolVar(&scope.current, "current-project", false, "select the configured project")
	case "dir":
		flags.BoolVar(&reset, "reset", false, "return to the default models directory")
	}
	if err := o.parse(flags, args); err != nil {
		return parseError(flags, err)
	}
	arg, hasArg := flags.Arg(0), flags.NArg() > 0
	if hasArg {
		// Honor global flags on either side of the model ID or search term.
		if err := o.parseFlags(flags, flags.Args()[1:]); err != nil {
			return parseError(flags, err)
		}
	}
	switch action {
	case "status":
		if hasArg {
			return nil, invalid("Run bigbrain help model status for usage.")
		}
		selected, err := scope.resolve(flags)
		if !scope.current && !scope.global && scope.project == "" && (errors.Is(err, errProjectUnavailable) || errors.Is(err, errProjectNotConfigured)) {
			selected, err = "global", nil
		}
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		report := getModelStatus(ctx, o.db, selected)
		if o.json {
			return report, nil
		}
		return report.text(), nil
	case "cutoff":
		if hasArg || (cutoff != nil && (reset || *cutoff == "")) {
			return nil, invalid("Run bigbrain help model cutoff for usage.")
		}
		selected, err := scope.resolve(flags)
		if err != nil {
			return nil, err
		}
		if cutoff != nil {
			arg = *cutoff
		}
		return configureModel(o, action, selected, arg, reset)
	case "use", "inherit", "reset":
		if (action == "use" && arg == "") || (action != "use" && hasArg) {
			return nil, invalid("Run bigbrain help model " + action + " for usage.")
		}
		selected, err := scope.resolve(flags)
		if err != nil {
			return nil, err
		}
		return configureModel(o, action, selected, arg, false)
	case "dir":
		if hasArg && (reset || arg == "") {
			return nil, invalid("Choose an absolute models directory or --reset.")
		}
		return configureModel(o, action, "", arg, reset)
	}
	if (action == "install" && arg == "") || (action == "list" && hasArg) {
		return nil, invalid("Run bigbrain help model " + action + " for usage.")
	}
	// The model store is shared across projects and database overrides.
	cfg, err := modelsettings.Read()
	// Catalog commands can use the default store without a configuration home.
	if err != nil && (filepath.IsAbs(os.Getenv("XDG_CONFIG_HOME")) || os.Getenv("HOME") != "") {
		return nil, protocol.NewError("MODEL_SETTINGS_ERROR", err.Error())
	}
	dir, _, err := cfg.ModelsDirectory()
	if err != nil {
		return nil, protocol.NewError("MODEL_STORE_ERROR", err.Error())
	}
	store := modelcatalog.New(dir)
	if action == "install" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		m, err := store.Install(ctx, arg, o.modelProgress)
		if errors.Is(err, context.Canceled) {
			return nil, protocol.NewError("MODEL_INSTALL_CANCELED", "Model installation canceled.")
		}
		if err != nil {
			return nil, protocol.NewError("MODEL_INSTALL_FAILED", err.Error())
		}
		if o.json {
			return m, nil
		}
		return fmt.Sprintf("Verified %s at %s\n", m.ID, m.Path), nil
	}
	var models []modelcatalog.Model
	if action == "search" {
		models, err = store.Search(arg)
	} else {
		models, err = store.List()
	}
	if err != nil {
		return nil, protocol.NewError("MODEL_STORE_ERROR", err.Error())
	}
	if o.json {
		return models, nil
	}
	if len(models) == 0 {
		if action == "list" {
			return "No verified models installed.\n", nil
		}
		return "No matching models.\n", nil
	}
	var out strings.Builder
	for _, m := range models {
		state := "available"
		if m.Installed {
			state = "installed"
		} else if m.Problem != "" {
			state = "invalid local bundle"
		}
		fmt.Fprintf(&out, "%s [%s]\n  %s @ %s\n  %s\n  %s | %s | %d dimensions | %d bytes\n  %s\n",
			m.ID, state, m.Repo, m.Revision, m.Purpose, m.Languages, m.DType, m.Dimensions, m.Bytes, m.ModelCard)
		if m.Path != "" {
			fmt.Fprintf(&out, "  %s\n", m.Path)
		}
		if m.Problem != "" {
			fmt.Fprintf(&out, "  %s\n", m.Problem)
		}
	}
	return out.String(), nil
}
