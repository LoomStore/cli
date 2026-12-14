package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"loomstorecli/internal/github"
	"loomstorecli/internal/transfer"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
)

func (c *Client) artifactURL(item Addon) (*url.URL, error) {
	if c.env == "prod" && item.GitHubURL != "" {
		address, err := url.Parse(item.GitHubURL)
		if err != nil || !github.IsDownloadHost(address) {
			return nil, fmt.Errorf("invalid GitHub artifact URL for %q", item.Slug)
		}
		return address, nil
	}
	if item.SourceURL != "" {
		address, err := c.origin.Parse(item.SourceURL)
		if err != nil || !c.sameOrigin(address) || address.Path != catalogPath+"/"+item.Slug+"/source" {
			return nil, fmt.Errorf("invalid LoomStore artifact URL for %q", item.Slug)
		}
		return address, nil
	}
	if item.GitHubURL != "" {
		return nil, fmt.Errorf("%q is hosted on GitHub and requires --env prod to download", item.Slug)
	}
	return nil, fmt.Errorf("no downloadable artifact is published for %q", item.Slug)
}

func (c *Client) Download(ctx context.Context, slug, dir string) (string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("open output directory: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("output path %q is not a directory", dir)
	}
	item, err := c.detail(ctx, slug)
	if err != nil {
		return "", err
	}
	address, err := c.artifactURL(item)
	if err != nil {
		return "", err
	}
	res, err := c.get(ctx, address, "application/octet-stream, */*;q=0.8")
	if StatusIs(err, http.StatusNotFound) || StatusIs(err, http.StatusGone) {
		return "", fmt.Errorf("the published artifact for %q is no longer available (%w)", slug, err)
	}
	if err != nil {
		return "", fmt.Errorf("download %q: %w", slug, err)
	}
	defer res.Body.Close()
	mediaType, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if mediaType == "text/html" {
		return "", fmt.Errorf("download %q returned an HTML page", slug)
	}

	// Go ServeContent supplies a filename. Raw GitHub files may only have one in their URL.
	name, err := artifactFilename(res.Header.Get("Content-Disposition"), address, c.sameOrigin(address))
	if err != nil {
		return "", fmt.Errorf("download %q: %w", slug, err)
	}
	return saveArtifact(ctx, dir, name, res.Body, res.ContentLength)
}

func artifactFilename(header string, address *url.URL, hosted bool) (string, error) {
	var name string
	if header != "" {
		_, params, err := mime.ParseMediaType(header)
		if err != nil {
			return "", fmt.Errorf("invalid artifact Content-Disposition: %w", err)
		}
		name = params["filename"]
	}
	if name == "" && !hosted {
		name = path.Base(address.Path)
	}
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\:") ||
		strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", errors.New("missing or unsafe artifact filename")
	}
	return name, nil
}

func saveArtifact(ctx context.Context, dir, name string, body io.Reader, length int64) (string, error) {
	dst := filepath.Join(dir, name)
	tmp, err := os.CreateTemp(dir, ".loomstore-*")
	if err != nil {
		return "", fmt.Errorf("create temporary download: %w", err)
	}
	defer os.Remove(tmp.Name())

	written, copyErr := transfer.Copy(ctx, tmp, body, name, length)
	closeErr := tmp.Close()
	if copyErr != nil {
		return "", fmt.Errorf("save artifact: %w", copyErr)
	}
	if closeErr != nil {
		return "", fmt.Errorf("close artifact: %w", closeErr)
	}
	if written == 0 || (length >= 0 && written != length) {
		return "", errors.New("artifact download is empty or incomplete")
	}

	// Publishing a hard link is atomic and refuses to replace an existing path.
	if err := os.Link(tmp.Name(), dst); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("destination %q already exists", dst)
		}
		return "", fmt.Errorf("publish artifact in %q: %w", dir, err)
	}
	return dst, nil
}
