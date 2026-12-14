package main

import (
	"context"
	"fmt"
	"io"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"
)

type transferContextKey struct{}

type transferProgress struct {
	name          string
	received      int64
	total         int64
	started, done time.Time
	failed        bool
}

type transfers struct {
	mu    sync.Mutex
	files []transferProgress
}

func (group *transfers) snapshot() []transferProgress {
	group.mu.Lock()
	defer group.mu.Unlock()
	return append([]transferProgress(nil), group.files...)
}

type transferWriter struct {
	group *transfers
	index int
	dst   io.Writer
}

func (w transferWriter) Write(data []byte) (int, error) {
	n, err := w.dst.Write(data)
	w.group.mu.Lock()
	w.group.files[w.index].received += int64(n)
	w.group.mu.Unlock()
	return n, err
}

func copyTransfer(ctx context.Context, dst io.Writer, src io.Reader, name string, total int64) (int64, error) {
	group, ok := ctx.Value(transferContextKey{}).(*transfers)
	if !ok {
		return io.Copy(dst, src)
	}

	group.mu.Lock()
	index := len(group.files)
	group.files = append(group.files, transferProgress{name: name, total: total, started: time.Now()})
	group.mu.Unlock()

	n, err := io.Copy(transferWriter{group, index, dst}, src)

	group.mu.Lock()
	group.files[index].done = time.Now()
	group.files[index].failed = err != nil || (total > 0 && n != total)
	group.mu.Unlock()
	return n, err
}

func formatBytes(bytes float64) string {
	switch {
	case bytes >= 1<<30:
		return fmt.Sprintf("%.1f GiB", bytes/(1<<30))
	case bytes >= 1<<20:
		return fmt.Sprintf("%.1f MiB", bytes/(1<<20))
	case bytes >= 1<<10:
		return fmt.Sprintf("%.1f KiB", bytes/(1<<10))
	default:
		return fmt.Sprintf("%.0f B", bytes)
	}
}

func (p transferProgress) lines(now time.Time, width int) (string, string) {
	const cells = 20
	elapsed := now.Sub(p.started)
	if !p.done.IsZero() {
		elapsed = p.done.Sub(p.started)
	}
	speed := float64(p.received) / max(elapsed.Seconds(), 0.001)
	total, speedText, remaining := "unknown size", "—/s", "ETA —"
	if speed > 0 {
		speedText = formatBytes(speed) + "/s"
	}

	var bar, percent string
	if p.total > 0 {
		fraction := min(float64(p.received)/float64(p.total), 1)
		filled := int(fraction * cells)
		bar = strings.Repeat("█", filled) + strings.Repeat("░", cells-filled)
		percent = fmt.Sprintf(" %3.0f%%", math.Floor(fraction*100))
		total = formatBytes(float64(p.total))
		if speed > 0 && p.done.IsZero() {
			seconds := math.Ceil(float64(max(p.total-p.received, 0)) / speed)
			estimate := time.Duration(min(seconds, 24*3600+1)) * time.Second
			if estimate > 24*time.Hour {
				remaining = ">24h left"
			} else {
				remaining = "~" + estimate.String() + " left"
			}
		}
	} else if !p.done.IsZero() && !p.failed {
		bar = strings.Repeat("█", cells)
		total = formatBytes(float64(p.received))
		percent = " 100%"
	} else {
		position := int(max(elapsed, 0)/(150*time.Millisecond)) % (cells - 2)
		bar = strings.Repeat("░", position) + "███" + strings.Repeat("░", cells-position-3)
	}
	if !p.done.IsZero() && !p.failed {
		remaining = "done"
	} else if p.failed {
		remaining = "stopped"
	}
	header := "[" + bar + "]" + percent + "  " + printable(p.name)
	metrics := formatBytes(float64(p.received)) + " / " + total + "  |  " + speedText + "  |  " + remaining
	return ansi.Truncate(header, width, "…"), ansi.Truncate(metrics, width, "…")
}

// A direct command keeps stdout usable by scripts. If stderr is a terminal,
// it can still show the same transfer metrics while stdout is redirected.
func showTerminalTransfers(ctx context.Context, out io.Writer, width int) (context.Context, func()) {
	group := &transfers{}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()
		var previous string
		var linesWritten int
		draw := func(now time.Time) {
			files := group.snapshot()
			if len(files) == 0 {
				return
			}
			var lines []string
			for _, file := range files {
				bar, metrics := file.lines(now, width)
				lines = append(lines, "\r\x1b[2K"+bar, "\r\x1b[2K"+metrics)
			}
			frame := strings.Join(lines, "\n")
			if frame == previous {
				return
			}
			if linesWritten > 1 {
				fmt.Fprintf(out, "\x1b[%dA", linesWritten-1)
			}
			fmt.Fprint(out, frame)
			previous, linesWritten = frame, len(lines)
		}
		for {
			select {
			case <-stop:
				draw(time.Now())
				if linesWritten > 0 {
					fmt.Fprintln(out)
				}
				return
			case now := <-ticker.C:
				draw(now)
			}
		}
	}()
	return context.WithValue(ctx, transferContextKey{}, group), func() {
		close(stop)
		<-done
	}
}
