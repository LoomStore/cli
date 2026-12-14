package telegram

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"loomstorecli/internal/transfer"
	versions "loomstorecli/internal/version"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func (s Service) updateApp(ctx context.Context, app telegramApp, channel string, release telegramRelease, exact bool, out io.Writer) (result error) {
	// Lock the current bundle inode so two invocations cannot stage updates for it at once.
	bundle, err := os.Open(app.path)
	if err != nil {
		return err
	}
	defer bundle.Close()
	if err := unix.Flock(int(bundle.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return fmt.Errorf("lock Telegram bundle: %w", err)
	}
	original, err := bundle.Stat()
	if err != nil {
		return err
	}
	current, err := readTelegramApp(ctx, app.path)
	if err != nil {
		return err
	}
	if current.info != app.info {
		return errors.New("Telegram changed during the check; run update-telegram again")
	}
	if err := verifyTelegramBundle(ctx, app.path, false); err != nil {
		return fmt.Errorf("verify currently installed Telegram: %w", err)
	}
	key, err := base64.StdEncoding.DecodeString(app.info.PublicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return errors.New("the installed Telegram bundle has no valid Sparkle public key")
	}

	// Staging alongside the target keeps the final exchange on one volume.
	work, err := os.MkdirTemp(filepath.Dir(app.path), ".loomstore-telegram-*")
	if err != nil {
		return fmt.Errorf("create an update staging directory beside Telegram: %w", err)
	}
	defer os.RemoveAll(work)
	fmt.Fprintf(out, "Downloading the official %s package...\n", channel)
	archive := filepath.Join(work, "update.zip")
	if err := s.downloadPackage(ctx, release, key, archive); err != nil {
		return err
	}
	unpacked := filepath.Join(work, "unpacked")
	if _, err := macCommand(ctx, "/usr/bin/ditto", "-x", "-k", archive, unpacked); err != nil {
		return fmt.Errorf("extract Telegram update: %w", err)
	}
	staged := filepath.Join(unpacked, "Telegram.app")
	info, err := os.Lstat(staged)
	if err != nil || !info.IsDir() {
		return errors.New("the update archive did not contain Telegram.app")
	}
	candidate, err := readTelegramApp(ctx, staged)
	if err != nil {
		return err
	}
	newChannel, err := telegramChannel(candidate.info, candidate.path)
	if err != nil {
		return fmt.Errorf("verify downloaded Telegram channel: %w", err)
	}
	if candidate.version != release.Version || candidate.build != release.Build || newChannel != channel {
		return errors.New("the downloaded Telegram version, build or channel does not match the update feed")
	}
	if err := verifyTelegramBundle(ctx, candidate.path, true); err != nil {
		return fmt.Errorf("verify downloaded Telegram: %w", err)
	}
	if err := telegramSupportsThisMac(ctx, candidate.info.MinMacOS); err != nil {
		return err
	}
	wasOpen, err := stopTelegram(ctx, app.path, out)
	if wasOpen {
		defer func() {
			reopen, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := macCommand(reopen, "/usr/bin/open", "-a", app.path); err != nil {
				result = errors.Join(result, fmt.Errorf("reopen Telegram: %w", err))
			}
		}()
	}
	if err != nil {
		return err
	}
	// Sparkle can finish a pending native update as Telegram exits. Revalidate
	// any replacement before deciding whether the staged package is still needed.
	target, err := telegramBundleAfterQuit(ctx, app.path)
	if err != nil {
		return err
	}
	if !os.SameFile(original, target) {
		current, err := readTelegramApp(ctx, app.path)
		if err != nil {
			return fmt.Errorf("Telegram changed while quitting: %w", err)
		}
		currentChannel, err := telegramChannel(current.info, current.path)
		if err != nil || current.path != app.path || currentChannel != channel ||
			compareTelegram(current.version, current.build, app.version, app.build) < 0 {
			return errors.New("Telegram changed while quitting to an unexpected bundle; the app bundle was not replaced")
		}
		if err := verifyTelegramBundle(ctx, current.path, false); err != nil {
			return fmt.Errorf("verify Telegram after it quit: %w", err)
		}
		order := compareTelegram(current.version, current.build, release.Version, release.Build)
		if order == 0 || (!exact && order > 0) {
			fmt.Fprintf(out, "Telegram completed its own %s update while quitting.\n", channel)
			return nil
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if running, err := telegramProcesses(ctx, app.path); err != nil {
		return err
	} else if len(running) != 0 {
		return errors.New("Telegram started again during the update; the app bundle was not replaced")
	}
	if current, err := os.Lstat(app.path); err != nil || !os.SameFile(current, target) {
		return errors.New("Telegram changed again during the update; the app bundle was not replaced")
	}
	if err := unix.RenameatxNp(unix.AT_FDCWD, staged, unix.AT_FDCWD, app.path, unix.RENAME_SWAP); err != nil {
		return fmt.Errorf("replace Telegram without removing the current copy first: %w", err)
	}
	return nil
}

func telegramBundleAfterQuit(ctx context.Context, path string) (os.FileInfo, error) {
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		info, err := os.Lstat(path)
		if err == nil {
			if !info.IsDir() {
				return nil, errors.New("the Telegram path stopped pointing to an app directory")
			}
			return info, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read Telegram bundle after quitting: %w", err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			return nil, errors.New("the Telegram bundle disappeared when the app quit")
		case <-ticker.C:
		}
	}
}

func (s Service) downloadPackage(ctx context.Context, release telegramRelease, key ed25519.PublicKey, path string) error {
	res, err := s.request(ctx, release.URL, 5*time.Minute)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	size, err := transfer.Copy(ctx, file, io.LimitReader(res.Body, release.Length+1), filepath.Base(res.Request.URL.Path), release.Length)
	if err != nil {
		return fmt.Errorf("download Telegram: %w", err)
	}
	if size != release.Length {
		return fmt.Errorf("Telegram package size does not match the feed (got %d, want %d)", size, release.Length)
	}
	data, err := unix.Mmap(int(file.Fd()), 0, int(size), unix.PROT_READ, unix.MAP_PRIVATE)
	if err != nil {
		return fmt.Errorf("read the downloaded Telegram archive: %w", err)
	}
	defer unix.Munmap(data)
	signature, err := base64.StdEncoding.DecodeString(release.Signature)
	if err != nil || !ed25519.Verify(key, data, signature) {
		return errors.New("Telegram package failed Sparkle signature verification")
	}
	return nil
}

func telegramSupportsThisMac(ctx context.Context, minimum string) error {
	if minimum == "" {
		return nil
	}
	data, err := macCommand(ctx, "/usr/bin/sw_vers", "-productVersion")
	if err != nil {
		return err
	}
	current, currentErr := versions.Parse(strings.TrimSpace(string(data)))
	required, minimumErr := versions.Parse(minimum)
	if currentErr != nil || minimumErr != nil {
		return errors.New("could not compare the installed and required macOS versions")
	}
	if current.Compare(required) < 0 {
		return fmt.Errorf("this Telegram update requires macOS %s or newer", minimum)
	}
	return nil
}

func verifyTelegramBundle(ctx context.Context, path string, strict bool) error {
	requirement := `anchor apple generic and identifier "ru.keepcoder.Telegram" and certificate leaf[subject.OU] = "6N38VWS5BX"`
	args := []string{"--verify", "--deep", "--all-architectures", "-R=" + requirement}
	if strict {
		args = append(args, "--strict")
	}
	_, err := macCommand(ctx, "/usr/bin/codesign", append(args, path)...)
	return err
}

func macCommand(ctx context.Context, command string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, command, args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %s", filepath.Base(command), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}
