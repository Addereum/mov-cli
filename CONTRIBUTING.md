# Contributing to `mov-cli` (V5)

Thanks for your interest in contributing to `mov-cli`! Whether it's a new JavaScript scraper plugin, a bug fix, or a CLI improvement — pull requests are very welcome.

## Development Setup

### Requirements
- **Go** (version listed in `go.mod`)
- **mpv** & **yt-dlp** (plus **ffmpeg** for `-r/--record` MP4 remuxing)

### Local Build & Check
```bash
git clone -b v5 https://github.com/Addereum/mov-cli.git
cd mov-cli
go vet ./...
go build -ldflags="-s -w" -o mov-cli .
./mov-cli --help
```

## Writing a New JS Plugin
Plugins live in `plugins/*.js` (or `~/.config/mov-cli/plugins/` for local testing) and run inside the embedded Goja ES5.1 VM.

1. Scaffold a starter template:
   ```bash
   ./mov-cli plugin new myscraper
   ```
2. Implement `search(query)` (and optionally `resolve(url)` for 2-stage extraction) using `__core.fetch`, `__core.parseHTML`, and `__core.runCmd`. See [`docs/plugin_api.md`](docs/plugin_api.md) for the full API reference.
3. Test locally:
   ```bash
   ./mov-cli -s myscraper "test query"
   ```
4. Copy your finished plugin into `plugins/` and open a Pull Request targeting **`v5`**.

## Pull Request Guidelines
- Target the **`v5`** branch.
- Keep commits focused and descriptive (e.g. `feat:`, `fix:`, `docs:`, `ci:`).
- Make sure `go vet ./...` and `go build .` pass without warnings.
- Update `README.md` or `docs/plugin_api.md` if you add flags, plugins, or API methods.

## Reporting Bugs
Please open an issue using the [Bug Report template](.github/ISSUE_TEMPLATE/bug_report.yml) and include your OS, exact command, and error output.
