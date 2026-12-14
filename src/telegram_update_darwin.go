package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	telegramID       = "ru.keepcoder.Telegram"
	telegramStable   = "https://osx.telegram.org/updates/versions.xml"
	telegramBeta     = "https://mac-updates.telegram.org/beta/versions.xml"
	sparkleNamespace = "http://www.andymatuschak.org/xml-namespaces/sparkle"
	maxTelegramZIP   = 512 << 20
)

type telegramApp struct {
	path, version, build string
	info                 telegramPlist
}

type telegramPlist struct {
	ID         string `json:"CFBundleIdentifier"`
	Executable string `json:"CFBundleExecutable"`
	Version    string `json:"CFBundleShortVersionString"`
	Build      string `json:"CFBundleVersion"`
	Source     string `json:"SOURCE"`
	Feed       string `json:"SUFeedURL"`
	Flavor     string `json:"TGLoomFlavour"`
	PublicKey  string `json:"SUPublicEDKey"`
	MinMacOS   string `json:"LSMinimumSystemVersion"`
}

type telegramRelease struct {
	Notes       string `xml:"-"`
	Version     string `xml:"http://www.andymatuschak.org/xml-namespaces/sparkle shortVersionString,attr"`
	Build       string `xml:"http://www.andymatuschak.org/xml-namespaces/sparkle version,attr"`
	Signature   string `xml:"http://www.andymatuschak.org/xml-namespaces/sparkle edSignature,attr"`
	URL         string `xml:"url,attr"`
	Length      int64  `xml:"length,attr"`
	Environment string `xml:"environment,attr"`
	Forbidden   bool   `xml:"forbidden,attr"`
}

func prepareTelegramAction(ctx context.Context, args []string, out, stderr io.Writer) (*telegramPlan, error) {
	if args[0] == "rollback-telegram" {
		return prepareTelegramRollback(ctx, args[1:], out, stderr)
	}
	return prepareTelegramUpdate(ctx, args[1:], out, stderr)
}

func prepareTelegramUpdate(ctx context.Context, args []string, out, stderr io.Writer) (*telegramPlan, error) {
	flags := flag.NewFlagSet("update-telegram", flag.ContinueOnError)
	flags.SetOutput(stderr)
	check := flags.Bool("check", false, "show the available version without installing it")
	path := flags.String("app", "", "choose an installed Telegram.app bundle explicitly")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, nil
		}
		return nil, err
	}
	if flags.NArg() != 0 {
		return nil, errors.New("update-telegram takes no positional arguments")
	}
	app, err := findTelegram(ctx, *path)
	if err != nil {
		return nil, err
	}
	channel, err := telegramChannel(app.info, app.path)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(out, "Telegram %s (%s), %s — %s\n", app.version, app.build, channel, app.path)
	latest, err := latestTelegram(ctx, channel)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(out, "Latest %s: %s (%s)\n", channel, latest.Version, latest.Build)
	if compareTelegram(latest.Version, latest.Build, app.version, app.build) <= 0 {
		fmt.Fprintln(out, "Telegram is already up to date :-)")
		return nil, nil
	}
	if *check {
		return nil, nil
	}
	return planTelegramInstall(app, channel, latest, false), nil
}

func prepareTelegramRollback(ctx context.Context, args []string, out, stderr io.Writer) (*telegramPlan, error) {
	flags := flag.NewFlagSet("rollback-telegram", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: loomstore rollback-telegram [--app PATH] <version-or-build>")
		fmt.Fprintln(stderr, "       loomstore rollback-telegram [--app PATH] --list")
		flags.PrintDefaults()
	}
	list := flags.Bool("list", false, "show versions still listed in the installed channel")
	path := flags.String("app", "", "choose an installed Telegram.app bundle explicitly")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, nil
		}
		return nil, err
	}
	if (*list && flags.NArg() != 0) || (!*list && flags.NArg() != 1) {
		return nil, errors.New("pass a version or build number, or use rollback-telegram --list")
	}
	app, channel, releases, err := availableTelegramReleases(ctx, *path)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(out, "Telegram %s (%s), %s — %s\n", app.version, app.build, channel, app.path)
	if *list {
		for _, release := range releases {
			suffix := ""
			if release.Build == app.build {
				suffix = " [installed]"
			}
			fmt.Fprintf(out, "%s (%s)%s\n", release.Version, release.Build, suffix)
		}
		return nil, nil
	}
	release, err := selectTelegramRelease(releases, flags.Arg(0))
	if err != nil {
		return nil, err
	}
	if release.Build == app.build {
		_, err := fmt.Fprintln(out, "This Telegram build is already installed. Use --list to find a different build.")
		return nil, err
	}
	return planTelegramInstall(app, channel, release, true), nil
}

func availableTelegramReleases(ctx context.Context, path string) (telegramApp, string, []telegramRelease, error) {
	app, err := findTelegram(ctx, path)
	if err != nil {
		return telegramApp{}, "", nil, err
	}
	channel, err := telegramChannel(app.info, app.path)
	if err != nil {
		return telegramApp{}, "", nil, err
	}
	releases, err := fetchTelegramReleases(ctx, channel)
	return app, channel, releases, err
}

