package telegram

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	versions "loomstorecli/internal/version"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	telegramStable   = "https://osx.telegram.org/updates/versions.xml"
	telegramBeta     = "https://mac-updates.telegram.org/beta/versions.xml"
	sparkleNamespace = "http://www.andymatuschak.org/xml-namespaces/sparkle"
	maxTelegramZIP   = 512 << 20
)

type telegramRelease struct {
	Notes       string `xml:"-"`
	Version     string `xml:"http://www.andymatuschak.org/xml-namespaces/sparkle shortVersionString,attr"`
	Build       string `xml:"http://www.andymatuschak.org/xml-namespaces/sparkle version,attr"`
	Signature   string `xml:"http://www.andymatuschak.org/xml-namespaces/sparkle edSignature,attr"`
	URL         string `xml:"url,attr"`
	Length      int64  `xml:"length,attr"`
	Environment string `xml:"environment,attr"`
	Forbidden   bool   `xml:"forbidden,attr"`
}

func compareTelegram(version, build, otherVersion, otherBuild string) int {
	a, _ := versions.Parse(version)
	b, _ := versions.Parse(otherVersion)
	if order := a.Compare(b); order != 0 {
		return order
	}
	return versions.CompareNumber(build, otherBuild)
}

func officialTelegramURL(address *url.URL) bool {
	return address.Scheme == "https" && address.User == nil &&
		(address.Host == "mac-updates.telegram.org" || address.Host == "osx.telegram.org")
}

func (s Service) request(ctx context.Context, address string, duration time.Duration) (*http.Response, error) {
	client := &http.Client{Timeout: duration, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !officialTelegramURL(req.URL) {
			return errors.New("Telegram redirected outside the official update servers")
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LoomStoreCLI/"+s.Version)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("Telegram update server returned HTTP %d", res.StatusCode)
	}
	return res, nil
}

func (s Service) latestRelease(ctx context.Context, channel string) (telegramRelease, error) {
	releases, err := s.fetchReleases(ctx, channel)
	if err != nil {
		return telegramRelease{}, err
	}
	return releases[0], nil
}

func (s Service) fetchReleases(ctx context.Context, channel string) ([]telegramRelease, error) {
	address := telegramStable
	if channel == "beta" {
		address = telegramBeta
	}
	res, err := s.request(ctx, address, 20*time.Second)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return parseTelegramFeed(res.Body, channel)
}

func parseTelegramFeed(body io.Reader, channel string) ([]telegramRelease, error) {
	var rss struct {
		Items []struct {
			Description string          `xml:"description"`
			Release     telegramRelease `xml:"enclosure"`
		} `xml:"channel>item"`
	}
	if err := xml.NewDecoder(io.LimitReader(body, 8<<20)).Decode(&rss); err != nil {
		return nil, fmt.Errorf("decode Telegram update feed: %w", err)
	}
	directory := "updates"
	if channel == "beta" {
		directory = "beta"
	}
	var releases []telegramRelease
	seen := make(map[string]bool)
	for _, entry := range rss.Items {
		item := entry.Release
		asset, err := url.Parse(item.URL)
		if err != nil || !officialTelegramURL(asset) || !strings.HasPrefix(asset.Path, "/"+directory+"/") ||
			!strings.HasSuffix(asset.Path, ".app.zip") || item.Environment != directory || item.Forbidden ||
			item.Length < 1 || item.Length > maxTelegramZIP || !versions.IsNumber(item.Build) {
			continue
		}
		if _, err := versions.Parse(item.Version); err != nil {
			continue
		}
		signature, err := base64.StdEncoding.DecodeString(item.Signature)
		if err != nil || len(signature) != ed25519.SignatureSize {
			continue
		}
		if !seen[item.Build] {
			seen[item.Build] = true
			item.Notes = entry.Description
			releases = append(releases, item)
		}
	}
	if len(releases) == 0 {
		return nil, fmt.Errorf("no signed %s Telegram packages found in its update feed", channel)
	}
	sort.SliceStable(releases, func(i, j int) bool {
		a, b := releases[i], releases[j]
		return compareTelegram(a.Version, a.Build, b.Version, b.Build) > 0
	})
	return releases, nil
}
