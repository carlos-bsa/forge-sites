# ForgeSites (formerly SiteMan): project notes

Read this before changing anything. It records **what ForgeSites is, the
decisions behind it and the rules the code must keep**, so the reasoning
isn't lost between people or AI sessions. When a decision changes, update
this file in the same commit. User docs are in `docs/`; how to build and
release is in `docs/development.md`.

## What it is and who it's for

ForgeSites is a local dev tool for the Blacksmith (BSA) team: WordPress and PHP
sites served natively inside WSL Ubuntu, **without Lando**. It is a sibling of
LandoMan (Carlos's Lando GUI); it shares code ideas, not the app.

- Users are teammates leaving Lando. They should need **no WSL or terminal
  knowledge**.
- Sites live in `/var/www/websites/<folder>` and open as `<folder>.test`.
- Staging/hosting is mostly **Pantheon**, plus many **WP Engine** sites.
- Code lives in **Bitbucket**; the team clones into WSL and pushes there.
  ForgeSites' own repo is `carlos-bsa/forge-sites` on GitHub (public since
  2026-12-17 so GitHub Actions is free, never commit a secret; was
  `carlos-bsa/siteman`, renamed 2026-12-15, GitHub redirects the old name).
  The releases repo is `carlos-bsa/forge-sites-releases` (was `siteman-releases`; see Name).

## Shape

- **Windows app** `ForgeSites.exe` (Go + Fyne): the control panel, shipped as a
  zip. All sites and services run inside WSL.
- **`forgesites`** (Linux, Go): CLI + daemon, run as **`forgesites.service`**
  (plain system unit, not `forgesites@user`).
- **`forgesites-helper.exe`**: Windows service for `.test` DNS (127.0.0.1:53 + an
  NRPT rule for `.test` only; hosts-file block fallback if 53 is taken).
- Architecture follows Flock's approach (embedded Caddy, built-in DNS,
  supervisor). Flock is AGPL: **ideas only, no code**.
- A Linux/WSLg build of the app comes from the same code; Windows first.
  Mac: not planned.

## Rules (do not break)

1. **The app does every install, update and repair itself.** Never make
   "open a terminal and run X" or "run Setup again" the fix. Fix the cause so
   ForgeSites self-heals. On open, the app copies its bundled `forgesites` into WSL
   when the hash differs (and re-runs root setup), and installs Mailpit if
   missing, so an update is just a new zip.
2. **Never edit `wp-config.php`** (Pantheon commits it). ForgeSites writes the
   local file it loads (`wp-config-local.php`) between `// BEGIN ForgeSites` and
   `// END ForgeSites`, kept out of git via `.git/info/exclude`. A local file
   ForgeSites didn't write is left alone until the user picks "Let ForgeSites manage
   it" (keeps a `.before-forgesites` copy).
3. **Never touch the developer's own Apache/nginx configs** (no vhosts, no
   edits). Choosing them on the Web card only stops Caddy and frees the ports.
4. **Never push to Pantheon live.** The MCP server can pull but never push.
5. **Closing the app stops nothing.** Developers use the per-part toggles.
6. **No automatic downloads** of MariaDB versions; the user chooses.
7. WSL root steps go through `wsl -u root`; no sudo passwords.

## Decisions, by area

**Name: ForgeSites (2026-12-15).** Carlos renamed the app from SiteMan to
ForgeSites and chose to rename **everything, inside WSL too**. Two steps:
0.21.0 renamed what people see; 0.22.0 renamed the inside. Every install
from before moves itself over; keep these compatibility pieces until Carlos
says SiteMan installs are gone:
- **Updates from SiteMan.** 0.20.1 and older only look for
  `SiteMan-Setup-<v>.exe` / `SiteMan-windows-<v>.zip`, so every release also
  carries those (the same installer; a zip whose exe is named `SiteMan.exe`).
  The updater takes ForgeSites-* first; a portable copy keeps its own exe
  name (`swapFiles`). The releases repo was renamed `siteman-releases` ->
  `forge-sites-releases` by Carlos after 0.22.1 (2026-12-15). Builds up to
  0.22.1 have the old name baked in and reach it through GitHub's redirect
  (0.22.1's own publish to the old name landed there), so **never create a
  repo named `carlos-bsa/siteman-releases`**: it would cut them off. (0.22.0
  was built with a wrong, nonexistent repo and never published there.)
- **Installer.** Uninstall key `...\Uninstall\ForgeSites`; an old
  `...\Uninstall\SiteMan` install's folder (SiteMan.exe, siteman,
  siteman-helper.exe) and key are removed, SiteMan shortcuts too, and a
  desktop shortcut is kept if either existed.
