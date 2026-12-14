package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func testResponse(req *http.Request, code int, body string) *http.Response {
	return &http.Response{
		StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req,
	}
}

func TestLocalRejectsExternalRedirect(t *testing.T) {
	client, err := newCatalogClient("local")
	if err != nil {
		t.Fatal(err)
	}
	for _, location := range []string{prodOrigin + catalogPath, "https://raw.githubusercontent.com/foo/bar/main/a.zip"} {
		t.Run(location, func(t *testing.T) {
			client.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host != "127.0.0.1:3002" {
					t.Fatalf("local mode attempted request to %s", req.URL.Host)
				}
				res := testResponse(req, http.StatusFound, "")
				res.Header.Set("Location", location)
				return res, nil
			})
			_, err := client.search(context.Background(), "", "all", "en", 20)
			if err == nil || !strings.Contains(err.Error(), "redirect outside") {
				t.Fatalf("search error = %v", err)
			}
		})
	}
}

func TestCatalogPagination(t *testing.T) {
	client, err := newCatalogClient("local")
	if err != nil {
		t.Fatal(err)
	}
	var offsets []string
	client.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		q := req.URL.Query()
		if req.URL.Path != catalogPath || q.Get("type") != "design" || q.Get("lang") != "ru" || q.Get("q") != "news & updates" {
			t.Fatalf("unexpected request %s", req.URL)
		}
		offset := q.Get("offset")
		offsets = append(offsets, offset)
		switch offset {
		case "0":
			return testResponse(req, 200, `{"items":[{"slug":"first","type":"design"}],"nextOffset":1}`), nil
		case "1":
			return testResponse(req, 200, `{"items":[{"slug":"second","type":"design"}],"nextOffset":null}`), nil
		default:
			t.Fatalf("unexpected offset %q", offset)
			return nil, nil
		}
	})
	items, err := client.search(context.Background(), "news & updates", "design", "ru", 60)
	if err != nil || len(items) != 2 || strings.Join(offsets, ",") != "0,1" {
		t.Fatalf("search = %v, %v, offsets %v", items, err, offsets)
	}
}

func TestDownloadAvailability(t *testing.T) {
	client, err := newCatalogClient("local")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, metadata, want string
	}{
		{"missing", `{"slug":"test","type":"design","sourceUrl":null}`, "no downloadable artifact"},
		{"external", `{"slug":"test","type":"plugin","githubDownloadUrl":"https://raw.githubusercontent.com/foo/bar/main/a.zip"}`, "requires --env prod"},
		{"stale", `{"slug":"test","type":"design","sourceUrl":"/api/v1/plugins/test/source"}`, "no longer available"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			client.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case localOrigin + catalogPath + "/test?lang=en":
					return testResponse(req, 200, test.metadata), nil
				case localOrigin + catalogPath + "/test/source":
					if test.name == "stale" {
						return testResponse(req, 404, ""), nil
					}
				}
				t.Fatalf("unexpected request %s", req.URL)
				return nil, nil
			})
			_, err := client.download(context.Background(), "test", dir)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("download error = %v", err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatalf("output directory = %v, %v", entries, err)
			}
		})
	}
}

func TestSaveArtifact(t *testing.T) {
	dir := t.TempDir()
	const name = "test.loom"
	if _, err := saveArtifact(context.Background(), dir, name, strings.NewReader("short"), 100); err == nil {
		t.Fatal("incomplete artifact accepted")
	}
	if _, err := saveArtifact(context.Background(), dir, name, strings.NewReader("original"), 8); err != nil {
		t.Fatal(err)
	}
	if _, err := saveArtifact(context.Background(), dir, name, strings.NewReader("other"), 5); err == nil {
		t.Fatal("existing artifact overwritten")
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(data) != "original" {
		t.Fatalf("saved artifact = %q, %v", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != name {
		t.Fatalf("output directory = %v, %v", entries, err)
	}
}

func TestVersionPrecedence(t *testing.T) {
	for _, test := range []struct {
		a, b string
		sign int
	}{
		{"v1.0", "1.0.0+build.2", 0},
		{"1.10.0", "1.9.9", 1},
		{"1.2.3-rc.2", "1.2.3-rc.10", -1},
		{"1.2.3-rc", "1.2.3-rc.1", -1},
		{"1.2.3-1", "1.2.3-alpha", -1},
		{"1.2.3", "1.2.3-rc.1", 1},
		{"18446744073709551616.0", "18446744073709551615.9", 1},
	} {
		t.Run(fmt.Sprintf("%s vs %s", test.a, test.b), func(t *testing.T) {
			a, aErr := parseVersion(test.a)
			b, bErr := parseVersion(test.b)
			result := a.compare(b)
			if aErr != nil || bErr != nil || (result > 0) != (test.sign > 0) || (result < 0) != (test.sign < 0) {
				t.Fatalf("comparison = %d (%v, %v), want sign %d", result, aErr, bErr, test.sign)
			}
		})
	}
	if _, err := parseVersion("latest"); err == nil {
		t.Fatal("non-version accepted")
	}
}

func TestOutdatedReportsUpdatesAndUnknownVersions(t *testing.T) {
	client, err := newCatalogClient("local")
	if err != nil {
		t.Fatal(err)
	}
	client.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case catalogPath + "/newer":
			return testResponse(req, 200, `{"slug":"newer","type":"design","version":"1.10"}`), nil
		case catalogPath + "/current":
			return testResponse(req, 200, `{"slug":"current","type":"plugin","version":"1.0"}`), nil
		case catalogPath + "/unknown":
			return testResponse(req, 200, `{"slug":"unknown","type":"plugin","version":"latest"}`), nil
		default:
			return testResponse(req, 404, ""), nil
		}
	})
	var out bytes.Buffer
	err = client.outdated(context.Background(), &out, []string{"newer=1.9", "current=v1.0.0", "unknown=0.1", "missing=0.1"})
	if err == nil || !strings.Contains(err.Error(), "unknown") || !strings.Contains(err.Error(), "missing") ||
		!strings.Contains(out.String(), "newer") || strings.Contains(out.String(), "current") {
		t.Fatalf("outdated = %q, %v", out.String(), err)
	}
}
