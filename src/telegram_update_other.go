//go:build !darwin

package main

import (
	"context"
	"errors"
	"io"
)

func prepareTelegramAction(_ context.Context, _ []string, _, _ io.Writer) (*telegramPlan, error) {
	return nil, errors.New("installing Telegram builds is supported only on macOS")
}

func loadTelegramChoices(_ context.Context) ([]telegramChoice, error) {
	return nil, errors.New("rolling back Telegram is supported only on macOS")
}
