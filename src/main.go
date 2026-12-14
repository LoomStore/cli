package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/charmbracelet/x/term"
	"loomstorecli/internal/cli"
	"loomstorecli/internal/transfer"
	"loomstorecli/internal/tui"
	"os"
	"os/signal"
)

const version = "0.1.0"

var buildNumber = "0"
var defaultEnv = "local"
var releaseRepo string

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	args := os.Args[1:]
	app := cli.App{Version: version, BuildNumber: buildNumber, DefaultEnv: defaultEnv, ReleaseRepo: releaseRepo}
	if tui.Interactive(args, os.Stdout) {
		if err := tui.Run(ctx, app, os.Stdout, args); err != nil {
			fmt.Fprintln(os.Stderr, cli.FriendlyError("", err))
			os.Exit(1)
		}
		return
	}
	stopTransfers := func() {}
	if len(args) > 0 && term.IsTerminal(os.Stderr.Fd()) {
		width, _, _ := term.GetSize(os.Stderr.Fd())
		if width > 0 {
			ctx, stopTransfers = transfer.ShowTerminal(ctx, os.Stderr, width)
		}
	}
	result, err := app.Execute(ctx, args, os.Stdout, os.Stderr)
	if result.Plan != nil {
		err = errors.New("Telegram installation requires confirmation in an interactive terminal")
	}
	stopTransfers()
	if err != nil {
		command := ""
		if len(args) > 0 {
			command = args[0]
		}
		fmt.Fprintln(os.Stderr, cli.FriendlyError(command, err))
	}
	if result.UpdateNotice != "" {
		fmt.Fprintln(os.Stderr, result.UpdateNotice)
	}
	if err != nil {
		os.Exit(1)
	}
}