- **WSL** (`internal/setup` `fromSiteMan`, run by setup, which the app runs
  whenever the bundled binary changes): stops and removes `siteman.service`,
  `50-siteman.rules`, `resolved.conf.d/siteman.conf`; moves
  `~/.local/share/siteman` to `~/.local/share/forgesites` and leaves a link at
  the old name; `/usr/local/bin/siteman` becomes a link to
  `/usr/local/bin/forgesites` (old Claude configs, Terminus wrappers).
  Until then `paths.Root` (and the app's `dataDirScript`) use the old folder
  while only it exists; the probe reports `sha=siteman` so the app runs the
  move. `SITEMAN_HOME` still works.
- **Files in sites.** wp-config-local.php and the hosts block accept the
  `SiteMan` markers and rewrite them as `ForgeSites`; the Terminus wrapper
  accepts "Added by SiteMan". Sites get every `FORGESITES_*` variable also as
  `SITEMAN_*` (teams' own configs read those). `config.json`'s
  `mariadb_source: "siteman"` reads as `"forgesites"`. The MariaDB login keeps
  its user name (old installs: `siteman`, so saved Navicat connections keep
  working; new: `forgesites`).
- **Windows.** `%LOCALAPPDATA%\SiteMan` and Fyne's preferences
  (`agency.blacksmith.siteman`) are renamed on start (`rename.go`); the Run
  value `SiteMan` becomes `ForgeSites`. The `.test` helper is now
  `ForgeSitesHelper` (Program Files/ProgramData `ForgeSites`, NRPT comment
  `ForgeSites`); while the old one is installed Home shows "Update the .test
  helper" with Update It (0.22.2: Carlos saw "SiteMan" in 0.22.1, so the
  banner no longer names it) (one UAC prompt; the new
  `install` removes the old service, rule and folders and keeps sites.txt),
  and the app keeps feeding the old sites.txt. Claude Code/Desktop: an old
  `siteman` MCP entry counts as connected and Connect replaces it.

**Startup and parts (0.8.0).** One `forgesites.service` with a toggle per part,
not separate units. The light agent (API, sites, settings, logs, snapshots,
Pantheon; holds **no ports**) starts when the app opens. The heavy parts wait
for their toggle: web (Caddy / user's Apache or nginx / off), `.test` DNS,
PHP-FPM, Mailpit. State in `config.json` (`web_off`, `dns_off`, `php_off`,
`mail_off`), `POST /v1/parts`, `forgesites parts`. Home has an on/off switch per
card (0.20.0; was Turn On/Off) plus Start All / Stop All. General has per-part "Start when the app
opens" ticks, **all off by default**. "Start ForgeSites with WSL" is opt-in.
HTTP/HTTPS ports are configurable (URLs then carry the port).

**Redis and Elasticsearch (0.16.0).** Two more parts, **off by default**
(`redis_on`, `search_on` in config.json; `forgesites parts redis=on search=on`),
left out of Start All (Stop All stops them), General ticks default off. One
server each for every site, on 127.0.0.1 (6379, 9200; `Ports.Redis`,
`Ports.Search`), no login. Nothing is assigned by hand: while a part is on,
every PHP site gets its own space. **Redis:** Ubuntu's `redis-server` (apt,
the user's Turn On runs `forgesites redis install` as root, which also installs
`phpX.Y-redis` for every PHP version and disables Ubuntu's `redis-server`
service), run by the daemon with `--databases 256`, data in `<root>/redis`.
Each site gets a database number kept in `config.RedisDBs` (lowest free from
1, never reshuffled) and prefix `<site>:`, written as `WP_REDIS_*` and
`WP_CACHE_KEY_SALT` in ForgeSites' local config, `FORGESITES_REDIS_*` env vars,
and `CACHE_HOST/PORT/PASSWORD/DB` for Pantheon-env sites (WP Redis).
Per-site Flush (`POST /v1/sites/{name}/redis/flush`, FLUSHDB on its number).
**Elasticsearch:** Elastic's own tarball (bundled Java), downloaded on the
user's click (line 8 or 7.17; newest from artifacts-api, pinned fallback;
SHA-512 checked) into `<root>/elasticsearch/<version>`, run by the daemon as
the user (refuses root) with its own `ES_PATH_CONF`, single node, security,
ML and GeoIP off, disk watermarks off, 512 MB heap; data per major version.
`config.Search` picks the version (`POST /v1/search/version`). Its constants
`EP_HOST`/`EP_INDEX_PREFIX` (`<site>-`) go in the **env prepend file**, not
wp-config-local.php: Pantheon defines them before wp-config.php, so sites
must not define them again. Settings appear only while the part is on.
Services page and Home cards show Connect a tool (host, port, URL, copy
buttons) for Navicat, RedisInsight, Elasticvue and the like.

