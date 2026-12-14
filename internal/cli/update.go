package cli

import (
	"context"
	"loomstorecli/internal/github"
	"strings"
)

func (a App) StartUpdateCheck(ctx context.Context, args []string) <-chan string {
	if a.DefaultEnv != "prod" || len(args) == 0 {
		return nil
	}
	switch args[0] {
	case "search", "download", "outdated":
	default:
		return nil
	}
	for i, arg := range args[1:] {
		switch strings.TrimLeft(arg, "-") {
		case "h", "help", "env=local":
			return nil
		case "env":
			if i+2 < len(args) && args[i+2] == "local" {
				return nil
			}
		}
	}
	return (github.Checker{Repository: a.ReleaseRepo, Version: a.Version}).Start(ctx)
}
