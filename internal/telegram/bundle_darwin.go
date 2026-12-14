package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	versions "loomstorecli/internal/version"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const telegramID = "ru.keepcoder.Telegram"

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
	if _, err := versions.Parse(info.Version); err != nil || !versions.IsNumber(info.Build) {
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
