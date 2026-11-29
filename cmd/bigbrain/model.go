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

	"github.com/ewertonls/bigbrain/internal/modelcatalog"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

func isModelAction(s string) bool { return s == "search" || s == "install" || s == "list" }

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
		return nil, invalid("Choose model search, install or list.")
	}
	args = flags.Args()[1:]
	flags = newFlags("model " + action)
	o.register(flags)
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
	if (action == "install" && arg == "") || (action == "list" && hasArg) {
		return nil, invalid("Run bigbrain help model " + action + " for usage.")
	}
	// The model store is shared across projects and database overrides.
	data, err := defaultDataDirectory()
	if err != nil || !filepath.IsAbs(data) {
		return nil, protocol.NewError("MODEL_STORE_ERROR", "Set XDG_DATA_HOME to an absolute path or configure an absolute home directory.")
	}
	store := modelcatalog.New(filepath.Join(data, "models"))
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
