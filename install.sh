#!/bin/bash

draw_download() {
  local downloaded=0 total
  if [[ -f "$1" ]]; then
    downloaded="$(stat -f '%z' "$1")"
  fi
  total="$(awk '
    /^HTTP\// { response = $2; size = 0 }
    response == 200 && tolower($1) == "content-length:" && $2 + 0 > 0 { size = $2 + 0 }
    END { print size + 0 }
  ' "$2" 2>/dev/null || true)"
  awk -v done="$downloaded" -v total="${total:-0}" -v elapsed="$3" -v complete="$4" '
    function size(n) {
      if (n >= 1048576) return sprintf("%.1f MiB", n / 1048576)
      if (n >= 1024) return sprintf("%.1f KiB", n / 1024)
      return sprintf("%d B", n)
    }
    BEGIN {
      if (complete && elapsed < 1) elapsed = 1
      speed = elapsed > 0 ? done / elapsed : 0
      if (complete && total == 0) total = done
      fraction = total > 0 ? done / total : 0
      if (fraction > 1) fraction = 1
      filled = int(fraction * 18)
      printf "\r\033[K["
      for (i = 0; i < 18; i++) {
        if (total > 0) printf "%s", (i < filled ? "=" : "-")
        else printf "%s", ((i >= elapsed % 16 && i < elapsed % 16 + 3) ? "=" : "-")
      }
      printf "] %s  %s / %s  %s  ",
        (total > 0 ? sprintf("%d%%", int(fraction * 100)) : "--%"),
        size(done), (total > 0 ? size(total) : "unknown size"),
        (speed > 0 ? size(speed) "/s" : "--/s")
      if (complete) printf "done"
      else if (total > 0 && speed > 0) {
        eta = (total - done) / speed
        printf "~%dm %02ds left", int(eta / 60), int(eta % 60)
      } else printf "ETA --"
    }
  ' >&2
}

download_asset() {
  local url="$1" destination="$2" started="$SECONDS"
  local headers="$work_dir/download.headers" errors="$work_dir/download.errors"
  if [[ ! -t 2 ]]; then
    curl -fsSL --proto '=https' --proto-redir '=https' "$url" -o "$destination"
    return
  fi
  : > "$headers"
  curl -fsSL --proto '=https' --proto-redir '=https' "$url" -D "$headers" -o "$destination" 2>"$errors" &
  download_pid="$!"
  while kill -0 "$download_pid" 2>/dev/null; do
    draw_download "$destination" "$headers" "$((SECONDS - started))" 0
    sleep 0.25
  done
  if wait "$download_pid"; then
    download_pid=
    draw_download "$destination" "$headers" "$((SECONDS - started))" 1
    printf '\n' >&2
  else
    download_pid=
    printf '\n' >&2
    cat "$errors" >&2
    return 1
  fi
}

main() (
  set -euo pipefail

  if [[ "$EUID" -eq 0 ]]; then
    echo "Run the LoomStore installer as your own user, without sudo." >&2
    exit 1
  fi
  if [[ "$(uname -s)" != Darwin ]]; then
    echo "LoomStore CLI is available for macOS." >&2
    exit 1
  fi

  machine="$(uname -m)"
  case "$machine" in
    arm64) arch=arm64 ;;
    x86_64)
      # A shell running under Rosetta reports x86_64 on an Apple Silicon Mac.
      if [[ "$(sysctl -n hw.optional.arm64 2>/dev/null || true)" == 1 ]]; then
        arch=arm64
      else
        arch=amd64
      fi
      ;;
    *) printf 'Unsupported Mac architecture: %s\n' "$machine" >&2; exit 1 ;;
  esac

  base=https://github.com/LoomStore/cli/releases/latest/download
  asset="loomstore-darwin-$arch"
  work_dir="$(mktemp -d "${TMPDIR:-/tmp}/loomstore-installer.XXXXXX")"
  download_pid=
  trap '
    if [[ -n "$download_pid" ]]; then
      kill "$download_pid" 2>/dev/null || true
      wait "$download_pid" 2>/dev/null || true
    fi
    rm -rf "$work_dir"
  ' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM

  if ! curl -fsSL --proto '=https' --proto-redir '=https' "$base/checksums.txt" -o "$work_dir/checksums.txt"; then
    echo "Could not download checksums from the latest LoomStore CLI release." >&2
    exit 1
  fi
  expected="$(awk -v asset="$asset" '$2 == asset { print tolower($1) }' "$work_dir/checksums.txt")"
  if [[ ! "$expected" =~ ^[0-9a-f]{64}$ ]]; then
    printf 'Missing or invalid checksum for %s.\n' "$asset" >&2
    exit 1
  fi

  printf 'Downloading %s from the latest LoomStore CLI release...\n' "$asset"
  download_asset "$base/$asset" "$work_dir/$asset"
  actual="$(shasum -a 256 "$work_dir/$asset" | awk '{ print $1 }')"
  if [[ "$actual" != "$expected" ]]; then
    printf 'Checksum mismatch for %s. Installation stopped.\n' "$asset" >&2
    exit 1
  fi

  chmod +x "$work_dir/$asset"
  "$work_dir/$asset" install </dev/null
)

main "$@"
