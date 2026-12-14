package install

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const pathExport = `export PATH="$HOME/.local/bin:$PATH"`

func shellConfig(home, shell string) string {
	switch shell {
	case "zsh":
		dir := os.Getenv("ZDOTDIR")
		if dir == "" {
			dir = home
		}
		return filepath.Join(dir, ".zshrc")
	case "bash":
		for _, name := range []string{".bash_profile", ".bash_login", ".profile"} {
			path := filepath.Join(home, name)
			if _, err := os.Stat(path); err == nil {
				return path
			}
		}
		return filepath.Join(home, ".bash_profile")
	}
	return ""
}

func addShellPath(path string) error {
	info, err := os.Stat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if info != nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("expected a regular shell startup file")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.TrimSpace(line) == pathExport {
				return nil
			}
		}
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(file, "\n# LoomStore CLI\n%s\n", pathExport)
	return errors.Join(err, file.Close())
}
