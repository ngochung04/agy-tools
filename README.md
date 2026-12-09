<div align="center">
  <p>
    <img src="assets/companions/kero.svg" alt="Kero" width="38" height="35" />&nbsp;&nbsp;
    <img src="assets/companions/mimi.svg" alt="Mimi" width="38" height="35" />&nbsp;&nbsp;
    <img src="assets/companions/yuzu.svg" alt="Yuzu" width="38" height="35" />&nbsp;&nbsp;
    <img src="assets/companions/mochi.svg" alt="Mochi" width="38" height="35" />&nbsp;&nbsp;
    <img src="assets/companions/poko.svg" alt="Poko" width="38" height="35" />
  </p>
  <h1>agy-composer</h1>
  <p>
    <strong>Live telemetry, rotating aurora indicators, titlebar quota, and pixel companions for Antigravity Desktop.</strong>
  </p>
  <p>
    Pure Go · Linux / macOS / Windows · ~9 MB RAM · ~0% idle CPU · Never modifies <code>app.asar</code>
  </p>
  <p>
    <a href="#ui-demo">UI Demo</a> ·
    <a href="#quick-install">Install</a> ·
    <a href="#features">Features</a> ·
    <a href="#cli--configuration">Configuration</a> ·
    <a href="#uninstall">Uninstall</a>
  </p>
</div>

---

## UI Demo

<p align="center">
  <img src="assets/demo-ui.png" alt="agy-composer UI Demo — Live Composer Telemetry, Aurora Glow, and Pixel Companions in Antigravity Desktop" width="100%" />
</p>

---

## Quick Install

### Linux & macOS *(one-line prebuilt binary, no Go required)*

```bash
curl -fsSL https://raw.githubusercontent.com/ngochung04/agy-tools/main/install.sh | sh
```

### Windows *(PowerShell, no Go required)*

```powershell
irm https://raw.githubusercontent.com/ngochung04/agy-tools/main/install.ps1 | iex
```

### After Installing

- **Linux & Windows:** Restart Antigravity Desktop once so the local loopback CDP flag (`127.0.0.1:9229`) becomes active.
- **macOS:** Quit Antigravity Desktop and launch it via `antigravity` (using the installed wrapper) or:
  ```bash
  open -a Antigravity --args --remote-debugging-port=9229 --remote-debugging-address=127.0.0.1
  ```
  *(macOS `.app` bundles are never modified so Code Signature / Gatekeeper stay intact.)*

Re-running the installer automatically upgrades and restarts the running sidecar.

### Alternative Install Options

```bash
# Linux optional systemd user service mode:
curl -fsSL https://raw.githubusercontent.com/ngochung04/agy-tools/main/install.sh | sh -s -- --systemd

# From a cloned repo (requires Go >= 1.22):
./install.sh          # Linux / macOS
.\install.ps1         # Windows PowerShell

# From a standalone downloaded binary:
chmod +x ./agy-composer && ./agy-composer install
```

<details>
<summary>What <code>install</code> changes on your system (fully reversible)</summary>

1. Installs the plugin bundle + Go sidecar binary to `~/.gemini/config/plugins/agy-composer/` (auto-supervised by Antigravity Desktop via `sidecar.json`).
2. Configures the local CDP flag (`--remote-debugging-port=9229 --remote-debugging-address=127.0.0.1`) with automatic backups in `~/.config/agy-composer/backups/`:
   - **Linux:** Patches `.desktop` launcher (`~/.local/share/applications/`) and wraps `~/.local/bin/antigravity`.
   - **macOS:** Installs `~/.local/bin/antigravity` wrapper calling `open -a Antigravity --args ...` without touching `/Applications/Antigravity.app`.
   - **Windows:** Patches Antigravity Start Menu / Desktop `.lnk` shortcuts and installs `%LOCALAPPDATA%\agy-composer\bin\antigravity.cmd`.
3. Exposes `agy-composer` on your `PATH` (`~/.local/bin/agy-composer` on Linux/macOS, `%LOCALAPPDATA%\agy-composer\bin\agy-composer.exe` on Windows).
4. **Never modifies `app.asar`** or any Antigravity installation files.

</details>

---

## Features

### Composer Telemetry & Hover Breakdown
- **Context Ring**: Live `% used` and token count (`190k / 512k`) with color-coded thresholds (`<70%` green → `70–84%` amber → `≥85%` red).
- **Cache, Compaction & Speed**: Shows prompt cache hit rate (`⚡ 94.20%`), compaction counter (`2×`), and live output speed (`68 tok/s`).
- **Hover Popover & Side Chat**: Hover for a full telemetry breakdown; tracks the main composer and Side Chat (`/btw`) panes independently via live file watching (`inotify` on Linux, `kqueue` on macOS, low-overhead stat watcher on Windows).

