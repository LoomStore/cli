package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	localOrigin   = "http://127.0.0.1:3002"
	prodOrigin    = "https://loomstore.com"
	catalogPath   = "/api/v1/plugins"
	maxJSONSize   = 16 << 20
	maxPageSize   = 50
	maxPageOffset = 100000
)

type addon struct {
	Slug      string `json:"slug"`
	Type      string `json:"type"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	SourceURL string `json:"sourceUrl"`
	GitHubURL string `json:"githubDownloadUrl"`
}

type catalogPage struct {
	Items      []addon `json:"items"`
	NextOffset *int    `json:"nextOffset"`
}

type catalogClient struct {
	env    string
	origin *url.URL
	http   *http.Client
}

func newCatalogClient(env string) (*catalogClient, error) {
	var address string
	switch env {
	case "local":
		address = localOrigin
	case "prod":
		address = prodOrigin
	default:
		return nil, fmt.Errorf("unknown environment %q (use local or prod)", env)
	}
	origin, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if env == "local" {
		transport.Proxy = nil
	}
	c := &catalogClient{env: env, origin: origin}
	c.http = &http.Client{
		Transport: transport,
		Timeout:   2 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			start := via[0].URL
			if c.sameOrigin(start) && c.sameOrigin(req.URL) {
				return nil
			}
			if c.env == "prod" && githubDownloadHost(start) && githubDownloadHost(req.URL) {
				return nil
			}
			return fmt.Errorf("redirect outside the allowed origins for %s", c.env)
		},
	}
	return c, nil
}

func (c *catalogClient) sameOrigin(u *url.URL) bool {
	return u.Scheme == c.origin.Scheme && u.Host == c.origin.Host && u.User == nil
}

func githubDownloadHost(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil {
		return false
	}
	switch u.Host {
	case "github.com", "codeload.github.com", "raw.githubusercontent.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return true
	}
	return false
}

type httpStatusError struct {
	code       int
	retryAfter string
}

func (e *httpStatusError) Error() string {
	message := fmt.Sprintf("HTTP %d %s", e.code, http.StatusText(e.code))
	if e.code == http.StatusTooManyRequests && e.retryAfter != "" {
		message += fmt.Sprintf(" (Retry-After %q)", e.retryAfter)
	}
	return message
}

func statusIs(err error, code int) bool {
	var status *httpStatusError
	return errors.As(err, &status) && status.code == code
}

func (c *catalogClient) get(ctx context.Context, address *url.URL, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "LoomStoreCLI/"+version)
	res, err := c.http.Do(req)
	if err != nil {
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			err = requestErr.Err
		}
		return nil, fmt.Errorf("%s request to %s: %w", c.env, address.Host, err)
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, &httpStatusError{code: res.StatusCode, retryAfter: res.Header.Get("Retry-After")}
	}
	return res, nil
}

func (c *catalogClient) readJSON(ctx context.Context, path string, query url.Values, dst any) error {
	address := c.origin.ResolveReference(&url.URL{Path: path, RawQuery: query.Encode()})
	res, err := c.get(ctx, address, "application/json")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxJSONSize+1))
	if err != nil {
		return fmt.Errorf("read catalog response: %w", err)
	}
	if len(data) > maxJSONSize {
		return errors.New("catalog response exceeds 16 MiB")
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("decode catalog response: %w", err)
	}
	return nil
}

func (c *catalogClient) search(ctx context.Context, query, kind, lang string, limit int) ([]addon, error) {
	params := url.Values{"lang": {lang}, "type": {kind}, "q": {query}}
	var matches []addon
	offset := 0
	for len(matches) < limit {
		pageLimit := min(maxPageSize, limit-len(matches))
		params.Set("limit", strconv.Itoa(pageLimit))
		params.Set("offset", strconv.Itoa(offset))

		var page catalogPage
		if err := c.readJSON(ctx, catalogPath, params, &page); err != nil {
			return nil, fmt.Errorf("search catalog: %w", err)
		}
		if page.Items == nil || len(page.Items) > pageLimit {
			return nil, errors.New("catalog returned an invalid result page")
		}
		for _, item := range page.Items {
			if !validSlug(item.Slug) || (item.Type != "plugin" && item.Type != "design") {
				return nil, errors.New("catalog returned an invalid add-on")
			}
		}
		matches = append(matches, page.Items...)
		if page.NextOffset == nil || len(matches) == limit {
			break
		}
		if *page.NextOffset <= offset || *page.NextOffset > maxPageOffset {
			return nil, errors.New("catalog returned an invalid next offset")
		}
		offset = *page.NextOffset
	}
	return matches, nil
}

func (c *catalogClient) detail(ctx context.Context, slug string) (addon, error) {
	var item addon
	err := c.readJSON(ctx, catalogPath+"/"+slug, url.Values{"lang": {"en"}}, &item)
	if statusIs(err, http.StatusNotFound) {
		return addon{}, fmt.Errorf("add-on %q was not found", slug)
	}
	if err != nil {
		return addon{}, fmt.Errorf("read add-on %q: %w", slug, err)
	}
	if item.Slug != slug || (item.Type != "plugin" && item.Type != "design") {
		return addon{}, fmt.Errorf("catalog returned invalid metadata for %q", slug)
	}
	return item, nil
}
