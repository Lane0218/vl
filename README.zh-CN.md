<div align="center">
<pre>
░▒▒▒▒░       ▒▒▒▒▒   ▒▒▒▒▒&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;
░▒▓▓▓▓      ▓▓▓▓▓▓   ▒▓▓▓▓&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;
░░▒▓▓▓▓    ▒▓▓▓▓▓▓   ▒▓▓▓▓&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;
░░░▒▓▓▓▒  ░▓▓▓▓▓▓░   ▒▓▓▓▓&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;
 ░░░▒▓▓▓░░▓▓▓▓▓▓░    ▓▓▓▓▓&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;
  ░░░▓▓▓▓▓▓▓▓▓▓▒     ▓▓▓▓▓░░░░░░░░░
   ░░░▓▓▓▓▓▓▓▓▒      ▓▓▓▓▓▓▓▓▓▓▓▓▓▒
    ░░▒▒▒▒▒▒▓▒       ▒▒▒▒▒▒▒▒▒▒▒▒▒▒
     ░▒▒▒▒▒▒▓        ▒▒▒▒▒▒▒▒▒▒▒▒▒▒
</pre>
<p>
  <a href="README.md">English</a> · 简体中文
</p>
<p><strong>在终端里像用 VS Code 一样读代码、审阅 Git 改动，顺手改几行。</strong></p>
</div>

[浏览和搜索代码](docs/zh.CN/GETTING-STARTED.md#浏览和搜索代码) · [审阅 Git 改动](docs/zh.CN/GETTING-STARTED.md#审阅-git-改动) · [编辑和预览文件](docs/zh.CN/GETTING-STARTED.md#编辑和预览文件) · [和其他工具一起用](docs/zh.CN/GETTING-STARTED.md#和其他工具一起用)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./website/src/assets/browse-dark.webp">
  <source media="(prefers-color-scheme: light)" srcset="./website/src/assets/browse-light.webp">
  <img src="./website/src/assets/browse-light.webp" alt="VL 中打开的 Markdown 文件，旁边显示文件树和大纲">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./website/src/assets/diff-dark.webp">
  <source media="(prefers-color-scheme: light)" srcset="./website/src/assets/diff-light.webp">
  <img src="./website/src/assets/diff-light.webp" alt="VL 中并排显示的 Git 暂存改动">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./website/src/assets/edit-dark.webp">
  <source media="(prefers-color-scheme: light)" srcset="./website/src/assets/edit-light.webp">
  <img src="./website/src/assets/edit-light.webp" alt="VL 在单文件模式下编辑 Shell 脚本">
</picture>

## 安装

### Homebrew

```sh
brew install foursmith/tap/vl
```

### Nix

```sh
nix profile install github:foursmith/vl
```

参见 [NixOS 配置示例](docs/zh.CN/INSTALL.md#nix)。

### Go

需要 Go 1.27.3 或更高版本。

```sh
go install github.com/foursmith/vl/cmd/vl@latest
```

### macOS 和 Linux

```sh
curl -fsSL https://github.com/foursmith/vl/releases/latest/download/install.sh | sh
```

安装到 `~/.local/bin`。如果找不到 `vl` 命令，把这个目录加到 `PATH`。

### Windows (PowerShell)

```powershell
Invoke-RestMethod -UseBasicParsing https://github.com/foursmith/vl/releases/latest/download/install.ps1 | Invoke-Expression
```

安装到 `%LOCALAPPDATA%\vl\bin`，并自动加入用户的 `PATH`。

### 从源码构建

需要 Go 1.27.3 或更高版本。

```sh
git clone https://github.com/foursmith/vl.git
cd vl
make build
```

在仓库目录下，macOS/Linux 运行 `./bin/vl`，Windows PowerShell 运行 `.\bin\vl.exe`。

各功能所需的工具见[可选依赖](https://vl.foursmith.com/zh-CN/docs/install#可选依赖)。

## 快速上手

在项目目录下运行 `vl .`。

## 文档

- [使用 VL](docs/zh.CN/GETTING-STARTED.md)，按任务查找浏览、Git 审阅和编辑的用法。
- [Agent 上下文](docs/zh.CN/AGENT-CONTEXT.md) · [Yazi 预览与打开](docs/zh.CN/YAZI.md) · [Rex 工作区恢复](docs/zh.CN/REX-RESUME.md) · [GitHub PR 审阅](docs/zh.CN/GITHUB-PULL-REQUESTS.md)
- [命令行](https://vl.foursmith.com/zh-CN/docs/cli)涵盖启动参数、文件定位和 `vl preview`。
- [键盘快捷键](https://vl.foursmith.com/zh-CN/docs/shortcuts)列出默认键位和自定义方法。
- [VL 配置](https://vl.foursmith.com/zh-CN/docs/configuration)涵盖主题和输入法。

## 开发

使用 Nix 时，在仓库目录下运行 `nix develop`，即可使用锁定版本的 Go 工具链、Make 和 vl 运行时所用的工具。

```sh
make build  # 更新 bin/ 下的平台可执行文件
make test
make check  # 运行 go vet 和启用竞态检测的测试
```

## 致谢

- 感谢 [TTT](https://github.com/eugenioenko/ttt) 和 [textmate-go](https://github.com/eugenioenko/textmate-go) 提供语法高亮支持和实现参考。
- 工作台设计参考 [VS Code](https://github.com/microsoft/vscode)，键位参考 [Vim](https://github.com/vim/vim)。

## 许可证

vl 采用 [MIT 许可证](LICENSE)。第三方组件的许可证见[第三方声明](THIRD_PARTY_NOTICES.md)。
