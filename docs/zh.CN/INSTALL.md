# 安装

选择适合你系统的安装方式。

## Homebrew

```sh
brew install foursmith/tap/vl
```

在 macOS 上，用以下命令安装可选工具和 Nerd Font。

```sh
brew install git ripgrep gh resvg font-jetbrains-mono-nerd-font
```

在终端的字体设置中选用 **JetBrainsMono Nerd Font Mono** 来显示文件图标。要审阅 GitHub PR，再运行 `gh auth login`。Markdown 中的远程图片可以用 macOS 自带的 `curl` 加载。

## Nix

Flake 支持 x86-64 和 ARM64 Linux，以及 Apple Silicon Mac。启用 `nix-command` 和 `flakes` 实验功能后即可安装。

```sh
nix profile install github:foursmith/vl
```

新版 Nix 推荐使用 `nix profile add github:foursmith/vl`，以免出现 `install` 的弃用提示。

如果 NixOS 配置使用 Flake，在 `flake.nix` 中添加以下输入。

```nix
inputs.vl.url = "github:foursmith/vl";
```

将 `vl` 加入 `outputs` 函数的参数，并在 NixOS 配置的 `modules` 列表中加入以下模块。

```nix
({ pkgs, ... }: {
  environment.systemPackages = [
    vl.packages.${pkgs.stdenv.hostPlatform.system}.default
  ];
})
```

在 vl 仓库目录中运行 `nix develop`，即可使用锁定版本的 Go 工具链和 Make。运行 `nix build` 后，可执行文件位于 `result/bin/vl`。

## Go

需要 Go 1.27.3 或更高版本。

```sh
go install github.com/foursmith/vl/cmd/vl@latest
```

## macOS 和 Linux

```sh
curl -fsSL https://github.com/foursmith/vl/releases/latest/download/install.sh | sh
```

安装到 `~/.local/bin`。如果找不到 `vl` 命令，把这个目录加到 `PATH`。

## Windows (PowerShell)

```powershell
Invoke-RestMethod -UseBasicParsing https://github.com/foursmith/vl/releases/latest/download/install.ps1 | Invoke-Expression
```

安装到 `%LOCALAPPDATA%\vl\bin`，并自动加入用户的 `PATH`。

## 从源码构建

需要 Go 1.27.3 或更高版本。

```sh
git clone https://github.com/foursmith/vl.git
cd vl
make build
```

在仓库目录下，macOS/Linux 运行 `./bin/vl`，Windows PowerShell 运行 `.\bin\vl.exe`。

## 可选依赖

- 安装 [Nerd Font](https://github.com/ryanoasis/nerd-fonts) 并在终端的字体设置中选用它，以显示文件图标。
- 安装 [Git](https://git-scm.com/)，即可审阅 Git 改动和查看提交历史。
- 安装 [ripgrep](https://github.com/BurntSushi/ripgrep)（`rg`）可加快工作区搜索。
- 安装 [GitHub CLI](https://cli.github.com/) 并运行 `gh auth login`，即可审阅 GitHub PR。
- 安装 [resvg](https://github.com/linebender/resvg) 可预览 SVG 文件，安装 `curl` 可加载 Markdown 中的远程图片。
