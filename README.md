# agy-composer

Ultra-light pure-Go Antigravity plugin & sidecar (~9–10 MB RSS, ~0% idle CPU, zero external dependencies) that adds live telemetry, aurora glow indicators, and sidebar enhancements to Antigravity Desktop.

## Features

- **Composer Context & Cache Hit Rate**: Displays `% used`, token count (`190k / 512k`), color-coded progress ring (green → yellow → orange → red), compaction count badge (`Nx`), `XX.XX%` prompt cache hit rate, `tok/s` output speed, and a full breakdown popover on hover. Syncs directly with Antigravity's live `contextWindowUsage` while updating via Linux `inotify` for instant feedback.
- **Side Chat (`/btw`) Support**: Tracks both the main composer and open Side Chat panes independently.
- **Sidebar Status & Running Indicators**:
  - Quick Pin / Unpin button on hover (inline Archive hidden, still available in `⋮`).
  - Side Chat and Swarm bee indicators (static when present, pulsing + worker count when actively running).
  - Rotating aurora borders (`1.4s`): warm rainbow when a main session is running, honey-amber when Swarm workers are running, and cool cyan→blue→indigo when a Side Chat is running.
- **Pixel Companions**: 5 draggable, 5-high stackable pixel-art companions above the main composer, each with a signature conditional effect (including the purple cat's rainbow aurora cape), beside 11 day/night pixel habitat props. They doze off when idle, chat autonomously via pixel speech bubbles (OpenAI-compatible / Ollama / Gemini API with offline fallback), and can be configured or toggled off via the in-IDE `🐾` settings popover or `features.pixelCompanions`.
- **Sidebar Improvements**:
  - Pinned sessions do not consume the 6-session unpinned Show Less quota.
  - Auto-hide missing local project groups (`hideMissingProjects`).
  - `Show More / Show Less` (6-item) pagination on standalone Conversations.

## Installation

### Native Antigravity Plugin + Go Sidecar (Recommended)

```bash
./install.sh
```

What this does:
1. Builds `bin/agy-composer` if not already built (zero external Go dependencies).
2. Installs the plugin bundle into `~/.gemini/config/plugins/agy-composer/` (auto-started and supervised by Antigravity Desktop via `sidecar.json`).
3. Patches `~/.local/share/applications/antigravity-2.0.desktop` and `~/.local/bin/antigravity` (with backups in `~/.config/agy-composer/backups/`) to pass `--remote-debugging-port=9229 --remote-debugging-address=127.0.0.1`.
4. Symlinks `~/.local/bin/agy-composer` for CLI usage.

Restart Antigravity Desktop once after initial install so `--remote-debugging-port=9229` is active. Running `./install.sh` or `agy-composer install` again automatically restarts the running sidecar with the updated binary.

### Optional systemd Mode

```bash
./install.sh --systemd
```

### Uninstall

```bash
./uninstall.sh
# or
agy-composer uninstall
```

## CLI & Configuration

```bash
agy-composer status
agy-composer config
agy-composer config features.cache false
agy-composer config features.context false
agy-composer config features.speed false
agy-composer config features.glow false
agy-composer config features.sidebar false
agy-composer config features.pinnedQuota false
agy-composer config features.hideMissingProjects false
agy-composer config features.standaloneShowMore false
agy-composer config features.codeBlock false
agy-composer config features.pixelCompanions false
agy-composer config companions.dayNightMode auto   # auto | day | night
agy-composer config glowMode active        # always | active | off
agy-composer config showExactOnBar true    # compact vs exact numbers
agy-composer config modelLimits.gemini-4-* 512000
```

Config changes in `~/.config/agy-composer/config.json` hot-reload automatically without restarting the sidecar.

## Development

```bash
go test -race -count=1 ./...
go build -trimpath -ldflags="-s -w" -o bin/agy-composer ./cmd/agy-composer
```
