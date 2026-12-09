# SiteMan roadmap

Future releases and ideas. Add a line whenever an idea comes up; move it up
when it's decided, and to `CLAUDE.md` (decisions) once it's built.
Current version: see `internal/api/api.go`.

## Next release

(Nothing picked yet.)

## Released

- **0.9.0:** WordPress multisite, subdomain networks (Sandridge): detected
  from wp-config.php, `DOMAIN_CURRENT_SITE` set locally, pull/push rewrite
  `wp_site`/`wp_blogs` (mapped domains become `<label>.<site>.test`).

- **0.8.9:** Adminer and Database buttons open the browser (0.8.8 opened File Explorer on Windows).
- **0.8.8:** Adminer at `db.test` (auto-login, Database button per site);
  Push never offers live; Pantheon pull/push keep running and can be
  reopened; database login copy buttons, Copy All and Change Password.

## Planned

- **Share a site with external users** (asked 2026-12-09, like Expose).
  Recommended: **Cloudflare Tunnel** (`cloudflared`, one binary, outbound
  only, no router/firewall setup, free). Two modes: *Quick share* (no
  account, random `*.trycloudflare.com` URL, one click, gone when stopped)
  and *Team share* later (named tunnel on a BSA domain, stable
  `<site>-<dev>.share.<domain>` URLs, optional Cloudflare Access email
  login). A Share button per site with Copy URL, Stop, optional password
  (Caddy basic auth) and auto-stop after N hours. The WordPress part is the
  real work: when a request comes in on the share host, the env prepend file
  defines `WP_HOME`/`WP_SITEURL` for it and an output buffer rewrites leftover
  `.test` URLs, so the database is never changed. Multisite: main site only
  at first. Alternatives considered: ngrok (polished, free tier shows a
  warning page and has limits, paid per user), Expose (PHP-based, needs PHP
  CLI, custom subdomains need its paid plan or a self-hosted server),
  Tailscale Funnel (free, needs an account per dev, few ports), self-hosted
  frp/sish on a VPS (full control, a server to maintain).

- **Multisite subdirectory networks** (extra Caddy rewrites), when a site
  needs them.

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
