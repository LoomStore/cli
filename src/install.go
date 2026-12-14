package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const pathExport = `export PATH="$HOME/.local/bin:$PATH"`

func runInstall(args []string, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	flags.SetOutput(stderr)
	customDir := flags.String("bin-dir", "", "install to this directory without editing shell startup files")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("install takes no positional arguments")
	}
	source, err := os.Executable()
	if err != nil {
		return err
	}
	source, err = filepath.EvalSymlinks(source)
	if err != nil {
		return err
	}
	keg := filepath.Dir(filepath.Dir(source))
	if _, err := os.Stat(filepath.Join(keg, "INSTALL_RECEIPT.json")); err == nil {
		_, err = fmt.Fprintln(out, "Homebrew already manages loomstore and its loom alias.")
		return err
	}

	dir := *customDir
	var config string
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(home, ".local", "bin")
		config = shellConfig(home, filepath.Base(os.Getenv("SHELL")))
	}
	if err := installCommands(source, dir); err != nil {
		return err
	}
	fmt.Fprintf(out, "Installed loomstore and its loom alias in %s.\n", dir)
	if *customDir != "" {
		return nil
	}
	if config == "" {
		fmt.Fprintf(out, "Add %s to your shell's PATH.\n", dir)
		return nil
	}
	if err := addShellPath(config); err != nil {
		return fmt.Errorf("commands installed, but could not update PATH in %q: %w", config, err)
	}
	_, err = fmt.Fprintln(out, "Open a new terminal to use loomstore or loom from any folder.")
	return err
}

func installCommands(source, dir string) error {
	dst := filepath.Join(dir, "loomstore")
	alias := filepath.Join(dir, "loom")
	target, err := os.Readlink(alias)
	switch {
	case err == nil && target == "loomstore":
	case errors.Is(err, os.ErrNotExist):
	default:
		return fmt.Errorf("cannot install loom alias: %q is already in use", alias)
	}

	srcInfo, err := os.Stat(source)
	if err != nil {
		return err
	}
	dstInfo, err := os.Lstat(dst)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if dstInfo != nil && !dstInfo.Mode().IsRegular() {
		return fmt.Errorf("cannot replace %q: it is not a regular file", dst)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if dstInfo == nil || !os.SameFile(srcInfo, dstInfo) {
		if err := copyExecutable(source, dst); err != nil {
			return err
		}
	}
	if target == "" {
		if err := os.Symlink("loomstore", alias); err != nil {
			// A simultaneous install may have created the same alias.
			if link, _ := os.Readlink(alias); link != "loomstore" {
				return err
			}
		}
	}
	return nil
}

func copyExecutable(source, dst string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	file, err := os.CreateTemp(filepath.Dir(dst), ".loomstore-install-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := io.Copy(file, input); err != nil {
		return err
	}
	if err := file.Chmod(0755); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), dst)
}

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
