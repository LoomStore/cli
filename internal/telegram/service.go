package telegram

import (
	"context"
	"io"
)

type Service struct {
	Version string
}

type Choice struct {
	Version, Build, Channel, Path string
}

type Plan struct {
	Preview string
	Apply   func(context.Context, io.Writer) error
}

// ArchivesChannelURL returns the official Telegram channel for a release channel.
func ArchivesChannelURL(channel string) string {
	switch channel {
	case "stable":
		return "https://t.me/macos_stable_updates_files"
	case "beta":
		return "https://t.me/macos_beta_updates_files"
	default:
		return ""
	}
}
