package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"loomstorecli/internal/github"
	"net/http"
	"net/url"
	"regexp"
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

type Addon struct {
	Slug      string `json:"slug"`
	Type      string `json:"type"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	SourceURL string `json:"sourceUrl"`
	GitHubURL string `json:"githubDownloadUrl"`
}

type catalogPage struct {
	Items      []Addon `json:"items"`
	NextOffset *int    `json:"nextOffset"`
}

type Client struct {
	env     string
	version string
	origin  *url.URL
	http    *http.Client
}

func NewClient(env, version string) (*Client, error) {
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
	c := &Client{env: env, version: version, origin: origin}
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
			if c.env == "prod" && github.IsDownloadHost(start) && github.IsDownloadHost(req.URL) {
				return nil
			}
			return fmt.Errorf("redirect outside the allowed origins for %s", c.env)
		},
	}
	return c, nil
}

func (c *Client) sameOrigin(u *url.URL) bool {
	return u.Scheme == c.origin.Scheme && u.Host == c.origin.Host && u.User == nil
}

type StatusError struct {
	Code       int
	RetryAfter string
}

func (e *StatusError) Error() string {
	message := fmt.Sprintf("HTTP %d %s", e.Code, http.StatusText(e.Code))
	if e.Code == http.StatusTooManyRequests && e.RetryAfter != "" {
		message += fmt.Sprintf(" (Retry-After %q)", e.RetryAfter)
	}
	return message
}

func StatusIs(err error, code int) bool {
	var status *StatusError
	return errors.As(err, &status) && status.Code == code
}

func (c *Client) get(ctx context.Context, address *url.URL, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "LoomStoreCLI/"+c.version)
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
		return nil, &StatusError{Code: res.StatusCode, RetryAfter: res.Header.Get("Retry-After")}
	}
	return res, nil
}

func (c *Client) readJSON(ctx context.Context, path string, query url.Values, dst any) error {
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

func (c *Client) Search(ctx context.Context, query, kind, lang string, limit int) ([]Addon, error) {
	params := url.Values{"lang": {lang}, "type": {kind}, "q": {query}}
	var matches []Addon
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
			if !ValidSlug(item.Slug) || (item.Type != "plugin" && item.Type != "design") {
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

func (c *Client) detail(ctx context.Context, slug string) (Addon, error) {
	var item Addon
	err := c.readJSON(ctx, catalogPath+"/"+slug, url.Values{"lang": {"en"}}, &item)
	if StatusIs(err, http.StatusNotFound) {
		return Addon{}, fmt.Errorf("add-on %q was not found", slug)
	}
	if err != nil {
		return Addon{}, fmt.Errorf("read add-on %q: %w", slug, err)
	}
	if item.Slug != slug || (item.Type != "plugin" && item.Type != "design") {
		return Addon{}, fmt.Errorf("catalog returned invalid metadata for %q", slug)
	}
	return item, nil
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:[-_][a-z0-9]+)*$`)

func ValidSlug(slug string) bool {
	return len(slug) <= 80 && slugPattern.MatchString(slug)
}
