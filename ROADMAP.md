# SiteMan roadmap

Future releases and ideas. Add a line whenever an idea comes up; move it up
when it's decided, and to `CLAUDE.md` (decisions) once it's built.
Current version: see `internal/api/api.go`. Versions stay 0.x until the
redesign, which will be 1.0.

## Next release

(Nothing picked yet.)

## Released

- **0.15.1:** Pantheon page: SSH keys live in the Accounts section (one
  section instead of two); the command box suggests commands, sites and
  environments as you type.
- **0.15.0:** Several Pantheon accounts: log in to each, switch, log one out,
  and give each its own SSH key; a site's pulls and pushes use its account.
- **0.14.4:** Fixed a crash opening a site whose last pull came from a Pantheon
  site other than the linked one.
- **0.14.3:** Fixed a crash in Import Database when clicking the chosen source
  again (other option lists can't be cleared by a second click either).
- **0.14.2:** Shared sites show a QR code: scan it with a phone to open the
  site without typing the password.
- **0.14.1:** About no longer shows the "This start" timings (they made the
  window wider).
- **0.14.0:** Share a site with people outside the team: a Cloudflare link
  (random https address), optional password, stops by itself after a chosen
  time; the database is never changed.
- **0.13.0:** WordPress multisite networks that use subdirectories
  (`site.test/<sub>/`), alongside subdomain networks.
- **0.12.0:** Import Database (site > Database): from the site's Lando app,
  another database on this computer or another server, or a .sql/.sql.gz
  file; snapshot first, WordPress address moved to .test. Home shows when
  Lando is running, with Power Off Lando.
- **0.11.0:** The app updates itself: Home shows when a new version is out,
  Update installs it and reopens SiteMan (About > Check for Updates too).
- **0.10.1:** Git: Switch Branch (local and remote), New Branch from a chosen
  branch, Fetch.
- **0.10.0:** Git per site (branch, changed files, ahead/behind, New Branch);
  Windows installer (`SiteMan-Setup-<version>.exe`, per user, unsigned).
- **0.9.0:** WordPress multisite, subdomain networks (Sandridge): detected
  from wp-config.php, `DOMAIN_CURRENT_SITE` set locally, pull/push rewrite
  `wp_site`/`wp_blogs` (mapped domains become `<label>.<site>.test`).
- **0.8.9:** Adminer and Database buttons open the browser (0.8.8 opened File Explorer on Windows).
- **0.8.8:** Adminer at `db.test` (auto-login, Database button per site);
  Push never offers live; Pantheon pull/push keep running and can be
  reopened; database login copy buttons, Copy All and Change Password.

## Planned

- **Code-signing certificate** (asked 2026-12-10). Sign SiteMan.exe,
  siteman-helper.exe and the installer in the Release workflow so Windows
  stops showing "unknown publisher". Options: Azure Trusted Signing (cheapest
  trusted, about $10/month, needs the company verified), a bought OV
  certificate, or a company self-signed certificate pushed to BSA machines with
  Intune. Needs GitHub secrets (`SIGN_PFX`/`SIGN_PASSWORD`, or Azure's).

- **Team share** (follow-up to 0.14.0's quick share): a named Cloudflare
  tunnel on a BSA domain for stable `<site>-<dev>.share.<domain>` addresses
  that survive restarts, optional Cloudflare Access email login. Needs a
  domain added to a Cloudflare account and a token for SiteMan.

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
  not removed. (Importing a site's database is done, 0.12.0.)

## Ideas (not decided)

- Linux/WSLg build of the app from the same code.
- Mac version: possible later (same Go code, Homebrew services instead of
  WSL), not planned.

## Parked

(Nothing.)

## Not doing

- wordpress-rust (wprs).
- Own PHP or Node builds (PHP comes from ondrej/php, Node from nvm).
