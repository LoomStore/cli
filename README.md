<div align="center">
  <h1>LoomStore CLI</h1>
  <p><strong>Telegram Loom add-ons from your terminal</strong></p>
  <p><a href="README.md">English</a> | <a href="README_RU.md">Русский</a> | <a href="README_UK.md">Українська</a> | <a href="README_ZH_CN.md">简体中文</a></p>
</div>

With LoomStore CLI you can look up an add-on in [LoomStore](https://loomstore.com), download it, or see if there’s a newer version of one you already use.

## Installing LoomStore CLI

Whichever way you install it, the main command is `loomstore`. `loom` is a short alias for the same program.

### Homebrew (recommended)

If you already use Homebrew, start here. It picks the right build for your Mac and puts both commands on your `PATH`.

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

Once it’s done, open a new terminal and try `loom version`. The script installs the latest published release, so you can run it again to refresh a standalone install.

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

Run `loom` or `loomstore` on its own to open the menu. Use the arrow keys to move, Enter to choose, and Esc to go back. If you already know what you want to do, run the command directly to open that screen. Confirmation, progress, and results stay in the menu. `version` and `help` print plain text. If you pipe a command into another program, it keeps its text output. Installing a Telegram build still needs an interactive terminal so you can confirm it.

~~~sh
loomstore search
loomstore search --type design
loomstore download --output-dir ~/Downloads SLUG
loomstore outdated SLUG=1.2.9 OTHER-SLUG=0.9
~~~

- **`search`** opens a list of add-ons. Add a name or part of one to narrow it down. You’ll see up to 20 results by default. Use `--limit` if you want more. Look for the slug in the results. It’s the short ID you’ll pass to the other two commands.
- **`download`** saves the file under its original name. Without `--output-dir`, it goes into your current folder. Pick an existing folder on a filesystem that supports hard links, such as APFS. If there’s already a file with that name, it stays put. The add-on’s catalog page shows what to do with the file in Telegram.
- **`outdated`** takes the versions you use as `slug=version` pairs. It shows the add-ons that have a newer version in the catalog. For example, `1.10` is newer than `1.9`, and `v1.0` is the same as `1.0.0`. The command exits successfully when it finds updates.

Put flags before the search query, slug, or version list. While a file is downloading, the bar shows how much you’ve got, the total size when it’s known, the speed, and roughly how long is left.

## Update Telegram itself

If Telegram’s updater gets stuck, run `loom update-telegram --check` to see which copy you have and what’s available. Run `loom update-telegram` to see the release notes and confirm the update. Press Enter to start, or Esc to cancel before anything is downloaded. After checking the downloaded package, the CLI closes that copy and stops its background processes. It reopens Telegram if it was open before the update.

The CLI looks in `/Applications`, `~/Applications`, and Spotlight, then picks the newest native Telegram copy it finds. If you have more than one, use `--app` to pick the one you want. It reads the installed channel from the app and stays on it. The download comes from Telegram’s official update feed, and the CLI verifies the archive and the app’s signature before replacing the bundle in place. Mac App Store copies still update through the App Store.

~~~sh
loom update-telegram --check
loom update-telegram --app "/Applications/Telegram.app"
~~~

### Pick another Telegram build

Choose **Choose a Telegram version** in the menu, or list the builds with `loom rollback-telegram --list`. Pass a version or build number to install it. If several builds share a version, use the build number to pick the exact one. You’ll get the same confirmation prompt before anything is downloaded. The list comes from your installed channel, so you can only install builds that Telegram still lists and serves there.

~~~sh
loom rollback-telegram --list
loom rollback-telegram BUILD
~~~

## If you’re running LoomStore locally

The test build uses `http://127.0.0.1:3002` by default, and the release build uses `https://loomstore.com`. Pass `--env local` or `--env prod` to pick one for a single command. Local mode talks only to your local server. If an add-on file is hosted on GitHub, use prod mode to download it.

| Command | What it does |
| --- | --- |
| `make check` | Checks formatting and runs Go vet and the tests |
| `make smoke` | Tries search, download, and version checking on the local API |
| `make release-test` | Builds both Mac test binaries and writes the checksums to `bin/test/` |
| `make release-prod` | Builds both Mac release binaries and writes the checksums to `bin/prod/` |

## Where the code lives

Start with [src/main.go](src/main.go) if you want to see how the program starts. [internal/cli](internal/cli) reads the command and passes it to the right package. Change the menu or a screen in [internal/tui](internal/tui). Those screens call the same commands you can run directly.

- [internal/catalog](internal/catalog) talks to LoomStore. [internal/telegram](internal/telegram) finds the Mac app and handles Telegram updates and rollbacks.
- [internal/install](internal/install) sets up the executable and the alias. [internal/github](internal/github) checks and installs updates to the CLI itself.
- [internal/transfer](internal/transfer) tracks file downloads. [internal/version](internal/version) compares versions wherever the CLI needs to decide which one is newer.

If you’re preparing a release, set the version in [src/main.go](src/main.go) and push a matching `vX.Y.Z` tag. GitHub Actions checks the code, publishes both Mac binaries and their SHA-256 checksums, and updates the Homebrew formula. For a fork, you can change the update source with `make release-prod RELEASE_REPO=owner/repo`.

## How the CLI updates itself

When you run `search`, `download`, or `outdated` in a standalone release build, the CLI also checks GitHub Releases. If there’s a newer version, it downloads the right file for your Mac, checks its SHA-256 checksum, and replaces the executable. You’ll see what happened at the bottom of the output. The new version runs the next time you use the CLI.

The CLI needs write access to the folder where it lives to replace the file. Test builds and commands run with `--env local` skip the check. To turn it off in a release build, run the command with `LOOMSTORE_NO_UPDATE_CHECK=1`.

[MIT license](LICENSE)
