//go:build !darwin

package telegram

import (
	"context"
	"errors"
	"io"
)

func (s Service) Prepare(_ context.Context, _ []string, _, _ io.Writer) (*Plan, error) {
	return nil, errors.New("installing Telegram builds is supported only on macOS")
}

func (s Service) Choices(_ context.Context) ([]Choice, error) {
	return nil, errors.New("rolling back Telegram is supported only on macOS")
}
