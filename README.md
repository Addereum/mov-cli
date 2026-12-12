# mov-cli (V5)

The next generation of `mov-cli`, written entirely in Go.

> ⚠️ **Origins & Credits**: This project is a modern GoLang rewrite inspired by the original Python-based [mov-cli](https://github.com/mov-cli/mov-cli). Because the original developers have abandoned the project and it is no longer maintained, this repository was created to keep the project alive. We rebuilt it from the ground up in Go to solve previous dependency issues and make it dramatically faster!

## ✨ Why Go (V5)?
- **Single Binary**: No Python, no virtualenvs, no hassle.
- **Blazing Fast**: Native execution, `--flat-playlist` YouTube search (~1–2s), and direct MPV playback with full seeking & 1080p/4K support.
- **Interactive Fuzzy-Finder TUI**: Start typing immediately to filter results, with a live preview pane.
- **Watch History & Resume (`-H`)**: Automatically remembers played videos and resumes via MPV's `--save-position-on-quit`.
- **Audio-Only (`-a`) & Download (`-d`)**: Stream music/podcasts without video or download directly to `~/Downloads`.
- **Sandboxed JavaScript Plugin Engine**: Write lightweight scrapers in pure JS running inside an embedded Goja VM with native HTTP (`GET`/`POST`/headers), GoQuery HTML parsing, and optional 2-stage `resolve(url)` stream extraction.

## 🚀 Usage & Flags

```bash
# Search YouTube (default scraper)
mov-cli lofi hip hop

# Search Twitch (live channel + recent 10 VODs)
mov-cli -s twitch papaplatte

# Search ARD / ZDF / ARTE / 3sat Mediathek (HD)
mov-cli -s mediathek tagesschau

# Search SoundCloud in Audio-Only mode
mov-cli -a -s soundcloud synthwave
```

### All CLI Flags
| Flag | Description | Example |
|---|---|---|
| `-s, --scraper <name>` | Select plugin (`youtube`, `mediathek`, `twitch`, `soundcloud`, or custom) | `mov-cli -s twitch <channel>` |
| `-q, --quality <res>` | Cap max video resolution (`480`, `720`, `1080`, `best`) | `mov-cli -q 1080 cyberpunk` |
| `-a, --audio` | Audio-only mode (`mpv --no-video` / MP3 when combined with `-d`) | `mov-cli -a lofi hip hop` |
| `-d, --download` | Download/record headless via `yt-dlp` (crash-safe MPEG-TS for live streams) | `mov-cli -d -s twitch <channel> -o ~/Videos/` |
| `-r, --record` | Watch live in MPV **and** record simultaneously (`--stream-record`) | `mov-cli -r -s twitch <channel> -o ~/Videos/live.ts` |
| `-o, --output <path>` | Custom directory or file path for `-r` or `-d` (default: `~/Downloads`) | `mov-cli -r -o ~/Videos/ -s twitch <channel>` |
| `-H, --history` | Open watch history and resume from last playback position | `mov-cli -H` |

Inside the selection menu: **type** to fuzzy-filter, **↑ / ↓** to navigate, **Enter** to play/download, **Esc** to cancel.

## 🧩 Built-in Plugins & Plugin Manager
V5 ships with 4 ready-to-use plugins in `plugins/`:
- **`youtube`** — Fast YouTube search via `yt-dlp --flat-playlist`
- **`mediathek`** — ARD, ZDF, ARTE, 3sat, BR, WDR, NDR & Phoenix in HD (MediathekViewWeb API)
- **`twitch`** — Live Twitch channels + recent 10 VODs
- **`soundcloud`** — SoundCloud tracks (great with `-a`)

### Managing Plugins
```bash
# Install a plugin from any URL (GitHub blob URLs are auto-converted to raw)
mov-cli plugin add https://raw.githubusercontent.com/Addereum/mov-cli/v5/plugins/mediathek.js

# Update all plugins installed via URL
mov-cli plugin update

# Scaffold a new starter plugin in ~/.config/mov-cli/plugins/
mov-cli plugin new myscraper

# List installed plugins
mov-cli plugin list

# Remove a plugin
mov-cli plugin remove myscraper
```

### 📚 Plugin Developer Documentation
Want to write your own scraper? We provide native HTTP fetching (`GET`/`POST`/headers, 15s timeout), jQuery-style HTML parsing, and optional 2-stage stream resolution (`resolve(url)`) right inside JavaScript:

* **Read the [Plugin API Documentation](docs/plugin_api.md)**
* **Check out the [Example Scraper](examples/dummy_scraper.js)**

## 🐧 Linux / Arch Installation

### Arch Linux (AUR)
We provide a native `PKGBUILD` for Arch Linux users that compiles the Go binary and sets everything up.
```bash
git clone -b v5 https://github.com/Addereum/mov-cli.git
cd mov-cli/aur
makepkg -si
```

### Universal Linux / macOS (Go Install)
```bash
go install github.com/Addereum/mov-cli@v5
```

### Manual Build
```bash
git clone -b v5 https://github.com/Addereum/mov-cli.git
cd mov-cli
go build -ldflags="-s -w" -o mov-cli .
./mov-cli "lofi hip hop"
```
