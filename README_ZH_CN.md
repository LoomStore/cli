<div align="center">
  <h1>LoomStore CLI</h1>
  <p><strong>在终端里找 Telegram Loom 扩展</strong></p>
  <p><a href="README.md">English</a> | <a href="README_RU.md">Русский</a> | <a href="README_UK.md">Українська</a> | <a href="README_ZH_CN.md">简体中文</a></p>
</div>

用 LoomStore CLI，可以去 [LoomStore](https://loomstore.com) 找扩展，把文件下载下来，或者看看你已经在用的扩展有没有新版本。

## 怎么安装

不管用哪种方式安装，主命令都是 `loomstore`。想少敲几个字，就用 `loom`，它们运行的是同一个程序。

### 用 Homebrew 安装（推荐）

如果你已经在用 Homebrew，从这里开始就好。它会选适合你这台 Mac 的构建，装好后，两个命令都会出现在 `PATH` 里。

~~~sh
brew tap loomstore/cli https://github.com/LoomStore/cli.git
brew install loomstore/cli/loomstore
~~~

以后有新版，运行 `brew upgrade loomstore/cli/loomstore` 就能更新。

### 不用 Homebrew，一条命令安装

如果你不用 Homebrew，直接运行这个脚本就行。它会下载适合你这台 Mac 的最新版，核对 SHA-256，再启动安装。不用装 Go，也不用 sudo。

~~~sh
curl -fsSL https://raw.githubusercontent.com/LoomStore/cli/main/install.sh | /bin/bash
~~~

安装完成后，重新打开终端，试试 `loom version`。脚本会下载最新的已发布版本。用这种方式安装的 CLI，也可以再运行一次脚本来更新。

### 下载编译好的程序

去 [GitHub Releases](https://github.com/LoomStore/cli/releases) 拿适合你这台 Mac 的文件。Apple 芯片机型用 `loomstore-darwin-arm64`，Intel 机型用 `loomstore-darwin-amd64`。以 Apple 芯片机型为例，在保存文件的目录里运行下面两条命令。

~~~sh
chmod +x loomstore-darwin-arm64
./loomstore-darwin-arm64 install
~~~

安装程序会把 `loomstore` 和它的短别名 `loom` 放到 `~/.local/bin`。如果你用 zsh 或 Bash，它也会自动把这个目录加到 `PATH`。重新打开终端，随便找个目录试试 `loom --version`。下次想重新安装，直接运行 `loom install` 就行。如果用的是其他 Shell，请把 `~/.local/bin` 手动加到它的 `PATH`。

### 自己从源码编译

如果你已经拿到源码，也装了 Go 1.24 或更新版本，就在项目目录运行：

~~~sh
make build-prod
./bin/loomstore-prod install
~~~

后面的安装过程跟下载版一样。如果 `~/.local/bin` 已经在 `PATH` 里，又不想改 Shell 设置，直接用 `make install` 就能把两个命令放进去。要用本地 API 的话，`make build-test` 会生成 `./bin/loomstore`。

## 查看已安装的版本

在任意目录运行 `loomstore version` 或 `loom version` 就能看到当前版本，`--version` 也可以。括号里的数字是本次构建包含的 Git 提交数量。如果构建时没有 Git 历史记录，就显示 `(0)`。

## 找扩展、下文件、查版本

直接运行 `loom` 或 `loomstore` 就能打开菜单。用方向键移动，Enter 选择，Esc 返回。如果已经知道要做什么，直接运行对应的命令就能打开相应页面。确认、进度和结果都留在菜单里。`version` 和 `help` 仍然输出普通文本。把命令输出重定向给脚本时，也会保留文本输出。安装 Telegram 构建时需要在终端里确认。

~~~sh
loomstore search
loomstore search --type design
loomstore download --output-dir ~/Downloads SLUG
loomstore outdated SLUG=1.2.9 OTHER-SLUG=0.9
~~~

- **`search`** 会列出扩展。已经知道名字的话，输入全名或其中一部分就能缩小范围。默认最多显示 20 条，想多看一些可以加上 `--limit`。结果里有一项叫 slug，它是扩展的短标识，后面两条命令就用它。
- **`download`** 会用原来的文件名保存下载内容。没指定 `--output-dir` 时，文件就在当前目录里。要换目录的话，选一个已经存在的目录，所在文件系统得支持硬链接，比如 APFS。有同名文件时，CLI 会保留原来的文件。下载完怎么在 Telegram 里用，可以看扩展在目录里的说明。
- **`outdated`** 接受 `slug=版本`，填你现在用的版本就行。结果只列出目录里有新版本的扩展。比如 `1.10` 比 `1.9` 新，而 `v1.0` 和 `1.0.0` 算同一个版本。查到更新时，命令也会正常退出。

选项放在搜索词、slug 或版本列表前面。下载时能看到已下载多少、文件有多大、下载速度和预计剩余时间。如果服务器没告诉 CLI 文件大小，进度条还会动，只是不能估算剩余时间。

## 更新 Telegram 本身

如果 Telegram 自带的更新功能报错，先运行 `loom update-telegram --check`，看看 CLI 找到的是哪一份 Telegram，以及对应渠道有没有新版本。运行 `loom update-telegram` 就能看到新版的更新说明。按 Enter 开始更新，或者按 Esc 在下载前取消。CLI 会先验证下载的更新包，再自动关闭这份 Telegram 和它的后台进程。如果 Telegram 原先开着，更新后会重新打开。

CLI 会在 `/Applications`、`~/Applications` 和 Spotlight 里查找 Telegram，默认选择找到的最新版本。如果装了不止一份，可以用 `--app` 指定要更新的那份。正式版沿用正式渠道，测试版沿用测试渠道。更新包来自 Telegram 官方更新源，CLI 会在替换应用前验证归档和应用的签名。从 Mac App Store 安装的版本继续通过 App Store 更新。

~~~sh
loom update-telegram --check
loom update-telegram --app "/Applications/Telegram.app"
~~~

### 换成另一个 Telegram 构建

可以在菜单里选 **Choose a Telegram version**，也可以用 `loom rollback-telegram --list` 查看列表。安装时指定版本号或构建号。如果多个构建共用同一个版本号，就用构建号选定其中一个。下载前依然会显示更新说明，Enter 确认，Esc 取消。可选的都是 Telegram 在当前渠道的官方更新源里仍然提供的构建。

~~~sh
loom rollback-telegram --list
loom rollback-telegram BUILD
~~~

## 如果你在本地跑 LoomStore

测试版默认连到 `http://127.0.0.1:3002`，发布版默认连到 `https://loomstore.com`。想临时切换，可以加上 `--env local` 或 `--env prod`。本地模式只访问你自己的服务器。如果扩展文件放在 GitHub 上，下载时就用 prod 模式。

| 命令 | 用途 |
| --- | --- |
| `make check` | 检查格式，运行 Go vet 和测试 |
| `make smoke` | 在本地 API 上试一下搜索、下载和版本检查 |
| `make release-test` | 编译两种架构的 Mac 测试版，把校验值写到 `bin/test/` |
| `make release-prod` | 编译两种架构的 Mac 发布版，把校验值写到 `bin/prod/` |

## 代码从哪儿看起

想知道程序怎么启动，先看 [src/main.go](src/main.go)。[internal/cli](internal/cli) 读懂你输入的命令，再交给对应的包处理。想改菜单或者终端页面，就去 [internal/tui](internal/tui)。菜单调用的也是你可以直接运行的那些命令。

- [internal/catalog](internal/catalog) 和 LoomStore 目录打交道。[internal/telegram](internal/telegram) 查找 Mac 上的 Telegram，负责更新和回退。
- [internal/install](internal/install) 安装 CLI 和短命令。[internal/github](internal/github) 检查并安装 CLI 自己的更新。
- [internal/transfer](internal/transfer) 记录下载进度。[internal/version](internal/version) 统一比较各个命令里用到的版本号。

要发布新版本，在 [src/main.go](src/main.go) 改好版本号，然后推送对应的 `vX.Y.Z` 标签。GitHub Actions 会检查代码，发布两种架构的 Mac 二进制文件和 SHA-256 校验值，再更新 Homebrew 公式。如果是从自己的 fork 构建，可以用 `make release-prod RELEASE_REPO=owner/repo` 指定更新来源。

## CLI 自己怎么更新

用 Homebrew 以外的方式安装后，运行 `search`、`download` 或 `outdated` 时，CLI 会顺便去 GitHub 看看有没有新版本。有的话，它会下载适合你这台 Mac 的文件，核对 SHA-256，再替换当前的程序。结果会显示在输出的最后，下次运行就是新版本了。

要替换文件，CLI 得有权限写入程序所在的目录。测试版和加了 `--env local` 的命令会跳过检查。如果想在发布版里关掉检查，运行命令时设置 `LOOMSTORE_NO_UPDATE_CHECK=1` 就行。

编译和发布的细节在[英文 README](README.md)里。项目采用 [MIT 许可证](LICENSE)。
