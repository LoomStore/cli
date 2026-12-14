package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"loomstorecli/internal/install"
	"loomstorecli/internal/transfer"
	"loomstorecli/internal/version"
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

type Checker struct {
	Repository string
	Version    string
}

func (c Checker) Start(ctx context.Context) <-chan string {
	if runtime.GOOS != "darwin" || !repositoryPattern.MatchString(c.Repository) ||
		os.Getenv("LOOMSTORE_NO_UPDATE_CHECK") == "1" {
		return nil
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
		result <- c.notice(ctx, &http.Client{Timeout: 1500 * time.Millisecond}, &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 || !IsDownloadHost(req.URL) {
				return fmt.Errorf("unexpected GitHub release redirect")
			}
			return nil
		}}, executable)
	}()
	return result
}

func (c Checker) notice(ctx context.Context, client, downloader *http.Client, executable string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.github.com/repos/"+c.Repository+"/releases/latest", nil)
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
	latest, err := version.Parse(release.Tag)
	current, currentErr := version.Parse(c.Version)
	if err != nil || currentErr != nil || latest.Compare(current) <= 0 {
		return ""
	}
	if install.HomebrewManaged(executable) {
		return fmt.Sprintf("\nLoomStore CLI %s is ready :-) Run brew upgrade loomstore/cli/loomstore.", release.Tag)
	}
	asset := "loomstore-darwin-" + runtime.GOARCH
	base := "https://github.com/" + c.Repository + "/releases/download/" + url.PathEscape(release.Tag) + "/"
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

	return install.ReplaceExecutable(executable, func(dst io.Writer) error {
		res, err := releaseFile(ctx, client, base+asset)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		hash := sha256.New()
		const maxCLIUpdate = 64 << 20
		n, err := transfer.Copy(ctx, io.MultiWriter(dst, hash), io.LimitReader(res.Body, maxCLIUpdate+1), asset, res.ContentLength)
		if err != nil {
			return err
		}
		if n > maxCLIUpdate {
			return fmt.Errorf("LoomStore CLI update exceeds 64 MiB")
		}
		if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected) {
			return fmt.Errorf("checksum mismatch for %s", asset)
		}
		return nil
	})
}
