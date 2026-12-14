package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+$`)

func startUpdateCheck(ctx context.Context, args []string) <-chan string {
	if runtime.GOOS != "darwin" || defaultEnv != "prod" || !repositoryPattern.MatchString(releaseRepo) ||
		os.Getenv("LOOMSTORE_NO_UPDATE_CHECK") == "1" || len(args) == 0 {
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
	result := make(chan string, 1)
	go func() {
		executable, err := os.Executable()
		if err != nil {
			result <- ""
			return
		}
		if resolved, err := filepath.EvalSymlinks(executable); err == nil {
			executable = resolved
		}
		result <- updateNotice(ctx, &http.Client{Timeout: 1500 * time.Millisecond}, &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 || !githubDownloadHost(req.URL) {
				return fmt.Errorf("unexpected GitHub release redirect")
			}
			return nil
		}}, releaseRepo, executable)
	}()
	return result
}

func updateNotice(ctx context.Context, client, downloader *http.Client, repo, executable string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.github.com/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var release struct {
		Tag string `json:"tag_name"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&release) != nil {
		return ""
	}
	latest, err := parseVersion(release.Tag)
	current, currentErr := parseVersion(version)
	if err != nil || currentErr != nil || latest.compare(current) <= 0 {
		return ""
	}
	// Homebrew writes a receipt next to the bin directory in each installed keg.
	keg := filepath.Dir(filepath.Dir(executable))
	if _, err := os.Stat(filepath.Join(keg, "INSTALL_RECEIPT.json")); err == nil {
		return fmt.Sprintf("\nLoomStore CLI %s is ready :-) Run brew upgrade loomstore/cli/loomstore.", release.Tag)
	}
	asset := "loomstore-darwin-" + runtime.GOARCH
	base := "https://github.com/" + repo + "/releases/download/" + url.PathEscape(release.Tag) + "/"
	if err := installUpdate(ctx, downloader, base, asset, executable); err != nil {
		return fmt.Sprintf("\nLoomStore CLI %s is out, but I couldn’t install it :-(\nDetails: %v", release.Tag, err)
	}
	return fmt.Sprintf("\nLoomStore CLI updated to %s :-) You’ll use the new version next time.", release.Tag)
}

func releaseFile(ctx context.Context, client *http.Client, address string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("GitHub release download returned HTTP %d", res.StatusCode)
	}
	return res, nil
}

func installUpdate(ctx context.Context, client *http.Client, base, asset, executable string) error {
	checksums, err := releaseFile(ctx, client, base+"checksums.txt")
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(checksums.Body, 64<<10))
	checksums.Body.Close()
	if err != nil {
		return err
	}
	var expected string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == asset {
			expected = fields[0]
			break
		}
	}
	digest, err := hex.DecodeString(expected)
	if err != nil || len(digest) != sha256.Size {
		return fmt.Errorf("release checksum missing or invalid for %s", asset)
	}

	tmp, err := os.CreateTemp(filepath.Dir(executable), ".loomstore-update-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	res, err := releaseFile(ctx, client, base+asset)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	hash := sha256.New()
	const maxCLIUpdate = 64 << 20
	n, err := copyTransfer(ctx, io.MultiWriter(tmp, hash), io.LimitReader(res.Body, maxCLIUpdate+1), asset, res.ContentLength)
	if err != nil {
		return err
	}
	if n > maxCLIUpdate {
		return fmt.Errorf("LoomStore CLI update exceeds 64 MiB")
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected) {
		return fmt.Errorf("checksum mismatch for %s", asset)
	}
	if err := tmp.Chmod(0755); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), executable)
}
