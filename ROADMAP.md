# SiteMan roadmap

Future releases and ideas. Add a line whenever an idea comes up; move it up
when it's decided, and to `CLAUDE.md` (decisions) once it's built.
Current version: see `internal/api/api.go`.

## Next release

- _Nothing picked yet._

## Planned

- **WP Engine sync:** pull/push database and files through WP Engine's SSH
  gateway with wp-cli and rsync, like Pantheon (never to production).
- **Import an existing setup:** Setup offers "Import" or "Start fresh" for a
  machine that already has nginx/MariaDB sites; old services are disabled,
  not removed.

## Ideas (not decided)

- **Built-in database tool** (asked 2026-12-08). Options:
  - **Adminer** (leading option): one PHP file, served by SiteMan's own PHP at
    `db.test`, logged in automatically with the `siteman` user, and a
    "Database" button on each site opens its database directly. Tiny to ship
    and update.
  - **phpMyAdmin**: the one everyone knows, but much bigger (about 15 MB) and
    needs config and updates.
  - **An "Open in…" button** for a desktop app the developer already has
    (HeidiSQL, which is free on Windows, or TablePlus, DBeaver, Beekeeper
    Studio), with the connection filled in. Could come alongside Adminer.
  - **Our own viewer in the app** (tables, browse, run SQL): the most work,
    only worth it if the others fall short.

- Linux/WSLg build of the app from the same code.
- Mac version: possible later (same Go code, Homebrew services instead of
  WSL), not planned.

## Parked

- **App self-update** (latest.json + zip, read-only token). Designed; code on
  branch `updater-later`. Waiting on: where releases are hosted for teammates.

## Not doing

- wordpress-rust (wprs).
- Own PHP or Node builds (PHP comes from ondrej/php, Node from nvm).
