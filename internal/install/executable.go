package install

import (
	"io"
	"os"
	"path/filepath"
)

func CopyExecutable(source, dst string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	return ReplaceExecutable(dst, func(out io.Writer) error {
		_, err := io.Copy(out, input)
		return err
	})
}

func ReplaceExecutable(dst string, write func(io.Writer) error) error {
	file, err := os.CreateTemp(filepath.Dir(dst), ".loomstore-executable-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := write(file); err != nil {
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

func HomebrewManaged(executable string) bool {
	keg := filepath.Dir(filepath.Dir(executable))
	_, err := os.Stat(filepath.Join(keg, "INSTALL_RECEIPT.json"))
	return err == nil
}
