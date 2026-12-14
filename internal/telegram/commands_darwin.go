package telegram

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"loomstorecli/internal/terminal"
	versions "loomstorecli/internal/version"
)

func (s Service) Prepare(ctx context.Context, args []string, out, stderr io.Writer) (*Plan, error) {
	if args[0] == "rollback-telegram" {
		return s.prepareRollback(ctx, args[1:], out, stderr)
	}
	return s.prepareUpdate(ctx, args[1:], out, stderr)
}

func (s Service) prepareUpdate(ctx context.Context, args []string, out, stderr io.Writer) (*Plan, error) {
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
	app, channel, err := inspectTelegram(ctx, *path)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(out, "Telegram %s (%s), %s — %s\n", app.version, app.build, channel, app.path)
	latest, err := s.latestRelease(ctx, channel)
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
	return s.planInstall(app, channel, latest, false), nil
}

func (s Service) prepareRollback(ctx context.Context, args []string, out, stderr io.Writer) (*Plan, error) {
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
	app, channel, releases, err := s.availableReleases(ctx, *path)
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
		if link := ArchivesChannelURL(channel); link != "" {
			fmt.Fprintf(out, "\nFind older Telegram builds in the official %s channel | %s\n", channel, link)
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
	return s.planInstall(app, channel, release, true), nil
}

func inspectTelegram(ctx context.Context, path string) (telegramApp, string, error) {
	app, err := findTelegram(ctx, path)
	if err != nil {
		return telegramApp{}, "", err
	}
	channel, err := telegramChannel(app.info, app.path)
	return app, channel, err
}

func (s Service) availableReleases(ctx context.Context, path string) (telegramApp, string, []telegramRelease, error) {
	app, channel, err := inspectTelegram(ctx, path)
	if err != nil {
		return telegramApp{}, "", nil, err
	}
	releases, err := s.fetchReleases(ctx, channel)
	return app, channel, releases, err
}

func (s Service) Choices(ctx context.Context) ([]Choice, error) {
	app, channel, releases, err := s.availableReleases(ctx, "")
	if err != nil {
		return nil, err
	}
	var choices []Choice
	for _, release := range releases {
		if release.Build != app.build {
			choices = append(choices, Choice{Version: release.Version, Build: release.Build, Channel: channel, Path: app.path})
		}
	}
	if len(choices) == 0 {
		return nil, fmt.Errorf("Telegram lists no other builds on the %s channel", channel)
	}
	return choices, nil
}

func selectTelegramRelease(releases []telegramRelease, value string) (telegramRelease, error) {
	if versions.IsNumber(value) {
		for _, release := range releases {
			if release.Build == value {
				return release, nil
			}
		}
	} else if target, err := versions.Parse(value); err == nil {
		for _, release := range releases {
			version, _ := versions.Parse(release.Version)
			if target.Compare(version) == 0 {
				return release, nil
			}
		}
	}
	return telegramRelease{}, fmt.Errorf("Telegram build or version %q is unavailable in this channel; see rollback-telegram --list", value)
}

func (s Service) planInstall(app telegramApp, channel string, release telegramRelease, exact bool) *Plan {
	notes := telegramNotes(release.Notes)
	if notes == "" {
		notes = "No release notes were published for this build."
	}
	return &Plan{
		Preview: fmt.Sprintf("%s\n%s (%s) → %s (%s) [%s]\n\nWhat's in this build\n%s\n\nTelegram will close during installation if it is running.",
			terminal.PlainText(app.path), app.version, app.build, release.Version, release.Build, channel, notes),
		Apply: func(ctx context.Context, out io.Writer) error {
			return s.installRelease(ctx, app, channel, release, exact, out)
		},
	}
}

func (s Service) installRelease(ctx context.Context, app telegramApp, channel string, release telegramRelease, exact bool, out io.Writer) error {
	if err := s.updateApp(ctx, app, channel, release, exact, out); err != nil {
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
