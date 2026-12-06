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
  English · <a href="README.zh-CN.md">简体中文</a>
</p>
<p><strong>Read code, review Git diffs, and make quick edits right in your terminal, just like in VS Code.</strong></p>
</div>

[Browse and search code](docs/GETTING-STARTED.md#browse-and-search-code) · [Review Git changes](docs/GETTING-STARTED.md#review-git-changes) · [Edit and preview](docs/GETTING-STARTED.md#edit-and-preview-files) · [Connect other tools](docs/GETTING-STARTED.md#connect-other-tools)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./website/src/assets/browse-dark.webp">
  <source media="(prefers-color-scheme: light)" srcset="./website/src/assets/browse-light.webp">
  <img src="./website/src/assets/browse-light.webp" alt="VL browsing a Markdown file with the file tree and outline open">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./website/src/assets/diff-dark.webp">
  <source media="(prefers-color-scheme: light)" srcset="./website/src/assets/diff-light.webp">
  <img src="./website/src/assets/diff-light.webp" alt="VL showing staged Git changes in a side-by-side diff">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./website/src/assets/edit-dark.webp">
  <source media="(prefers-color-scheme: light)" srcset="./website/src/assets/edit-light.webp">
  <img src="./website/src/assets/edit-light.webp" alt="VL editing a shell script in single-file mode">
</picture>

## Install

### Homebrew

```sh
brew install foursmith/tap/vl
```

### Nix

```sh
nix profile install github:foursmith/vl
```

See the [NixOS configuration example](docs/INSTALL.md#nix).

### Go

Requires Go 1.27.3 or newer.

```sh
go install github.com/foursmith/vl/cmd/vl@latest
```

### macOS and Linux

```sh
curl -fsSL https://github.com/foursmith/vl/releases/latest/download/install.sh | sh
```

Installs to `~/.local/bin`. If `vl` is not found, add that directory to your `PATH`.

### Windows (PowerShell)

```powershell
Invoke-RestMethod -UseBasicParsing https://github.com/foursmith/vl/releases/latest/download/install.ps1 | Invoke-Expression
```

Installs to `%LOCALAPPDATA%\vl\bin` and adds it to your user `PATH`.

### Build from source

Requires Go 1.27.3 or newer.

```sh
git clone https://github.com/foursmith/vl.git
cd vl
make build
```

Run `./bin/vl` from the checkout on macOS/Linux, or `.\bin\vl.exe` in Windows PowerShell.

See the [optional dependencies](https://vl.foursmith.com/docs/install#optional-dependencies) for the tools each feature uses.

## Quickstart

Run `vl .` in your project directory.

## Documentation

- [Use VL](docs/GETTING-STARTED.md) for browsing, Git review, and editing.
- [Agent context](docs/AGENT-CONTEXT.md) · [Yazi previews and openers](docs/YAZI.md) · [Rex workspace restore](docs/REX-RESUME.md) · [GitHub pull requests](docs/GITHUB-PULL-REQUESTS.md)
- [Command line](https://vl.foursmith.com/docs/cli) for startup options, file positions, and `vl preview`.
- [Keyboard shortcuts](https://vl.foursmith.com/docs/shortcuts) for default bindings and customization.
- [Configuration](https://vl.foursmith.com/docs/configuration) for themes and input methods.

## Development

With Nix, run `nix develop` in the checkout to load the pinned Go toolchain, Make, and the tools vl uses at runtime.

```sh
make build  # updates the platform executable in bin/
make test
make check  # go vet + race-enabled tests
```

## Acknowledgments

- [TTT](https://github.com/eugenioenko/ttt) and [textmate-go](https://github.com/eugenioenko/textmate-go) for syntax highlighting and implementation inspiration.
- [VS Code](https://github.com/microsoft/vscode) for the workbench design and [Vim](https://github.com/vim/vim) for the keybindings.

## License

vl is licensed under the [MIT License](LICENSE). See
[Third-party notices](THIRD_PARTY_NOTICES.md) for component licenses.