func loadTelegramChoices(ctx context.Context) ([]telegramChoice, error) {
	app, channel, releases, err := availableTelegramReleases(ctx, "")
	if err != nil {
		return nil, err
	}
	var choices []telegramChoice
	for _, release := range releases {
		if release.Build != app.build {
			choices = append(choices, telegramChoice{version: release.Version, build: release.Build, channel: channel, path: app.path})
		}
	}
	if len(choices) == 0 {
		return nil, fmt.Errorf("Telegram lists no other builds on the %s channel", channel)
	}
	return choices, nil
}

func selectTelegramRelease(releases []telegramRelease, value string) (telegramRelease, error) {
	if digits.MatchString(value) {
		for _, release := range releases {
			if release.Build == value {
				return release, nil
			}
		}
	} else if target, err := parseVersion(value); err == nil {
		for _, release := range releases {
			version, _ := parseVersion(release.Version)
			if target.compare(version) == 0 {
				return release, nil
			}
		}
	}
	return telegramRelease{}, fmt.Errorf("Telegram build or version %q is unavailable in this channel; see rollback-telegram --list", value)
}

func planTelegramInstall(app telegramApp, channel string, release telegramRelease, exact bool) *telegramPlan {
	notes := telegramNotes(release.Notes)
	if notes == "" {
		notes = "No release notes were published for this build."
	}
	return &telegramPlan{
		preview: fmt.Sprintf("%s\n%s (%s) → %s (%s) [%s]\n\nWhat's in this build\n%s\n\nTelegram will close during installation if it is running.",
			printable(app.path), app.version, app.build, release.Version, release.Build, channel, notes),
		apply: func(ctx context.Context, out io.Writer) error {
			return installTelegramRelease(ctx, app, channel, release, exact, out)
		},
	}
}

func installTelegramRelease(ctx context.Context, app telegramApp, channel string, release telegramRelease, exact bool, out io.Writer) error {
	if err := updateTelegram(ctx, app, channel, release, exact, out); err != nil {
		return err
	}
	updated, err := readTelegramApp(ctx, app.path)
	if err != nil {
		return fmt.Errorf("read installed Telegram after installation: %w", err)
	}
	if exact {
		if updated.build != release.Build {
			return fmt.Errorf("Telegram is on build %s after installation; requested build %s", updated.build, release.Build)
		}
		_, err = fmt.Fprintf(out, "Installed Telegram %s (%s) :-)\n", updated.version, updated.build)
	} else {
		_, err = fmt.Fprintf(out, "Updated Telegram to %s (%s) :-)\n", updated.version, updated.build)
	}
	return err
}

func findTelegram(ctx context.Context, path string) (telegramApp, error) {
	if path != "" {
		return readTelegramApp(ctx, path)
	}
	roots := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, "Applications"))
	}
	candidates := make(map[string]bool)
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil || path == root {
				return nil
			}
			name := strings.ToLower(entry.Name())
			if strings.HasPrefix(name, ".") && entry.IsDir() {
				return filepath.SkipDir
			}
			if strings.HasSuffix(name, ".app") {
				if strings.Contains(name, "telegram") {
					candidates[path] = true
				}
				if entry.IsDir() {
					return filepath.SkipDir
				}
			}
			return nil
		})
	}
	spotlight, err := exec.CommandContext(ctx, "/usr/bin/mdfind", "-0", "kMDItemCFBundleIdentifier == 'ru.keepcoder.Telegram'").Output()
	if err == nil {
		for _, path := range strings.Split(string(spotlight), "\x00") {
			if path != "" {
				candidates[path] = true
			}
		}
	}
	var newest telegramApp
	for path := range candidates {
		app, err := readTelegramApp(ctx, path)
		if err != nil {
			continue
		}
		if newest.path == "" {
			newest = app
			continue
		}
		order := compareTelegram(app.version, app.build, newest.version, newest.build)
		if order > 0 || (order == 0 && app.path < newest.path) {
			newest = app
		}
	}
	if err := ctx.Err(); err != nil {
		return telegramApp{}, err
	}
	if newest.path == "" {
		return telegramApp{}, errors.New("Telegram for macOS was not found (use --app to specify its path)")
	}
	return newest, nil
}

func readTelegramApp(ctx context.Context, path string) (telegramApp, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return telegramApp{}, err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return telegramApp{}, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".app") {
		return telegramApp{}, fmt.Errorf("%q is not an app bundle", path)
	}
	var info telegramPlist
	data, err := macCommand(ctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", "--", filepath.Join(path, "Contents", "Info.plist"))
	if err != nil {
		return telegramApp{}, err
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return telegramApp{}, fmt.Errorf("read app metadata: %w", err)
	}
	if info.ID != telegramID || info.Executable != "Telegram" {
		return telegramApp{}, fmt.Errorf("%q is not the native Telegram for macOS app", path)
	}
	if _, err := parseVersion(info.Version); err != nil || !digits.MatchString(info.Build) {
		return telegramApp{}, fmt.Errorf("invalid Telegram version or build in %q", path)
	}
	executable := filepath.Join(path, "Contents", "MacOS", info.Executable)
	stat, err := os.Stat(executable)
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm()&0111 == 0 {
		return telegramApp{}, fmt.Errorf("Telegram executable is missing or not executable in %q", path)
	}
	return telegramApp{path, info.Version, info.Build, info}, nil
}

