package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAutomaticUpdate(t *testing.T) {
	for _, test := range []struct {
		name, tag, artifact, want string
	}{
		{"newer", "v99.1.0", "new binary", "updated to"},
		{"corrupt", "v99.1.0", "bad binary", "checksum mismatch"},
		{"current", "v" + version, "", ""},
		{"unknown", "unknown", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "loomstore")
			if err := os.WriteFile(file, []byte("old binary"), 0755); err != nil {
				t.Fatal(err)
			}
			asset := "loomstore-darwin-" + runtime.GOARCH
			base := "https://github.com/LoomStore/cli/releases/download/" + test.tag + "/"
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case "https://api.github.com/repos/LoomStore/cli/releases/latest":
					return testResponse(req, 200, fmt.Sprintf(`{"tag_name":%q}`, test.tag)), nil
				case base + "checksums.txt":
					return testResponse(req, 200, fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("new binary")), asset)), nil
				case base + asset:
					return testResponse(req, 200, test.artifact), nil
				default:
					t.Fatalf("unexpected URL %s", req.URL)
					return nil, nil
				}
			})}
			notice := updateNotice(context.Background(), client, client, "LoomStore/cli", file)
			if (test.want == "" && notice != "") || !strings.Contains(notice, test.want) {
				t.Fatalf("unexpected notice: %s", notice)
			}
			data, err := os.ReadFile(file)
			want := "old binary"
			if test.name == "newer" {
				want = "new binary"
			}
			if err != nil || string(data) != want {
				t.Fatalf("binary = %q, %v", data, err)
			}
		})
	}
}
