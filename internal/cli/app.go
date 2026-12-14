package cli

import (
	"context"
	"fmt"
	"io"

	"loomstorecli/internal/install"
	"loomstorecli/internal/telegram"
)

type App struct {
	Version     string
	BuildNumber string
	DefaultEnv  string
	ReleaseRepo string
}

type Result struct {
	Plan         *telegram.Plan
	UpdateNotice string
}

func (a App) Execute(ctx context.Context, args []string, out, stderr io.Writer) (Result, error) {
	notice := a.StartUpdateCheck(ctx, args)
	plan, err := a.dispatch(ctx, args, out, stderr)
	result := Result{Plan: plan}
	if notice != nil {
		result.UpdateNotice = <-notice
	}
	return result, err
}

func (a App) TelegramChoices(ctx context.Context) ([]telegram.Choice, error) {
	return (telegram.Service{Version: a.Version}).Choices(ctx)
}

func (a App) dispatch(ctx context.Context, args []string, out, stderr io.Writer) (*telegram.Plan, error) {
	if len(args) == 0 {
		_, err := fmt.Fprintf(out, help, a.DefaultEnv)
		return nil, err
	}
	switch args[0] {
	case "-h", "--help", "help":
		_, err := fmt.Fprintf(out, help, a.DefaultEnv)
		return nil, err
	case "--version", "version":
		_, err := fmt.Fprintf(out, "loomstore %s (%s)\n", a.Version, a.BuildNumber)
		return nil, err
	case "update-telegram", "rollback-telegram":
		return (telegram.Service{Version: a.Version}).Prepare(ctx, args, out, stderr)
	case "install":
		return nil, install.Run(args[1:], out, stderr)
	case "search", "download", "outdated":
		return nil, a.runCatalog(ctx, args, out, stderr)
	default:
		return nil, fmt.Errorf("unknown command %q (see loomstore --help)", args[0])
	}
}

const help = `LoomStoreCLI searches the LoomStore catalog and downloads published add-ons.
loom is a short alias for loomstore.

Usage:
  loomstore
  loomstore search   [--env local|prod] [--type all|plugin|design] [--lang en|ru] [--limit N] [query...]
  loomstore download [--env local|prod] [--output-dir DIR] <slug>
  loomstore outdated [--env local|prod] <slug=version>...
  loomstore update-telegram [--check] [--app PATH]
  loomstore rollback-telegram [--app PATH] <version-or-build>
  loomstore rollback-telegram [--app PATH] --list
  loomstore install
  loomstore version
  loomstore --version

Flags precede positional arguments. The default environment is %s.
Use 'loomstore <command> --help' for command flags.
`