**First-run setup tools (0.22.9).** Carlos: Set up this computer also
installs **Terminus (with wp-cli), Claude Code and nvm**; "the rest are on
demand only" (Redis, Elasticsearch, Node versions stay on their switches and
pages). `cmd/forgesites-app/firstrun_tools.go`: three steps after the
Windows ones (a failed download never holds up the sites), each reading the
tool's own `status --json` first and skipping what's there. Terminus runs
`pantheon prepare` as root and `pantheon install` as the user only when
Terminus or wp-cli is missing (a user's own Terminus is kept); a Claude Code
the step installed is also connected (`ai connect`), one already there is
left as it is.

**PHP.** ondrej/php PPA via apt; Ubuntu's `phpX.Y-fpm` services are disabled;
the daemon runs the `php-fpmX.Y` binaries with its own pools and ini. No own
PHP builds. A site's version comes from `pantheon.yml` or is pinned. The
`php` command in WSL is a shim (`/usr/local/bin/php` -> forgesites) that runs the
PHP of the site whose folder you're in. Default PHP comes from Ubuntu's `php`
alternative on first start.

**MariaDB.** One server for every site: Ubuntu's system MariaDB (systemd runs
it); setup creates a `forgesites` user (password in `<root>/mariadb-login.json`).
If none exists, Setup asks which version to install. `pantheon.yml`'s DB
version is only shown. A site can move to another version, which runs on its
own port: `3000 + (major-9)*100 + minor` (10.4 -> 3104, 11.4 -> 3204).
Database name = site name with `-` -> `_`.

**Database login (0.8.8).** The Database tab has copy buttons for database,
host, port, user, password, plus Copy All. The `forgesites` user's password can
be changed (Database tab or Services): letters, digits, `_`, up to 32;
`POST /v1/mariadb/password` runs `ALTER USER` (no GRANT OPTION needed) on
every server in use, saves `mariadb-login.json`, and the next sync rewrites
every wp-config-local.php, env file and Adminer's login.

**Adminer (0.8.8).** Chosen by Carlos over phpMyAdmin (one file, no setup).
Adminer is embedded in the binary (`internal/adminer/adminer.php`, no
download) and written to `<data>/adminer/` with an `index.php` wrapper that
logs in with `login.json` (first visit, or `?db=<name>[&port=]` from a site's
Database button) and logs in again by itself once if the session expired
(`forgesites_retry`). Served at `db.<tld>` by the default PHP's pool (kept
running even with no site on it); Caddy refuses addresses other than
127.0.0.0/8, ::1 and WSL's 172.16.0.0/12. A site named `db` wins over it.
To update Adminer: replace adminer.php with the new `adminer-X-mysql-en.php`
release and bump `adminer.Version`.

