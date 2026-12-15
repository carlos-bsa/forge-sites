# Development

## How it fits together

- **`ForgeSites.exe`** (Windows, Fyne): the app. It talks to ForgeSites in WSL over
  a local API (127.0.0.1:53581, token in `api-token`) and runs WSL commands
  with `wsl.exe`. On open it copies its bundled `siteman` into WSL when the
  hash differs, so a new zip is all an update needs.
- **`siteman`** (Linux): the CLI, and `siteman daemon` is the service
  (`siteman.service`, systemd). It holds the agent (API, sites, settings, logs,
  snapshots, Pantheon) and the parts: embedded Caddy, the `.test` DNS server,
  the PHP-FPM supervisor and Mailpit. Part state lives in `config.json`
  (`web_off`, `dns_off`, `php_off`, `mail_off`); `POST /v1/parts` switches them.
- **`siteman-helper.exe`** (Windows service): answers `.test` on 127.0.0.1:53
  with an NRPT rule so only `.test` lookups go to it; falls back to a
  hosts-file block if port 53 is taken.

Data lives in `~/.local/share/siteman` in WSL (`$SITEMAN_HOME` to move it);
app logs and `crash.log` in `%LOCALAPPDATA%\SiteMan`.

## Code layout

| Path | What |
| --- | --- |
| `cmd/siteman` | CLI; `siteman daemon` is the service |
| `cmd/siteman-app` | Windows app (Fyne), one `page_*.go` per page |
| `cmd/siteman-helper` | Windows service for `.test` names |
| `internal/daemon` | sync loop, parts and the local API |
| `internal/api` | API types and `Version` |
| `internal/web` | Caddyfile generation and the embedded Caddy |
| `internal/php`, `internal/mariadb` | PHP-FPM pools, the MariaDB server |
| `internal/siteenv` | per-site environment variable files |
| `internal/jobs` | background jobs (Pantheon pull/push) with logs |
| `internal/adminer` | the embedded Adminer and its auto-login wrapper |
| `internal/dnsserver`, `internal/hostsfile` | `.test` DNS and the hosts fallback |
| `internal/project`, `internal/versions` | site detection and version rules |
| `internal/pantheon`, `internal/node` | Terminus pull/push, nvm |
| `third_party/glfw` | patched go-gl/glfw (see below) |

## Build

```sh
sudo apt install gcc-mingw-w64-x86-64 zip nsis
./build.sh          # dist/siteman, dist/ForgeSites-windows.zip, dist/ForgeSites-Setup.exe (+ .zip)
go test ./...
```

`third_party/glfw` is a copy of go-gl/glfw with the DirectInput game-controller
scan removed (go.mod `replace`). On some Windows machines that scan held the
window for 20 seconds or more. Keep it.

## Releases

Bump `const Version` in `internal/api/api.go` and push to `main`. The
`Release` workflow (`.github/workflows/release.yml`) builds the Windows zip and
publishes release `v<version>` with `ForgeSites-Setup-<version>.exe` (the NSIS
installer from `installer/siteman.nsi`), the same zipped, and
`ForgeSites-windows-<version>.zip`. A version
that already has a release is skipped.

## Rules the code follows

- The app installs, updates and repairs things itself; nobody should need a
  WSL terminal.
- Never edit `wp-config.php`, and never touch the developer's own Apache or
  nginx configuration.
- Never push to Pantheon live.
- Closing the app stops nothing.
