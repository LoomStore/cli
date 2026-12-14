package github

import (
	"context"
	"crypto/sha256"
	"fmt"
	"loomstorecli/internal/testhttp"
	"loomstorecli/internal/transfer"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestAutomaticUpdate(t *testing.T) {
	checker := Checker{Repository: "LoomStore/cli", Version: "0.1.0"}
	for _, test := range []struct {
		name, tag, artifact, want string
	}{
		{"newer", "v99.1.0", "new binary", "updated to"},
		{"corrupt", "v99.1.0", "bad binary", "checksum mismatch"},
		{"current", "v" + checker.Version, "", ""},
		{"unknown", "unknown", "", ""},
		{"homebrew", "v99.1.0", "", "brew upgrade loomstore/cli/loomstore"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			if test.name == "homebrew" {
				if err := os.WriteFile(filepath.Join(dir, "INSTALL_RECEIPT.json"), []byte("{}"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			bin := filepath.Join(dir, "bin")
			if err := os.Mkdir(bin, 0755); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(bin, "loomstore")
			if err := os.WriteFile(file, []byte("old binary"), 0755); err != nil {
				t.Fatal(err)
			}
			asset := "loomstore-darwin-" + runtime.GOARCH
			base := "https://github.com/LoomStore/cli/releases/download/" + test.tag + "/"
			client := &http.Client{Transport: testhttp.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case "https://api.github.com/repos/LoomStore/cli/releases/latest":
					return testhttp.Response(req, 200, fmt.Sprintf(`{"tag_name":%q}`, test.tag)), nil
				case base + "checksums.txt":
					if test.name == "homebrew" {
						t.Fatal("Homebrew install attempted a self-update")
					}
					return testhttp.Response(req, 200, fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("new binary")), asset)), nil
				case base + asset:
					res := testhttp.Response(req, 200, test.artifact)
					res.ContentLength = int64(len(test.artifact))
					return res, nil
				default:
					t.Fatalf("unexpected URL %s", req.URL)
					return nil, nil
				}
			})}
			group := &transfer.Group{}
			ctx := group.WithContext(context.Background())
			notice := checker.notice(ctx, client, client, file)
			if (test.want == "" && notice != "") || !strings.Contains(notice, test.want) {
				t.Fatalf("unexpected notice: %s", notice)
			}
			data, err := os.ReadFile(file)
			want := "old binary"
			if test.name == "newer" {
				want = "new binary"
				files := group.Snapshot()
				if len(files) != 1 {
					t.Fatalf("expected one self-update transfer, got %d", len(files))
				}
				bar, metrics := files[0].Lines(time.Now(), 80)
				if !strings.Contains(bar, "100%  "+asset) || !strings.Contains(metrics, "10 B / 10 B") || !strings.Contains(metrics, "done") {
					t.Fatalf("incomplete self-update progress: %s %s", bar, metrics)
				}
			}
			if err != nil || string(data) != want {
				t.Fatalf("binary = %q, %v", data, err)
			}
		})
	}
}
