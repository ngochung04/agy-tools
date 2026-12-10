# agy-tools Workspace Rules

## Auto-Build & Reinstall After Code Updates

After making any code, UI, CSS/JS bundle, asset, or plugin manifest update in this repository (`cmd/`, `internal/`, `assets/`, `plugin.json`, `sidecars/`), **always build and reinstall automatically** before finishing — do NOT wait for the user to ask to install:

1. Run tests (use `~/.local/go/bin/go` if `go` is not in `PATH`):
   ```bash
   go test -race -count=1 ./...
   ```
2. Rebuild the release binary:
   ```bash
   go build -trimpath -ldflags="-s -w" -o bin/agy-composer ./cmd/agy-composer
   ```
3. Reinstall and reload the live sidecar immediately:
   ```bash
   ./bin/agy-composer install
   ```
4. Confirm the updated sidecar is running and connected (`./bin/agy-composer status`).

*(Skip build/install only when changes are strictly documentation, specs, or standalone preview artifacts that do not affect the binary or injected bundle.)*
