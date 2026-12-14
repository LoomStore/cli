# LoomStoreCLI

Search [LoomStore](https://loomstore.com), download published Telegram Loom add-ons, and check which versions have updates. The catalog includes both plugins and interface designs.

## Get started

Use `loomstore-darwin-arm64` on an Apple Silicon Mac or `loomstore-darwin-amd64` on an Intel Mac. Prebuilt binaries run without Go. To build for your Mac, use Go 1.24 or newer and run:

~~~sh
make build-test
./bin/loomstore --help
~~~

If you put the executable on your `PATH` as `loomstore`, you can omit `./bin/` from the examples below.

## Choose a catalog

| Environment | Catalog | Downloads |
| --- | --- | --- |
| `local` (default) | `http://127.0.0.1:3002` | Files served by this local LoomStore instance |
| `prod` | `https://loomstore.com` | LoomStore files and GitHub artifacts published in the catalog |

Test builds default to `local` and production builds default to `prod`. Use `--env` to choose a catalog explicitly for one command. Local mode uses a direct loopback connection, blocks redirects to other origins, and reports local server errors immediately. An entry with only a GitHub artifact is visible in the local catalog and requires production mode for a download. The catalog is public and the CLI uses no credentials.

## Search

~~~sh
./bin/loomstore search --env local weather
./bin/loomstore search --env local --type design
./bin/loomstore search --env local --lang ru --limit 60
~~~

Search uses the catalog's own matching and ordering. Use `--type all|plugin|design` to filter by add-on type, or omit the query to browse. The default limit is 20 and the CLI reads more API pages when needed. The output shows each matching slug, type, catalog version, download availability, and display name. Use the slug for the other commands. Put command options before positional arguments.

## Download

~~~sh
./bin/loomstore download --env local weather
./bin/loomstore download --env local --output-dir ~/Downloads hide-news-tab
~~~

The CLI saves the published artifact under its original filename and prints the path. It writes to the current directory by default. Choose an existing output directory on a filesystem that supports hard links, such as APFS, so a completed download can be published atomically. Existing files are preserved. Missing entries, missing artifacts, and failed downloads produce errors and no new artifact. Downloads may be source archives, signed packages, or Loom design files. The command saves the file as delivered. To apply it in Telegram, use the instructions for that add-on in the catalog.

## Check for updates

~~~sh
./bin/loomstore outdated --env local weather=1.2.9 hide-news-tab=0.9
~~~

Pass the versions you currently use as space-separated `slug=version` pairs. The CLI compares them with the current `version` for each corresponding add-on in the catalog. Only newer catalog versions appear in the report. An add-on can have a newer catalog version even when its artifact is unavailable.

Comparison is numeric. For example, `1.10` is newer than `1.9`, and `v1.0` equals `1.0.0`. Versions support one to three numeric components, an optional `v` or `V` prefix, and SemVer prerelease and build suffixes. A stable version sorts above its prereleases, and build metadata has no effect on precedence. An unknown slug or an unsupported catalog version produces an error while allowing other entries to be checked. Exit status 0 means the check completed, including when updates are available. Exit status 1 means an error occurred.

## Build and test

The CLI uses only the Go standard library. The source is in `src/`. The client uses `GET /api/v1/plugins` for search, `GET /api/v1/plugins/{slug}` for details and versions, and the published `sourceUrl` or `githubDownloadUrl` for the artifact.

| Make command | Output |
| --- | --- |
| `make build-test` | `bin/loomstore` for the current host, defaults to local |
| `make build-prod` | `bin/loomstore-prod` for the current host, defaults to production |
| `make release-test` | Both macOS binaries and SHA-256 checksums in `bin/test/` |
| `make release-prod` | Both macOS binaries and SHA-256 checksums in `bin/prod/` |
| `make check` | Formatting, Go vet, and unit tests without network calls |
| `make smoke` | Search, download, and version comparison on the local API at port 3002 |

`make build` is an alias for `make build-test`. `make release` is an alias for `make release-prod`. The builds strip local paths and Git metadata, disable cgo, and target the baseline CPU for each architecture. Use the same source and exact Go toolchain to reproduce the binaries.

~~~sh
(cd bin/prod && shasum -a 256 -c checksums.txt)
~~~

## Release and update

Set the version in `src/main.go` and push a matching tag such as `v0.1.0` to the GitHub repository. The release workflow checks that the tag matches the source version, runs the checks, and publishes both production binaries with their checksums. The workflow embeds the repository that owns the release. For manual production builds, override the default with `make release-prod RELEASE_REPO=owner/repo`.

Manual production builds default to the `LoomStore/cli` repository and the `https://loomstore.com` catalog.

On macOS, production builds check GitHub Releases when you run `search`, `download`, or `outdated`. If a newer release is available, the CLI downloads the binary for its macOS architecture and verifies it against the release's `checksums.txt`. It replaces the running executable for the next invocation and reports the result in the footer on stderr. The public release must be accessible and the binary's directory must be writable. A failed transfer or checksum verification leaves the current executable in place.

The version check runs alongside the command and has a 1.5-second timeout. Test builds and explicit `--env local` skip it. Set `LOOMSTORE_NO_UPDATE_CHECK=1` to disable automatic updates for production commands.

## License

[MIT](LICENSE)
