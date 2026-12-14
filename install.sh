#!/bin/bash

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
  trap 'rm -rf "$work_dir"' EXIT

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
  curl -fsSL --proto '=https' --proto-redir '=https' "$base/$asset" -o "$work_dir/$asset"
  actual="$(shasum -a 256 "$work_dir/$asset" | awk '{ print $1 }')"
  if [[ "$actual" != "$expected" ]]; then
    printf 'Checksum mismatch for %s. Installation stopped.\n' "$asset" >&2
    exit 1
  fi

  chmod +x "$work_dir/$asset"
  "$work_dir/$asset" install </dev/null
)

main "$@"
