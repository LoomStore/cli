package main

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

func TestTransferShowsBytesSpeedAndETA(t *testing.T) {
	now := time.Unix(100, 0)
	progress := transferProgress{
		name: "Telegram.app.zip", received: 25 << 20, total: 100 << 20,
		started: now.Add(-5 * time.Second),
	}
	header, metrics := progress.lines(now, 78)
	for _, want := range []string{"25%", "Telegram.app.zip", "25.0 MiB / 100.0 MiB", "5.0 MiB/s", "~15s left"} {
		if !strings.Contains(header+"\n"+metrics, want) {
			t.Fatalf("missing %q in %s\n%s", want, header, metrics)
		}
	}
	progress.total = -1
	header, metrics = progress.lines(now, 78)
	if strings.Contains(header, "%") || !strings.Contains(metrics, "unknown size") || !strings.Contains(metrics, "ETA —") {
		t.Fatalf("unknown-size transfer: %s\n%s", header, metrics)
	}
}

func TestCopyTransferRecordsEachFile(t *testing.T) {
	group := &transfers{}
	ctx := context.WithValue(context.Background(), transferContextKey{}, group)
	for _, name := range []string{"add-on.zip", "loomstore-darwin-arm64"} {
		n, err := copyTransfer(ctx, io.Discard, strings.NewReader("three"), name, 5)
		if n != 5 || err != nil {
			t.Fatalf("%s: copied %d bytes, err = %v", name, n, err)
		}
	}
	files := group.snapshot()
	if len(files) != 2 || files[0].name != "add-on.zip" || files[1].name != "loomstore-darwin-arm64" {
		t.Fatalf("unexpected files: %+v", files)
	}
	for _, file := range files {
		if file.received != 5 || file.done.IsZero() || file.failed {
			t.Fatalf("unexpected completed progress: %+v", file)
		}
	}
}