**Multisite (0.9.0, subdirectories 0.13.0).** Subdomain networks (Sandridge)
and subdirectory networks. Detected from
`MULTISITE`/`SUBDOMAIN_INSTALL` in wp-config.php (or its parent folder). The
local config defines `DOMAIN_CURRENT_SITE` = the `.test` host and **not**
`WP_HOME`/`WP_SITEURL`; if the committed wp-config.php hardcodes a domain,
the env prepend file defines `DOMAIN_CURRENT_SITE` first (`defined() ||
define()`). Subsites answer on the existing `*.<site>.test` wildcard. A mapped
domain becomes `<first label>.<site>.test`. Pull/push rewrite `wp_site` and
`wp_blogs` with SQL (they hold bare domains, so search-replace misses them),
then search-replace each pair with `--url=`. Multisite needs ports 80/443
(a Problem is shown otherwise). Subdirectory networks (`SUBDOMAIN_INSTALL`
false) get `web.Site.Subdir`: Caddy rewrites `/<sub>/wp-(admin|content|includes)/...`
and `/<sub>/*.php` to the root when no such file exists, and redirects
`/<sub>/wp-admin` to `/<sub>/wp-admin/`, like WordPress's .htaccess rules
(tested against real Caddy + php-fpm in `internal/web/subdir_test.go`, run
with `FORGESITES_TEST_PHPFPM=/usr/sbin/php-fpm8.3`). Pull/push/import need
nothing extra: paths stay, only domains change.

**Git (0.10.0).** Per site: branch, changed-file count, ahead/behind the
upstream (as of the last fetch; ForgeSites never fetches). `internal/gitstat`
runs `git --no-optional-locks status --porcelain=v2 --branch` **as the
folder's owner** (the daemon is root: avoids "dubious ownership" and keeps
`.git` files theirs), cached 8s, filled in `GET /v1/sites`. Only write:
`GET .../git/branches` (local + remote, newest first),
`POST .../git/switch` (a remote branch gets a local tracking branch),
`POST .../git/branch` (`git switch --no-track -c <name> <base>`, base picked
by the user, local or remote) and `POST .../git/fetch` (`fetch --all --prune`,
ssh BatchMode so it fails instead of prompting). Changes come along; a clash
is reported with the files. ForgeSites never commits, pulls or pushes.

