package telegram

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"loomstorecli/internal/install"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestTelegramChannel(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name, want string
		info       telegramPlist
	}{
		{"stable feed", "stable", telegramPlist{Feed: "https://osx.telegram.org/updates/versions.xml"}},
		{"beta agrees", "beta", telegramPlist{Source: "BETA", Feed: telegramBeta, Flavor: "beta"}},
		{"conflict", "", telegramPlist{Source: "BETA", Feed: telegramStable}},
		{"foreign host", "", telegramPlist{Source: "BETA", Feed: "https://example.com/beta/versions.xml"}},
		{"unknown", "", telegramPlist{}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			channel, err := telegramChannel(test.info, dir)
			if channel != test.want || (err != nil) != (test.want == "") {
				t.Fatalf("channel = %q, err = %v", channel, err)
			}
		})
	}
	receipt := filepath.Join(dir, "Contents", "_MASReceipt")
	if err := os.MkdirAll(receipt, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(receipt, "receipt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := telegramChannel(telegramPlist{Feed: telegramStable}, dir); err == nil || !strings.Contains(err.Error(), "App Store") {
		t.Fatalf("expected Mac App Store error, got %v", err)
	}
}

func TestTelegramFeedKeepsChannelAndPicksNewestBuild(t *testing.T) {
	signature := base64.StdEncoding.EncodeToString(make([]byte, 64))
	item := func(directory, host, version, build string, forbidden bool) string {
		return fmt.Sprintf(`<item><description>Notes for build %s&lt;br&gt;A &amp;amp; B</description><enclosure sparkle:version="%s" sparkle:shortVersionString="%s" sparkle:edSignature="%s" url="https://%s/%s/Telegram.app.zip" length="100" environment="%s" forbidden="%t"/></item>`,
			build, build, version, signature, host, directory, directory, forbidden)
	}
	feed := `<rss xmlns:sparkle="` + sparkleNamespace + `"><channel>` +
		item("updates", "osx.telegram.org", "13.9.9", "999", false) +
		item("beta", "mac-updates.telegram.org", "13.5.0", "9999", true) +
		item("beta", "example.com", "13.5.0", "9998", false) +
		item("beta", "mac-updates.telegram.org", "13.4.0", "998", false) +
		item("beta", "mac-updates.telegram.org", "13.5.0", "99", false) +
		item("beta", "mac-updates.telegram.org", "13.5.0", "100", false) +
		`</channel></rss>`
	beta, err := parseTelegramFeed(strings.NewReader(feed), "beta")
	if err != nil || len(beta) != 3 || beta[0].Build != "100" || telegramNotes(beta[0].Notes) != "Notes for build 100\nA & B" {
		t.Fatalf("beta release = %+v, %v", beta, err)
	}
	previous, err := selectTelegramRelease(beta, "99")
	if err != nil || previous.Build != "99" {
		t.Fatalf("previous beta build = %+v, %v", previous, err)
	}
	if _, err := selectTelegramRelease(beta, "999"); err == nil {
		t.Fatal("stable build was offered by the beta feed")
	}
	stable, err := parseTelegramFeed(strings.NewReader(feed), "stable")
	if err != nil || len(stable) != 1 || stable[0].Build != "999" {
		t.Fatalf("stable release = %+v, %v", stable, err)
	}
}

func TestStopTelegramOnlyStopsTheSelectedBundle(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	startHelper := func(name string) (string, <-chan struct{}) {
		t.Helper()
		app := filepath.Join(root, name)
		bin := filepath.Join(app, "Contents", "MacOS")
		if err := os.MkdirAll(bin, 0755); err != nil {
			t.Fatal(err)
		}
		helper := filepath.Join(bin, "helper")
		if err := install.CopyExecutable("/bin/sleep", helper); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(helper, "60")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			<-done
		})
		return app, done
	}
	selected, stopped := startHelper("Telegram Test.app")
	_, other := startHelper("Telegram Test Copy.app")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	wasOpen, err := stopTelegram(ctx, selected, io.Discard)
	if err != nil || wasOpen {
		t.Fatalf("stop headless helper: GUI open = %v, error = %v", wasOpen, err)
	}
	select {
	case <-stopped:
	case <-ctx.Done():
		t.Fatal("selected bundle helper was not stopped")
	}
	select {
	case <-other:
		t.Fatal("a different bundle's helper was stopped")
	default:
	}
}

func TestRetryTelegramFeed(t *testing.T) {
	for _, tc := range []struct {
		name                string
		failure             error
		failures, wantCalls int
		wantError           string
	}{
		{"connection reset then success", syscall.ECONNRESET, 1, 2, ""},
		{"persistent server failure", updateHTTPStatus(503), 4, 3, "after 3 attempts"},
		{"file not found", updateHTTPStatus(404), 1, 1, "HTTP 404"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			_, err := retryTelegramFeed(context.Background(), func() ([]telegramRelease, error) {
				calls++
				if calls <= tc.failures {
					return nil, tc.failure
				}
				return []telegramRelease{{Build: "123"}}, nil
			})
			if calls != tc.wantCalls || (tc.wantError == "" && err != nil) ||
				(tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError))) {
				t.Fatalf("got %d calls and error %v", calls, err)
			}
		})
	}
}

func TestRetryTelegramFeedStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	_, err := retryTelegramFeed(ctx, func() ([]telegramRelease, error) {
		calls++
		cancel()
		return nil, syscall.ECONNRESET
	})
	if calls != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("got %d calls and error %v", calls, err)
	}
}
