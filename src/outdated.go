package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"text/tabwriter"
)

var (
	versionPattern = regexp.MustCompile(`^[vV]?([0-9]+)(?:\.([0-9]+))?(?:\.([0-9]+))?(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)
	digits         = regexp.MustCompile(`^[0-9]+$`)
)

type addonVersion struct {
	core [3]string
	pre  []string
}

func parseVersion(value string) (addonVersion, error) {
	match := versionPattern.FindStringSubmatch(strings.TrimSpace(value))
	if match == nil {
		return addonVersion{}, fmt.Errorf("unsupported version %q", value)
	}
	v := addonVersion{core: [3]string{match[1], match[2], match[3]}}
	if match[4] != "" {
		v.pre = strings.Split(match[4], ".")
		for _, identifier := range v.pre {
			if digits.MatchString(identifier) && len(identifier) > 1 && identifier[0] == '0' {
				return addonVersion{}, fmt.Errorf("unsupported version %q", value)
			}
		}
	}
	return v, nil
}

func compareNumber(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

func (v addonVersion) compare(other addonVersion) int {
	for i, number := range v.core {
		if result := compareNumber(number, other.core[i]); result != 0 {
			return result
		}
	}
	if len(v.pre) == 0 || len(other.pre) == 0 {
		return len(other.pre) - len(v.pre)
	}
	for i := 0; i < min(len(v.pre), len(other.pre)); i++ {
		a, b := v.pre[i], other.pre[i]
		numericA, numericB := digits.MatchString(a), digits.MatchString(b)
		result := strings.Compare(a, b)
		switch {
		case numericA && numericB:
			result = compareNumber(a, b)
		case numericA:
			result = -1
		case numericB:
			result = 1
		}
		if result != 0 {
			return result
		}
	}
	return len(v.pre) - len(other.pre)
}

func (c *catalogClient) outdated(ctx context.Context, out io.Writer, args []string) error {
	if len(args) == 0 {
		return errors.New("outdated requires one or more slug=version arguments")
	}
	type installedAddon struct {
		slug, label string
		version     addonVersion
	}
	installed := make([]installedAddon, 0, len(args))
	seen := make(map[string]bool)
	for _, arg := range args {
		slug, label, ok := strings.Cut(arg, "=")
		if !ok || !validSlug(slug) {
			return fmt.Errorf("expected slug=version, got %q", arg)
		}
		if seen[slug] {
			return fmt.Errorf("duplicate installed version for %q", slug)
		}
		local, err := parseVersion(label)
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
			if ctx.Err() != nil || statusIs(err, http.StatusTooManyRequests) {
				break
			}
			continue
		}
		remote, err := parseVersion(item.Version)
		if err != nil {
			problems = append(problems, fmt.Errorf("catalog version for %q: %w", item.Slug, err))
			continue
		}
		if remote.compare(local.version) <= 0 {
			continue
		}
		if count == 0 {
			fmt.Fprintln(table, "SLUG\tTYPE\tINSTALLED\tCATALOG")
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", item.Slug, item.Type, local.label, printable(strings.TrimSpace(item.Version)))
		count++
	}
	if count == 0 && len(problems) == 0 {
		fmt.Fprintln(table, "No outdated add-ons.")
	}
	return errors.Join(errors.Join(problems...), table.Flush())
}
