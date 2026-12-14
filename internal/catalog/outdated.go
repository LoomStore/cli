package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"loomstorecli/internal/terminal"
	"loomstorecli/internal/version"
	"net/http"
	"strings"
	"text/tabwriter"
)

func (c *Client) Outdated(ctx context.Context, out io.Writer, args []string) error {
	if len(args) == 0 {
		return errors.New("outdated requires one or more slug=version arguments")
	}
	type installedAddon struct {
		slug, label string
		version     version.Version
	}
	installed := make([]installedAddon, 0, len(args))
	seen := make(map[string]bool)
	for _, arg := range args {
		slug, label, ok := strings.Cut(arg, "=")
		if !ok || !ValidSlug(slug) {
			return fmt.Errorf("expected slug=version, got %q", arg)
		}
		if seen[slug] {
			return fmt.Errorf("duplicate installed version for %q", slug)
		}
		local, err := version.Parse(label)
		if err != nil {
			return fmt.Errorf("installed version for %q: %w", slug, err)
		}
		seen[slug] = true
		installed = append(installed, installedAddon{slug, strings.TrimSpace(label), local})
	}

	table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	var problems []error
	count := 0
	for _, local := range installed {
		item, err := c.detail(ctx, local.slug)
		if err != nil {
			problems = append(problems, err)
			if ctx.Err() != nil || StatusIs(err, http.StatusTooManyRequests) {
				break
			}
			continue
		}
		remote, err := version.Parse(item.Version)
		if err != nil {
			problems = append(problems, fmt.Errorf("catalog version for %q: %w", item.Slug, err))
			continue
		}
		if remote.Compare(local.version) <= 0 {
			continue
		}
		if count == 0 {
			fmt.Fprintln(table, "SLUG\tTYPE\tINSTALLED\tCATALOG")
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", item.Slug, item.Type, local.label, terminal.PlainText(strings.TrimSpace(item.Version)))
		count++
	}
	if count == 0 && len(problems) == 0 {
		fmt.Fprintln(table, "No outdated add-ons.")
	}
	return errors.Join(errors.Join(problems...), table.Flush())
}
