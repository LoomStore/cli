package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"text/tabwriter"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/term"
)

const version = "0.1.0"

var buildNumber = "0"
var defaultEnv = "local"
var releaseRepo string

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

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:[-_][a-z0-9]+)*$`)

func validSlug(slug string) bool {
	return len(slug) <= 80 && slugPattern.MatchString(slug)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	args := os.Args[1:]
	if interactiveCommand(args, os.Stdout) {
		if err := runTUI(ctx, os.Stdout, args); err != nil {
			fmt.Fprintln(os.Stderr, friendlyError("", err))
			os.Exit(1)
		}
		return
	}
	stopTransfers := func() {}
	if len(args) > 0 && term.IsTerminal(os.Stderr.Fd()) {
		width, _, _ := term.GetSize(os.Stderr.Fd())
		if width > 0 {
			ctx, stopTransfers = showTerminalTransfers(ctx, os.Stderr, width)
		}
	}
	notice := startUpdateCheck(ctx, args)
	err := run(ctx, args, os.Stdout, os.Stderr)
	var updateMessage string
	if notice != nil {
		updateMessage = <-notice
	}
	stopTransfers()
	if err != nil {
		command := ""
		if len(args) > 0 {
			command = args[0]
		}
		fmt.Fprintln(os.Stderr, friendlyError(command, err))
	}
	if updateMessage != "" {
		fmt.Fprintln(os.Stderr, updateMessage)
	}
	if err != nil {
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out, stderr io.Writer) error {
	if len(args) == 0 {
		_, err := fmt.Fprintf(out, help, defaultEnv)
		return err
	}
	command := args[0]
	switch command {
	case "-h", "--help", "help":
		_, err := fmt.Fprintf(out, help, defaultEnv)
		return err
	case "--version", "version":
		_, err := fmt.Fprintf(out, "loomstore %s (%s)\n", version, buildNumber)
		return err
	case "update-telegram", "rollback-telegram":
		plan, err := prepareTelegramAction(ctx, args, out, stderr)
		if plan != nil {
			return errors.New("Telegram installation requires confirmation in an interactive terminal")
		}
		return err
	case "install":
		return runInstall(args[1:], out, stderr)
	case "search", "download", "outdated":
	default:
		return fmt.Errorf("unknown command %q (see loomstore --help)", command)
	}

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	env := flags.String("env", defaultEnv, "LoomStore environment (local or prod)")
	var kind, lang, dir string
	var limit int
	var usage string
	switch command {
	case "search":
		usage = "[query...]"
		flags.StringVar(&kind, "type", "all", "add-on type (all, plugin or design)")
		flags.StringVar(&lang, "lang", "en", "catalog language (en or ru)")
		flags.IntVar(&limit, "limit", 20, "maximum number of results")
	case "download":
		usage = "<slug>"
		flags.StringVar(&dir, "output-dir", ".", "existing directory for the downloaded file")
	case "outdated":
		usage = "<slug=version>..."
	}
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: loomstore %s [options] %s\n", command, usage)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	api, err := newCatalogClient(*env)
	if err != nil {
		return err
	}

	switch command {
	case "search":
		query := strings.TrimSpace(strings.Join(flags.Args(), " "))
		if utf8.RuneCountInString(query) > 100 {
			return errors.New("search query must be at most 100 characters")
		}
		if kind != "all" && kind != "plugin" && kind != "design" {
			return errors.New("--type must be all, plugin or design")
		}
		if lang != "en" && lang != "ru" {
			return errors.New("--lang must be en or ru")
		}
		if limit < 1 {
			return errors.New("--limit must be positive")
		}
		matches, err := api.search(ctx, query, kind, lang, limit)
		if err != nil {
			return err
		}
		return printSearch(out, matches, *env)
	case "download":
		if flags.NArg() != 1 || !validSlug(flags.Arg(0)) {
			return errors.New("download requires one catalog slug")
		}
		path, err := api.download(ctx, flags.Arg(0), dir)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, path)
		return err
	case "outdated":
		return api.outdated(ctx, out, flags.Args())
	}
	return nil
}

func printSearch(out io.Writer, matches []addon, env string) error {
	if len(matches) == 0 {
		_, err := fmt.Fprintln(out, "No add-ons matched that search :-(")
		return err
	}
	table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(table, "SLUG\tTYPE\tVERSION\tDOWNLOAD\tNAME")
	for _, item := range matches {
		availability := "unavailable"
		if item.SourceURL != "" {
			availability = "LoomStore"
		}
		if item.GitHubURL != "" && (env == "prod" || item.SourceURL == "") {
			availability = "GitHub"
			if env == "local" {
				availability = "GitHub (prod only)"
			}
		}
		catalogVersion := item.Version
		if catalogVersion == "" {
			catalogVersion = "-"
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", item.Slug, item.Type, printable(catalogVersion), availability, printable(item.Name))
	}
	return table.Flush()
}

func printable(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, value)
}
