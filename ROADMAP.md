# SiteMan roadmap

Future releases and ideas. Add a line whenever an idea comes up; move it up
when it's decided, and to `CLAUDE.md` (decisions) once it's built.
Current version: see `internal/api/api.go`.

## Next release

- **Adminer as the built-in database tool** (Carlos chose it 2026-12-08 over
  phpMyAdmin: one file, no setup, easy to keep updated; plugins cover missing
  exports). Served by SiteMan's PHP at `db.test`, logged in automatically with
  the `siteman` user; a Database button on each site opens its database.
  Maybe later: an "Open in HeidiSQL/TablePlus" button.

## Planned

- **WP Engine sync:** pull/push database and files through WP Engine's SSH
  gateway with wp-cli and rsync, like Pantheon (never to production).
- **Import an existing setup:** Setup offers "Import" or "Start fresh" for a
  machine that already has nginx/MariaDB sites; old services are disabled,
  not removed.

## Ideas (not decided)

- Linux/WSLg build of the app from the same code.
- Mac version: possible later (same Go code, Homebrew services instead of
  WSL), not planned.

## Parked

- **App self-update** (latest.json + zip, read-only token). Designed; code on
  branch `updater-later`. Waiting on: where releases are hosted for teammates.

## Not doing

- wordpress-rust (wprs).
- Own PHP or Node builds (PHP comes from ondrej/php, Node from nvm).