func telegramChannel(info telegramPlist, path string) (string, error) {
	source := strings.ToLower(strings.TrimSpace(info.Source))
	flavor := strings.ToLower(strings.TrimSpace(info.Flavor))
	_, receipt := os.Stat(filepath.Join(path, "Contents", "_MASReceipt", "receipt"))
	if receipt == nil || source == "appstore" || source == "app_store" || source == "mas" ||
		flavor == "appstore" || flavor == "mas" {
		return "", errors.New("this Telegram copy uses the Mac App Store; update it from the App Store")
	}
	var stable, beta bool
	feed, err := url.Parse(info.Feed)
	if info.Feed != "" {
		if err != nil || !officialTelegramURL(feed) {
			return "", errors.New("Telegram has an unrecognized update feed")
		}
		stable = feed.Path == "/updates/versions.xml"
		beta = feed.Path == "/beta/versions.xml"
		if !stable && !beta {
			return "", errors.New("Telegram has an unrecognized update feed")
		}
	}
	stable = stable || source == "stable" || flavor == "stable"
	beta = beta || source == "beta" || flavor == "beta"
	switch {
	case stable && beta:
		return "", errors.New("Telegram has conflicting stable and beta metadata")
	case stable:
		return "stable", nil
	case beta:
		return "beta", nil
	default:
		return "", errors.New("could not identify the Telegram update channel")
	}
}

func compareTelegram(version, build, otherVersion, otherBuild string) int {
	a, _ := parseVersion(version)
	b, _ := parseVersion(otherVersion)
	if order := a.compare(b); order != 0 {
		return order
	}
	return compareNumber(build, otherBuild)
}

func officialTelegramURL(address *url.URL) bool {
	return address.Scheme == "https" && address.User == nil &&
		(address.Host == "mac-updates.telegram.org" || address.Host == "osx.telegram.org")
}

func telegramRequest(ctx context.Context, address string, duration time.Duration) (*http.Response, error) {
	client := &http.Client{Timeout: duration, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !officialTelegramURL(req.URL) {
			return errors.New("Telegram redirected outside the official update servers")
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LoomStoreCLI/"+version)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("Telegram update server returned HTTP %d", res.StatusCode)
	}
	return res, nil
}

func latestTelegram(ctx context.Context, channel string) (telegramRelease, error) {
	releases, err := fetchTelegramReleases(ctx, channel)
	if err != nil {
		return telegramRelease{}, err
	}
	return releases[0], nil
}

func fetchTelegramReleases(ctx context.Context, channel string) ([]telegramRelease, error) {
	address := telegramStable
	if channel == "beta" {
		address = telegramBeta
	}
	res, err := telegramRequest(ctx, address, 20*time.Second)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return parseTelegramFeed(res.Body, channel)
}

func parseTelegramFeed(body io.Reader, channel string) ([]telegramRelease, error) {
	var rss struct {
		Items []struct {
			Description string          `xml:"description"`
			Release     telegramRelease `xml:"enclosure"`
		} `xml:"channel>item"`
	}
	if err := xml.NewDecoder(io.LimitReader(body, 8<<20)).Decode(&rss); err != nil {
		return nil, fmt.Errorf("decode Telegram update feed: %w", err)
	}
	directory := "updates"
	if channel == "beta" {
		directory = "beta"
	}
	var releases []telegramRelease
	seen := make(map[string]bool)
	for _, entry := range rss.Items {
		item := entry.Release
		asset, err := url.Parse(item.URL)
		if err != nil || !officialTelegramURL(asset) || !strings.HasPrefix(asset.Path, "/"+directory+"/") ||
			!strings.HasSuffix(asset.Path, ".app.zip") || item.Environment != directory || item.Forbidden ||
			item.Length < 1 || item.Length > maxTelegramZIP || !digits.MatchString(item.Build) {
			continue
		}
		if _, err := parseVersion(item.Version); err != nil {
			continue
		}
		signature, err := base64.StdEncoding.DecodeString(item.Signature)
		if err != nil || len(signature) != ed25519.SignatureSize {
			continue
		}
		if !seen[item.Build] {
			seen[item.Build] = true
			item.Notes = entry.Description
			releases = append(releases, item)
		}
	}
	if len(releases) == 0 {
		return nil, fmt.Errorf("no signed %s Telegram packages found in its update feed", channel)
	}
	sort.SliceStable(releases, func(i, j int) bool {
		a, b := releases[i], releases[j]
		return compareTelegram(a.Version, a.Build, b.Version, b.Build) > 0
	})
	return releases, nil
}
