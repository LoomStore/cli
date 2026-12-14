<div align="center">
  <h1>LoomStore CLI</h1>
  <p><strong>Telegram Loom add-ons from your terminal</strong></p>
  <p><a href="README.md">English</a> · <a href="README_RU.md">Русский</a> · <a href="README_UK.md">Українська</a> · <a href="README_ZH_CN.md">简体中文</a></p>
</div>

LoomStore CLI does three things. You can look up an add-on in [LoomStore](https://loomstore.com), download it, or see if there’s a newer version of one you already use.

## Installing LoomStore CLI

Whichever way you install it, the main command is `loomstore`. `loom` is a short alias for the same program.

### Homebrew (recommended)

If you already use Homebrew, start here. Once the first release is out, these two commands will install the right build for your Mac and put both names on your `PATH`.

~~~sh
brew tap loomstore/cli https://github.com/LoomStore/cli.git
brew install loomstore/cli/loomstore
~~~

When a new version comes out, run `brew upgrade loomstore/cli/loomstore`.

### One command without Homebrew

If you don’t use Homebrew, this is the next easiest option. The script downloads the latest build for your Mac, checks its SHA-256, then runs the same installer you can launch by hand. No Go or sudo needed.

~~~sh
curl -fsSL https://raw.githubusercontent.com/LoomStore/cli/main/install.sh | /bin/bash
~~~

Open a new terminal when it finishes and try `loom version`. The script needs a published release to download.

### Download the binary

Pick the file for your Mac from [GitHub Releases](https://github.com/LoomStore/cli/releases). Use `loomstore-darwin-arm64` for Apple Silicon or `loomstore-darwin-amd64` for Intel. Here’s the first run for Apple Silicon, from the folder where you saved the file.

~~~sh
chmod +x loomstore-darwin-arm64
./loomstore-darwin-arm64 install
~~~

The installer puts `loomstore` and the `loom` alias in `~/.local/bin`. For zsh and Bash, it adds that folder to your `PATH` in the shell startup file. Open a new terminal and try `loom --version` from any folder. From then on, you can rerun the installer with `loom install`. If you use another shell, add `~/.local/bin` to its `PATH` yourself.

### Build it yourself

If you have the source and Go 1.24 or newer, run these from the repository.

~~~sh
make build-prod
./bin/loomstore-prod install
~~~

That runs the same installer as the downloaded binary. If `~/.local/bin` is already on your `PATH` and you don’t want to touch your shell settings, `make install` just puts the two commands there. For local API work, `make build-test` gives you `./bin/loomstore`.

## Check the installed version

Run `loomstore version` or `loom version` from any folder. `--version` works too. The number in parentheses is the count of Git commits included in that build. A build without Git history shows `(0)`.

## Find it, download it, check the version

~~~sh
loomstore search
loomstore search --type design
loomstore download --output-dir ~/Downloads SLUG
loomstore outdated SLUG=1.2.9 OTHER-SLUG=0.9
~~~

- **`search`** opens a list of add-ons. Add a name or part of one to narrow it down. You’ll see up to 20 results by default. Use `--limit` if you want more. Look for the slug in the results. It’s the short ID you’ll pass to the other two commands.
- **`download`** saves the file under its original name. Without `--output-dir`, it goes into your current folder. Pick an existing folder on a filesystem that supports hard links, such as APFS. If there’s already a file with that name, it stays put. The add-on’s catalog page shows what to do with the file in Telegram.
- **`outdated`** takes the versions you use as `slug=version` pairs. It shows the add-ons that have a newer version in the catalog. For example, `1.10` is newer than `1.9`, and `v1.0` is the same as `1.0.0`. The command exits successfully when it finds updates.

Put flags before the search query, slug, or version list.

**Update Telegram itself — planned.** We want to add a separate command for Mac when Telegram’s built-in updater returns an error.

## If you’re running LoomStore locally

The test build uses `http://127.0.0.1:3002` by default, and the release build uses `https://loomstore.com`. Pass `--env local` or `--env prod` to pick one for a single command. Local mode talks only to your local server. If an add-on file is hosted on GitHub, use prod mode to download it.

| Command | What it does |
| --- | --- |
| `make check` | Checks formatting and runs Go vet and the tests |
| `make smoke` | Tries search, download, and version checking on the local API |
| `make release-test` | Builds both Mac test binaries and writes the checksums to `bin/test/` |
| `make release-prod` | Builds both Mac release binaries and writes the checksums to `bin/prod/` |

To publish a release, set the version in [src/main.go](src/main.go), then push a matching tag such as `v0.1.0`. GitHub Actions runs the checks and publishes the release binaries with their checksums. Once the latest release is published, the workflow refreshes the Homebrew formula in the default branch. If you’re building a release binary for a fork, you can set its update source with `make release-prod RELEASE_REPO=owner/repo`.

## How the CLI updates itself

When you run a command in a standalone release build, the CLI also checks GitHub Releases. If there’s a newer version, it downloads the right file for your Mac, checks its SHA-256 checksum, and replaces the executable. You’ll see what happened at the bottom of the output. The new version runs the next time you use the CLI.

The CLI needs write access to the folder where it lives to replace the file. Test builds and commands run with `--env local` skip the check. To turn it off in a release build, run the command with `LOOMSTORE_NO_UPDATE_CHECK=1`.

[MIT license](LICENSE)
