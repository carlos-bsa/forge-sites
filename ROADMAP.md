# SiteMan roadmap

Future releases and ideas. Add a line whenever an idea comes up; move it up
when it's decided, and to `CLAUDE.md` (decisions) once it's built.
Current version: see `internal/api/api.go`.

## Next release

- **WordPress multisite, subdomain networks** (asked 2026-12-09 for
  Sandridge). Detect multisite (`MULTISITE`/`SUBDOMAIN_INSTALL` in
  wp-config.php or `wp_blogs`); define `DOMAIN_CURRENT_SITE` etc. for the
  `.test` domain before wp-config.php loads (prepend file, like Pantheon/Lando
  env vars) so a committed live domain doesn't break local; on Pull, also
  rewrite `wp_blogs.domain` and `wp_site.domain` (`sub.live.com` ->
  `sub.sandridge.test`) and run search-replace with `--network`; subsites
  already answer on `*.sandridge.test`. Subsites with their own mapped domain
  (none on Sandridge yet, may come) become a subdomain of the site
  (`brand.com` -> `brand.sandridge.test`), so the existing wildcard serves
  them with no setup. Push does the reverse (never live).
  Subdirectory networks (extra Caddy rewrites) later, if a site needs them.

## Released

- **0.8.9:** Adminer and Database buttons open the browser (0.8.8 opened File Explorer on Windows).
- **0.8.8:** Adminer at `db.test` (auto-login, Database button per site);
  Push never offers live; Pantheon pull/push keep running and can be
  reopened; database login copy buttons, Copy All and Change Password.

## Planned

- **Windows installer instead of a zip** (asked 2026-12-09).
  `SiteMan-Setup-<version>.exe` built in the Release workflow with NSIS
  (runs on Linux CI). Installs per user into `%LOCALAPPDATA%\Programs\SiteMan`
  (no admin prompt), Start menu and optional desktop shortcut, appears in
  Apps & features with an uninstaller (which runs the app's own Uninstall
  steps), and installing a newer version over an older one just upgrades.
  Notes: Carlos can't download .exe files directly, so the release also keeps
  the installer inside a zip; an unsigned installer shows a SmartScreen
  "unknown publisher" warning until we buy a code-signing certificate. Pairs
  well with the parked self-update.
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
