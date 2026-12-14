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
