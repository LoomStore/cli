package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"loomstorecli/internal/catalog"
	"loomstorecli/internal/terminal"
	"strings"
	"text/tabwriter"
	"unicode/utf8"
)

func (a App) runCatalog(ctx context.Context, args []string, out, stderr io.Writer) error {
	command := args[0]
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	env := flags.String("env", a.DefaultEnv, "LoomStore environment (local or prod)")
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

	api, err := catalog.NewClient(*env, a.Version)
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
		matches, err := api.Search(ctx, query, kind, lang, limit)
		if err != nil {
			return err
		}
		return printSearch(out, matches, *env)
	case "download":
		if flags.NArg() != 1 || !catalog.ValidSlug(flags.Arg(0)) {
			return errors.New("download requires one catalog slug")
		}
		path, err := api.Download(ctx, flags.Arg(0), dir)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, path)
		return err
	case "outdated":
		return api.Outdated(ctx, out, flags.Args())
	}
	return nil
}

func printSearch(out io.Writer, matches []catalog.Addon, env string) error {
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
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", item.Slug, item.Type, terminal.PlainText(catalogVersion), availability, terminal.PlainText(item.Name))
	}
	return table.Flush()
}