**Database import and Lando (0.12.0).** Database tab > Import Database:
from the site's Lando app, another database on this computer's MariaDB
(listed and dumped as root over the socket), another server, or a
.sql/.sql.gz file. Runs as a job (`forgesites db import`, kind "import";
password passed in `FORGESITES_IMPORT_PASSWORD`, never in args). Shares the
pull's `replaceDB` (snapshot first, recreate, import) and drops `DEFINER=`
clauses while streaming (ForgeSites' user has no SUPER; pulls get this too).
WordPress: multisite domains via `pullNetwork`, else the old `home` host ->
`.test`, then wp search-replace. **Lando is reached through Docker as root**
(`internal/lando`; the lando CLI refuses root): containers labelled
`io.lando.container=TRUE`, app matched by `io.lando.src` or the project name
from `.lando.yml`, the `database` service; a stopped one is started for the
import and stopped after. `Status.Lando` lists running apps (docker ps every
15s, in the background); Home shows "Lando is running" with **Power Off
Lando** (`POST /v1/lando/poweroff` stops every Lando container, like `lando
poweroff`; falls back to Windows lando.exe when Docker in WSL sees none).

**Sharing (0.14.0).** Site header > Share: a **Cloudflare quick tunnel**
(chosen over ngrok, Expose, Tailscale Funnel and a self-hosted frp/sish;
see ROADMAP). `internal/share`: `cloudflared` (one binary from its GitHub
releases, downloaded into `<root>/cloudflared` on the first share, the user's
click) runs `tunnel --no-autoupdate --url http://<proxy>` and prints a random
`https://*.trycloudflare.com`; a Go reverse proxy on 127.0.0.1:<random>
sends requests to the site's own URL on 127.0.0.1 with the `.test` Host, so
**the database is never changed**: text responses (HTML, CSS, JS, JSON, XML,
up to 32 MB), `Location`, `Link` get the `.test` address swapped for the
public one (with either scheme, `//`, `\/\/` and URL-encoded forms),
cookies lose their `Domain`, and form/JSON request bodies plus
`Referer`/`Origin` are swapped back. Optional password (basic auth, any user
name; checked in the proxy, the `Authorization` header is not passed on),
`X-Robots-Tag: noindex`. Phone testing (0.14.2): the shared dialog shows
a QR code (`skip2/go-qrcode`) of `<url>/?forgesites_key=<password>`; the proxy
trades a right key for a `forgesites_share` cookie (a random per-share token,
HttpOnly, Secure, never passed to the site) and redirects without the key.
Only that one site is reachable. Shares live in the
daemon's memory (`POST`/`DELETE /v1/sites/{name}/share`, `Status.Shares`):
they end at their time limit (1h..1 day or never), on Stop, when the site is
removed, or when the daemon stops (cloudflared gets SIGTERM via Pdeathsig).
The proxy port is held only while sharing. "Team share" (named tunnel on a
BSA domain, stable addresses) is not built: it needs a domain on Cloudflare.

**Clone a site (0.17.0).** Add Site has two modes: a folder in WSL, or
**Clone a Git repository** (Carlos). `internal/gitclone` parses SSH/HTTPS/
`ssh://` addresses (strict: no option injection, `--` before the URL) and
rewrites them to the protocol picked; `forgesites clone <addr> [--https]
[--folder] [--name] [--php] [--secure]` clones into the **first scan
folder** as the user with `GIT_TERMINAL_PROMPT=0` and `ssh -o BatchMode=yes
-o StrictHostKeyChecking=accept-new` (never prompts; failures become hints:
add your SSH key / no saved HTTPS login), removes a half-made folder, then
adds the site (or just syncs). The app runs it through `runuser -l <user>`
as root after making sure the sites folder exists and is writable by the
user (chown only when it isn't). `forgesites ssh-key --create` gives the
user's public key (makes `~/.ssh/id_ed25519` if none) for Copy My SSH Key.
ForgeSites still never commits, pulls or pushes.

**Cleanup of gone sites (0.18.0).** `internal/daemon/cleanup.go`, a pass
at most every 5 minutes after a sync. A site is alive while its folder
exists; `<root>/sites-known.json` keeps each name's last-seen time, database
and version (names found only on disk, from before 0.18, start waiting when
first found). **No pass runs while a scan folder can't be read.** Gone for
`GoneAfter` (1h): its logs (php-, site- and rolled site-<ts>, share-), env
file, finished jobs, its `config.Sites` entry; its Redis database (flushed,
number freed) and `<site>-` indexes (not a longer live site's, e.g.
acme-shop-) once those servers are up. Gone for `DeleteAfter` (24h): its
database is dropped (unless a live site uses it) and snapshots removed;
**Carlos chose automatic deletion** over keeping them (2026-12-11). Until
then `Status.Leftovers` puts a Home banner with Delete Now
(`DELETE /v1/leftovers/{name}`).

**WP Engine (0.19.0).** **Pull only** (Carlos): nothing is ever sent to
WP Engine. `internal/pantheon/wpengine.go`. `config.Site.WPEngine` lists
linked install names; `<root>/wpengine.json` keeps each install's key and
WordPress address. Linking (`POST /v1/sites/{name}/wpengine`) tries **every**
`~/.ssh` key that has a `.pub` (in parallel, `ssh -i key -o
IdentitiesOnly=yes -o BatchMode=yes` to `<i>@<i>.ssh.wpengine.net`, `wp
option get home`) and keeps the first that answers: WP Engine keys belong
to a login, teammates with two logins have two keys (Carlos), one key per
login is enough. Pull (`POST .../wpengine/pull`, job running `forgesites
wpengine pull <site> --from <i> [--db] [--uploads] [--code]`): the DB goes
through the import pipeline (`Source.WPEngine`: snapshot, `wp db export -`
over ssh, definers dropped, multisite/home -> .test, plus
`<i>.wpengine.com`/`.wpenginepowered.com`); files with rsync from
`/sites/<i>/wp-content/` (uploads; plugins/themes/mu-plugins with --code;
`cache/` skipped).

**Media from live (0.19.0).** Carlos: pull only the DB and still see
images. Per site `media_proxy` + `media_from` (`POST /v1/sites/{name}/media`,
`forgesites media`): Caddy `reverse_proxy`s `/wp-content/uploads/*` that is
**not a file** here and not `*.php` to the origin, Host = upstream, Cookie
dropped up, Set-Cookie dropped down. Origin: typed address (checked by
`web.MediaOrigin`), else first linked WP Engine install's home, else
`https://live-<pantheon>.pantheonsite.io`. Nothing saved locally. Tested
with real Caddy in `internal/web/media_test.go`.

**Tools: video compression (0.23.0, Carlos).** A sixth rail place,
**Tools** (`toolsPlace`, list and detail like Hosting), holds tools that
aren't services; the first is Video compression (`page_video.go`,
`internal/video`). ffmpeg/ffprobe from Ubuntu's apt (`forgesites video
install`, run as root on the user's click; no own builds). `forgesites video
compress <file>` runs as the user (the new file is theirs) and writes
`<name>-optimized.<ext>` next to the original (never overwrites it; `-2`,
`-3`...), removing a half-made file on failure or Cancel (`video cancel`
SIGTERMs the pid in `<root>/video.pid`). Presets are the commands Carlos
used by hand: MP4 = libx264 slow, CRF 23, high@4.2, yuv420p, faststart,
AAC 128k; WebM = VP9 CRF 35 `-b:v 0 -row-mt 1`, Opus 128k; quality moves
the CRF (MP4 20/23/28, WebM 31/35/40); `--no-audio` = `-an`; `--width`
only scales down, and MP4 always rounds sizes to even (yuv420p). Progress
lines are "Compressing N% · m:ss of m:ss" ended by `\r`
(`video.ParseProgress` feeds the app's bar). Tested against real ffmpeg in
`internal/video/video_test.go`.

**HTTPS.** Caddy internal CA, trusted per user on Windows (`certutil -user`).

**Mail.** Mailpit at `mailpit.test`; PHP `mail()` via `forgesites sendmail`;
WP Mail SMTP via `WPMS_*` constants in the local config.

**Node.** Only through the user's **nvm** (no own Node downloads).

**Env vars (0.8.7).** Per site, via `<data>/env/<site>.php` as
`auto_prepend_file`, in PHP-FPM (Caddy `PHP_VALUE`) and in the php/wp CLI.
Always `FORGESITES=1` + `FORGESITES_DB_*`, `FORGESITES_URL`, `FORGESITES_SMTP_*`; plus
switchable per Pantheon site the Lando-style set (`PANTHEON_ENVIRONMENT=lando`,
`DB_*`, keys and salts), so teams' own `wp-config-local.php` or Pantheon's
`wp-config.php` work. The file must be readable by php-fpm (0644/0755 when
running as root).

**Pantheon.** Terminus + rsync. Pantheon page: install Terminus, machine-token
login, add SSH key, run commands. Per site: pull/push database and files,
fresh backup by default, wp-cli search-replace, automatic snapshot before
every pull (last 5 kept). Code is never pulled/pushed (that's git).
**Run a command (0.15.1):** type-ahead suggestions (`completeEntry`,
`terminusSuggest` in `cmd/forgesites-app/complete.go`) are an inline list under
the box, **not a PopUp** (a PopUp steals keyboard focus); `SITE`/`ENV`
placeholders fill with the user's Pantheon sites and dev/test/live, and Run
refuses a command that still has them. Each account's SSH key lives on its
account row (no separate SSH key section).
**Accounts (0.15.0):** every machine token Terminus keeps
(`~/.terminus/cache/tokens/<email>`) is an account; switching is
`auth:login --email=`; Log Out of one deletes its token file (and the
`session` file when it was active, then another saved account takes over),
never `auth:logout` (that forgets all; it's "Log Out of All"). Each account
has its own SSH key (`<root>/terminus/accounts.json`: keys, which key was
added to which account, Pantheon site -> account from linking and site
lists). The active account's key is used through an `ssh` wrapper in
`<root>/terminus/sshbin` put first on Terminus's PATH (`-i key -o
IdentitiesOnly=yes`) and rsync's `-e ssh -i`; the default key needs neither.
Pull/push switch to the site's account first (`useAccountFor`).
**Environments (0.22.5):** Pull and Push offer the Pantheon site's
environments as last fetched (`forgesites pantheon envs`), kept in the
app's preferences (`pantheon.envs.<site>`) so they survive a restart;
fetched the first time they're needed, and again only with Refresh
Environments on the site's Hosting tab (Carlos: Push showed only
dev/test/live until Pull had loaded the list).
Push's environment list never contains live (0.8.8; the daemon and CLI also
refuse it). Pull/push from the app run as **jobs in the daemon** (0.8.8,
`internal/jobs`, `POST /v1/sites/{name}/pantheon/sync`, `GET /v1/jobs/{id}?from=`):
the daemon runs `forgesites pantheon pull|push` as a child with a log in
`<data>/jobs/`, so closing the window or the app doesn't stop it; the site's
Pantheon tab reopens the output; one job per site; last 5 kept per site; a
job running when the daemon stops shows as "interrupted". The app runs
`forgesites pantheon prepare` as root first (rsync/ssh).

**App UI (redesign 0.20.0).** Carlos found the old UI crowded; the new
layout was drawn first in Figma ("SiteMan redesign",
https://www.figma.com/design/pnMlWzE9Wu8e2anBQDqVH1), inspired by lerd's
dashboard (layout only, no branding). `cmd/forgesites-app/shell.go`:
- A slim **icon rail** (`drawRail`) with six places: Home, Sites, Services,
  Hosting, Tools (0.23.0), Settings; at its foot Inbox (Mailpit), Adminer, Search, About and
  the version. No logo at the top (Carlos removed it in 0.22.2). The old pages still exist in `u.pages`; `places` groups them and
  `u.goTo("PHP")` etc. opens the place a page lives in (use goTo, there is no
  `u.nav` any more).
- Sites, Services, Hosting and Settings are **list on the left (250px,
  `sidePanel`/`listAndDetail`), detail on the right**. Services: Web, PHP,
  MariaDB, Mail, .test DNS / Redis, Elasticsearch / Node. Hosting: Pantheon,
  WP Engine (all linked installs, `wpenginePage`). Settings: General, Setup
  and repair, AI assistants, About and updates.
  A Sites row is the name over "PHP x.y · branch": no `.test` address
  (Carlos, 0.22.4: the list was too crowded; the site page shows it).
- **Switches** (`toggle`) instead of Turn On/Off buttons, in each Home card's
  header. Home shows the five core cards; Redis/Elasticsearch get a card
  only while on, otherwise one "Also available" line.
- Site page: name and tags, address and folder, Open Site / WP Admin, one
  row of quiet actions (Folder, Terminal, Code, Adminer, ForgeDB, ForgeGIT,
  Share, Pull; Pull asks Pantheon or WP Engine when both are linked; Push
  lives on the Hosting tab). **ForgeDB and ForgeGIT (0.22.6, Carlos):** the
  sibling apps. ForgeDB opens `forgedb://open?name&driver=mysql&host&port&user&password&database`
  (ForgeDB 0.36.3+ accepts it only for MySQL on this computer, then reuses
  or saves a connection), run with the program in `HKCR\forgedb\shell\open\command`
  (0.22.8: rundll32's URL handler opened nothing); shown when that program exists.
  ForgeGIT runs `forgegit.exe <\\wsl.localhost\...>` from the
  `Uninstall\ForgeGIT` key's InstallLocation (HKCU, then HKLM); shown for
  git sites when it's installed. `apps_windows.go`. Tabs: **Overview, Database (with snapshots), Hosting (Pantheon + WP
  Engine), Logs**; old tab names in `u.siteTab` map to the new ones.
- **Ctrl+K** (and the rail's Search) opens a command palette
  (`palette`, `commands`): open/show/pull/code a site, add a site, start/stop
  all, open inbox/Adminer, go to any page. Enter runs the first match, Esc
  closes.
- `row()` details wrap, so a long line never widens the window; keep new
  detail text wrapping (a non-wrapping label in a row sets the window's
  minimum width).
- Screenshots without Windows: `FORGESITES_SHOTS=<dir> go test -run Shots` (Fyne
  test driver, made-up data; it can show a stale place after Sites) or, for
  the real GLFW driver, `xvfb-run -a -s "-screen 0 1100x720x24" go test
  -tags demo -run XXX ./cmd/forgesites-app -args <dir>` (needs ImageMagick's
  `import`).
Still true from before: Home opens first (problem banners each with a fix,
service cards, recent sites, connections, latest mail); Code opens the
editor picked on General (VS Code / PhpStorm / Cursor); logs and DB
snapshots are per site; copy feedback is a tick on the button, not a
notification; AI page = install Claude Code + connect `forgesites mcp`. BSA
brand: near-black (rail #0D0E0F, page #121314, panels #1A1C1D), gold
accent, selected rows a warm gold tint. Checkbox borders use a visible gray
(`#9a9aa2`). The Figma file also has a Light mode; the app is dark only for
now.

**Windows quirks to keep.**
- `third_party/glfw`: go-gl/glfw with the DirectInput joystick scan removed
  (go.mod `replace`). It made the window take 21s on Carlos's machine.
  LandoMan (also Fyne) may need the same.
- Taskbar icon: the resource must be named `GLFW_ICON`.
- The app icon stays the gold-framed **S** (Carlos, 0.22.3; the rename had
  made it an F): `assets/forgesites.ico`, `cmd/forgesites-app/icon.png`,
  source `assets/icon.svg.html`.
- `assets/forgesites.rc` also has a VERSIONINFO (FileDescription
  "ForgeSites", version from `api.Version` via build.sh): Task Manager shows
  ForgeSites even for a portable copy still named SiteMan.exe.
- No Fyne Select dropdown for the web picker (it crashed); a dialog is used.
- RadioGroups must set `Required = true`: a second tap clears the choice
  and calls OnChanged with "" (crashed Import Database until 0.14.3).
- Crashes go to `%LOCALAPPDATA%\ForgeSites\crash.log` and are shown next start;
  About offers a slow-start stack report when a start was slow (the
  "This start" timings line was removed in 0.14.1: it made the page too wide).
- Startup: one WSL probe, cached last state shown at once, then the agent.

**Releases.** Bump `Version` in `internal/api/api.go`, push to main; the
Release workflow publishes `v<version>` with `ForgeSites-Setup-<version>.exe`,
the same in a zip (Carlos can't download bare .exe files) and the portable
`ForgeSites-windows-<version>.zip`. **Versions stay 0.x** (0.9 -> 0.10 -> 0.11...):
1.0 was kept for the redesign (Carlos, 2026-12-10); the redesign shipped as
0.20.0, and 1.0 waits until Carlos says so. Builds are also
kept in the project files under `siteman/`, with versioned names.

**Installer (0.10.0).** NSIS (`installer/forgesites.nsi`, built on Linux CI).
Per user, no admin: `%LOCALAPPDATA%\Programs\ForgeSites`, Start menu + optional
desktop shortcut, HKCU Apps entry; a newer installer closes ForgeSites.exe and
upgrades in place. **Unsigned** for now (SmartScreen warning); signing is on
the roadmap. Its uninstaller asks whether to also remove ForgeSites from WSL and
then runs `ForgeSites.exe --uninstall` (the app's own Uninstall dialog, then it
quits). The app knows it was installed by `uninstall.exe` next to it.

**App updates (2026-12-11).** Carlos chose a **private releases-only repo**
(`carlos-bsa/forge-sites-releases`, override with the `UPDATE_REPO` Actions
variable; one releases repo per app, e.g. `forge-git-releases`,
`forge-db-releases`, because `releases/latest` is per repo): no source in it, so the read-only token baked into the app
(`-X main.updateToken`, from the `UPDATE_TOKEN` secret, limited to that repo)
can only download builds. The Release workflow also publishes each release
there with `RELEASES_TOKEN`, plus `SHA256SUMS.txt` (release notes come from
the version's line in ROADMAP.md). `cmd/forgesites-app/update.go`: GitHub
`releases/latest`, newer than `api.Version` -> Home banner + About "Check for
Updates"; installed copies run `ForgeSites-Setup-<v>.exe /S /RELAUNCH` (silent,
keeps the desktop shortcut only if it exists, reopens ForgeSites); portable
copies swap files (`.old`, removed next start). A refused token (expired)
says so; then the next version is installed by hand once. The Release
workflow **fails when `UPDATE_TOKEN` is empty**: 0.22.2 was built after the
secret went missing and shipped without an updater (no Check for Updates, no
banner), so it has to be replaced by hand once.

## Not done yet / parked

The full list of future releases and ideas is in `ROADMAP.md`; keep both in step.

- **Import** an existing nginx/MariaDB setup (Setup would offer Import or
  Start fresh; old services disabled, not removed). Planned.
- wordpress-rust (wprs) was asked about only; not to add.