### Titlebar Quota Pill
- Displays remaining **5-hour** and **weekly** quota with live reset countdown right in the window titlebar, automatically highlighting warn/critical levels.

### Sidebar Status & Rotating Aurora Borders
- **3 Running States** (`2.8s` smooth rotating border, `prefers-reduced-motion` aware):
  - **Soft Aurora** (`violet → pink → mint`) when the main session is running.
  - **Honey-Amber** (`gold → amber → orange`) + pulsing `🐝 N` worker badge when Swarm workers are active.
  - **Cool Cyan-Indigo** (`cyan → blue → indigo`) when only a Side Chat (`/btw`) is running.
- **Cleaner Sidebar Navigation**:
  - Hover Quick Pin / Unpin button (inline Archive hidden, still accessible via `⋮`).
  - Pinned sessions do not consume the 6-item Show Less quota.
  - Auto-hides missing local project groups (`hideMissingProjects`) and adds `Show More / Show Less` pagination for standalone conversations.

### Pixel Companions (`🐾`)
5 draggable, 5-high stackable pixel-art pets living in an 11-prop day/night habitat above the main composer:

| Companion | Species | Signature Effect |
| :--- | :--- | :--- |
| <img src="assets/companions/mochi.svg" alt="Mochi" width="24" height="22" valign="middle" /> **Mochi** | Purple Cat | 🌈 Aurora Cape |
| <img src="assets/companions/yuzu.svg" alt="Yuzu" width="24" height="22" valign="middle" /> **Yuzu** | Shiba | 🔥 Cheer Scarf |
| <img src="assets/companions/kero.svg" alt="Kero" width="24" height="22" valign="middle" /> **Kero** | Mint Frog | 🪷 Lotus Hat |
| <img src="assets/companions/poko.svg" alt="Poko" width="24" height="22" valign="middle" /> **Poko** | Sky Owl | 🌙 Starlight Hat |
| <img src="assets/companions/mimi.svg" alt="Mimi" width="24" height="22" valign="middle" /> **Mimi** | Peach Bunny | 🌸 Blossom Crown · ☁️ Dream Cloud |

- Reacts to live agent activity (Swarm bees, `/boost` power-up aura, idle dozing).
- Optional autonomous pixel speech bubbles via **Ollama**, **OpenAI-compatible**, or **Gemini API** (with multi-key rotation, usage tracking, and built-in offline fallback).
- Configure or disable anytime from the in-IDE **`🐾`** settings popover.

### Chat & Editor Polish
- Renders formatted user code blocks cleanly (including blocks containing autolinked URLs or inline elements).
- Enhances the model picker for faster switching.

---

## CLI & Configuration

```bash
agy-composer status          # Check plugin, launcher, daemon & CDP status
agy-composer config          # Print current ~/.config/agy-composer/config.json
agy-composer start | stop    # Manually start or stop the background daemon
```

Every setting in `~/.config/agy-composer/config.json` **hot-reloads automatically** without restarting the sidecar:

```bash
# Toggle individual features (all default to true)
agy-composer config features.context false
agy-composer config features.cache false
agy-composer config features.speed false
agy-composer config features.glow false
agy-composer config features.titlebarQuota false
agy-composer config features.sidebar false
agy-composer config features.pinnedQuota false
agy-composer config features.hideMissingProjects false
agy-composer config features.standaloneShowMore false
agy-composer config features.codeBlock false
agy-composer config features.modelPicker false
agy-composer config features.pixelCompanions false

# Appearance & behavior
agy-composer config glowMode active                  # always | active | off
agy-composer config showExactOnBar true              # exact tokens vs compact (190k)
agy-composer config companions.dayNightMode auto     # auto | day | night
agy-composer config modelLimits.gemini-4-* 512000    # custom context window override
```

---

## Uninstall

Restores backed-up launchers, stops the sidecar/service, and removes the plugin cleanly:

```bash
agy-composer uninstall
# or from a cloned repo:
./uninstall.sh        # Linux / macOS
.\uninstall.ps1       # Windows PowerShell
```

---

## Development

```bash
go test -race -count=1 ./...
go build -trimpath -ldflags="-s -w" -o bin/agy-composer ./cmd/agy-composer
```
