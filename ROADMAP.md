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
- **Pantheon push: LIVE never offered** (Carlos 2026-12-08, security). Today
  a push to live is already refused (app dialog and daemon), but the site's
  Pantheon tab shares one environment picker for Pull and Push and defaults
  to live, so Push looks possible. Change: Push gets its own environment list
  without live (Pull keeps live); the CLI/MCP refusal stays.
- **Pantheon pull/push keeps running and can be reopened** (Carlos
  2026-12-08). Today the progress window runs the command from the app, and
  after closing it there's no way to see whether it finished. Change: the
  pull/push runs as a job in SiteMan in WSL with its own log. Closing the
  window doesn't stop it; the site's Pantheon tab (and Home) shows "Pull
  running..." or the result, and opening it again shows the live output from
  the start. Also survives closing the app. One job per site at a time.
- **Easier database login** (Carlos 2026-12-08). The `siteman` user's
  password is 24 random hex characters, hard to type. Change: on a site's
  Database tab, a copy button next to Host, Port (shown on its own line),
  User, Password and Database, plus "Copy all" (a ready line for HeidiSQL /
  TablePlus / mysql). And a "Change password" option on Services to set an
  easy one (MariaDB only listens on 127.0.0.1 inside WSL); SiteMan then
  updates the MariaDB user and rewrites every site's local config and env
  file by itself.

## Planned

- **Git status per site** (asked 2026-12-08, small). Show the current branch
  on each site (list, Overview, Home's recent sites), a "3 changed" badge for
  uncommitted changes, and ahead/behind its remote. A "New branch" button
  creates and switches to a branch, keeping uncommitted changes. Read with
  `git status --porcelain=v2 --branch` run as the folder's owner (no
  safe.directory warnings), cached and refreshed on the sync loop. No commit,
  pull or push from SiteMan (that stays in the editor/terminal).
- **Redis** (asked 2026-12-08): one shared Redis server, a new part with its
  own card and toggle on Home (off by default). Ubuntu's `redis-server`
  package, run by SiteMan like PHP-FPM (Ubuntu's own service disabled). Each
  site gets its own database number and key prefix, and the local config gets
  `WP_REDIS_HOST/PORT/DATABASE/PREFIX` (plus `CACHE_HOST`/`CACHE_PORT` for
  Pantheon-style env vars), so the Redis Object Cache plugin and Pantheon's
  wp-redis work. The phpredis extension is installed for each PHP version in
  use. Flush button per site.
- **Elasticsearch** (asked 2026-12-08): for ElasticPress, which Pantheon now
  supports (Add Ons page, Performance/Elite plans; docs.pantheon.io/guides/
  pantheon-search/elasticsearch) and WP Engine Smart Search. Official tarball
  (or OpenSearch) run by SiteMan, a part with its own toggle, off by default
  because it needs about 1 GB of RAM. Pantheon defines the constants
  `EP_HOST`, `EP_INDEX_PREFIX` and `EP_CREDENTIALS` before wp-config.php
  loads (sites must not define them again), so SiteMan does the same in its
  prepend file: local `EP_HOST`, a per-site `EP_INDEX_PREFIX`, empty
  credentials. Then the site's committed config works unchanged. Solr is not
  planned (Pantheon ends Solr 3 support in January 2027).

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
