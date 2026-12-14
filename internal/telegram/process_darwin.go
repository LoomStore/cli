package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// NSRunningApplication requests a normal quit without sending Apple Events to Telegram.
// Match on the resolved bundle path so other installed copies are left alone.
const quitTelegramScript = `
ObjC.import('AppKit')
function run(argv) {
    var apps = $.NSRunningApplication.runningApplicationsWithBundleIdentifier('ru.keepcoder.Telegram');
    var found = false;
    for (var i = 0; i < Number(apps.count); i++) {
        var app = apps.objectAtIndex(i);
        var path = ObjC.unwrap(app.bundleURL.URLByResolvingSymlinksInPath.path);
        if (path === argv[0]) {
            found = true;
            if (!app.terminate) throw Error("macOS rejected the request to quit Telegram");
        }
    }
    return found ? "open" : "closed";
}
`

func stopTelegram(ctx context.Context, path string, out io.Writer) (bool, error) {
	pids, err := telegramProcesses(ctx, path)
	if err != nil || len(pids) == 0 {
		return false, err
	}

	fmt.Fprintln(out, "Closing Telegram and its background processes...")
	data, err := macCommand(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", quitTelegramScript, path)
	if err != nil {
		return false, fmt.Errorf("request Telegram to quit: %w", err)
	}
	wasOpen := strings.TrimSpace(string(data)) == "open"
	if wasOpen {
		closed, err := waitTelegramClosed(ctx, path, 8*time.Second)
		if closed || err != nil {
			return wasOpen, err
		}
	}

	// Headless Loom and XPC processes are not always registered with AppKit.
	pids, err = telegramProcesses(ctx, path)
	if err != nil {
		return wasOpen, err
	}
	for _, pid := range pids {
		// Check the command again immediately before signaling in case a PID was reused.
		data, err := macCommand(ctx, "/bin/ps", "-ww", "-p", strconv.Itoa(pid), "-o", "comm=")
		if err != nil && ctx.Err() != nil {
			return wasOpen, ctx.Err()
		}
		if err != nil || !isTelegramProcess(string(data), path) {
			continue
		}
		if err := unix.Kill(pid, unix.SIGTERM); err != nil && !errors.Is(err, unix.ESRCH) {
			return wasOpen, fmt.Errorf("stop Telegram process %d: %w", pid, err)
		}
	}

	closed, err := waitTelegramClosed(ctx, path, 12*time.Second)
	if err != nil {
		return wasOpen, err
	}
	if !closed {
		return wasOpen, fmt.Errorf("Telegram processes at %q did not stop after SIGTERM; the app bundle was not replaced", path)
	}
	return wasOpen, nil
}

func waitTelegramClosed(ctx context.Context, path string, timeout time.Duration) (bool, error) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		pids, err := telegramProcesses(ctx, path)
		if err != nil || len(pids) == 0 {
			return len(pids) == 0 && err == nil, err
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-deadline.C:
			return false, nil
		case <-ticker.C:
		}
	}
}

func telegramProcesses(ctx context.Context, path string) ([]int, error) {
	data, err := macCommand(ctx, "/bin/ps", "-axww", "-o", "pid=,comm=")
	if err != nil {
		return nil, fmt.Errorf("check whether Telegram is running: %w", err)
	}
	var pids []int
	for _, line := range strings.Split(string(data), "\n") {
		pid, command, _ := strings.Cut(strings.TrimSpace(line), " ")
		if isTelegramProcess(command, path) {
			if id, err := strconv.Atoi(pid); err == nil && id > 1 {
				pids = append(pids, id)
			}
		}
	}
	return pids, nil
}

func isTelegramProcess(command, path string) bool {
	return strings.HasPrefix(strings.TrimSpace(command), path+string(os.PathSeparator))
}
