# ForgeSites

Local WordPress and PHP sites in WSL, without Lando. A sibling of LandoMan.

**Docs:** [user guide](docs/README.md) · [project notes and decisions](CLAUDE.md) · [roadmap](ROADMAP.md) · [development](docs/development.md)

![ForgeSites' Home page: service cards with on/off switches, recent sites, connections and latest mail](docs/img/home.png)

- **Web server:** Caddy, built into the `siteman` daemon. Every folder in
  `/var/www/websites` becomes `<folder>.test` (subdomains too), and a site can
  be switched to HTTPS with a local certificate authority.
- **PHP:** the ondrej/php PPA (`siteman php install 8.2`). Each site uses the
  version in its `pantheon.yml`, or one you pick. The daemon runs php-fpm
  itself, so Ubuntu's `phpX.Y-fpm` services stay off.
- **MariaDB:** one server for every site: Ubuntu's own (apt) when it is
  installed, otherwise a version you pick, downloaded from mariadb.org
  (`siteman db install 10.6`). ForgeSites logs in with its own `siteman` user
  (password in `mariadb-login.json`) and gives each site a database named
  after it (`my-site` → `my_site`). A site can move to another version
  (`siteman db use 10.4 my-site`), which then runs next to the shared one on
  its own port. Nothing downloads by itself.
- **wp-config-local.php:** ForgeSites never edits `wp-config.php`. It reads it to
  find the local file it loads (Pantheon's `wp-config-local.php`) and writes
  that file with the database, the site's URL, keys and Mailpit settings,
  between `// BEGIN SiteMan` and `// END SiteMan` (your own lines go below).
  If git doesn't ignore the file already, it is added to the repository's
  `.git/info/exclude`, which is never committed. A local file ForgeSites didn't
  write is left alone until you choose "Let ForgeSites manage it"
  (`siteman wpconfig my-site --replace`, which keeps a `.before-siteman` copy).
- **Database tool:** Adminer, built in, at `db.test`, logged in already
  (a site's Database button opens its own database).
- **Mail:** Mailpit (`siteman mail install`) catches every email at
  `mailpit.test`. PHP's `mail()` goes to it through `siteman sendmail`, and
  the local config file points WP Mail SMTP at it.
- **.test names:** a DNS server in the daemon (127.0.0.1:53535, used by
  systemd-resolved outside WSL). On Windows, `siteman-helper` answers `.test`
  on 127.0.0.1:53 and an NRPT rule sends only `.test` lookups to it, so no
  hosts-file editing per site. If port 53 is taken it keeps a hosts-file block
  instead.
- **Windows app:** `ForgeSites.exe` lists the sites, adds folders, switches PHP and
  HTTPS, and does the Windows setup.

## Set up (once per computer)

Unzip `ForgeSites-windows.zip` anywhere on Windows and open `ForgeSites.exe`. On first
run it shows **Set up this computer**; press Start. It:

1. checks WSL has Ubuntu,
2. installs the bundled `siteman` into WSL (`/usr/local/bin`),
3. turns on systemd in WSL if needed (restarts WSL once),
4. runs ForgeSites in WSL as a service for your user,
5. installs PHP (your current default, or 8.3) and uses Ubuntu's MariaDB, or
   asks which version to install when there is none,
6. installs Mailpit,
7. sets up `.test` names in Windows (one admin prompt),
8. trusts the local HTTPS certificate (Windows asks to confirm).

WSL root steps go through `wsl -u root`, so there is no sudo password. The
same steps by hand, in WSL: `siteman setup`, `siteman php install 8.3`,
`siteman db install 10.6`.

## Everyday commands

```text
siteman sites                     list every site
siteman add [path] [--name n] [--php 8.3] [--secure]
siteman php use 8.2 [site]        pin a site's PHP ("project" to follow pantheon.yml again)
siteman secure <site>             HTTPS for a site
siteman db use 10.6               use that MariaDB for every site (each version keeps its own data)
siteman db use 10.4 my-site       move one site to another version ("default" to undo)
siteman wpconfig my-site          write the site's wp-config-local.php now
siteman mail install              download Mailpit
siteman status | doctor
siteman start | stop | restart    the systemd unit
```

WordPress `wp-config.php` for a site called `acme`:

```php
define('DB_NAME', 'acme');
define('DB_USER', 'root');
define('DB_PASSWORD', '');
define('DB_HOST', '127.0.0.1');
```

## Home

The app opens on Home: a banner for anything that needs you (MariaDB stopped,
Mailpit missing, another program on the .test port...) with its fix, the
services at a glance, your recent sites (with Pantheon and PHP error badges,
and Open, Logs and Pull), your connections (Pantheon, Claude Code, Claude
Desktop, Node) and the newest mail. PHP errors count the last 24 hours of
the site's error log, without notices and deprecations.

## ForgeSites and its parts

ForgeSites is one service in WSL (`siteman.service`) in two layers. The agent
(API, sites, settings, logs, snapshots, Pantheon) holds no ports and starts
when the app opens, so the app always shows everything. The parts each have
a switch on Home, remembered across restarts:

- Web: Caddy, your own Apache or nginx, or Off. Picking Apache or nginx only
  stops Caddy and starts theirs; ForgeSites never writes or edits their configs.
- .test DNS, PHP (the PHP-FPM pools) and Mailpit: Turn On / Turn Off.

Start All / Stop All switch every part at once (Stop All frees the ports for
Lando). General's "Start when the app opens" picks which parts start with the
agent when the app starts it; closing the app stops nothing. From a terminal:
`siteman parts`, `siteman parts web=off mail=on`.

## Environment variables (per site)

Every PHP site gets SITEMAN=1 and SITEMAN_DB_NAME, SITEMAN_DB_USER,
SITEMAN_DB_PASSWORD, SITEMAN_DB_HOST, SITEMAN_URL, SITEMAN_SMTP_HOST and
SITEMAN_SMTP_PORT, in the browser and in `php`/`wp` commands in its folder
(a file in <data>/env/ that PHP loads first, auto_prepend_file). A site's own
wp-config-local.php can use them (Copy Snippet on the site's Database tab):

    if (getenv('SITEMAN')) { define('DB_NAME', getenv('SITEMAN_DB_NAME')); ... }

A site can also get Pantheon-style variables, like Lando
(PANTHEON_ENVIRONMENT=lando, DB_NAME, DB_HOST, DB_PORT, keys and salts), so
Pantheon's committed wp-config.php works with no local file: tick
"Pantheon-style variables" on the Database tab.

## Logs and snapshots (per site)

Each site's details have:

- Logs: its own PHP error log (every site gets one through Caddy's PHP_VALUE)
  and its requests, live in a window with a filter. WordPress sites can switch
  on debug mode, which sets WP_DEBUG in the local config and logs instead of
  printing.
- Database snapshots: save the database, restore or delete a snapshot. One is
  taken by itself before every Pantheon pull (the last 5 are kept).
  `siteman snapshot ...` from a terminal.

## AI

The app's AI page installs or updates Claude Code in WSL and connects ForgeSites
to it as an MCP server (`claude mcp add --scope user siteman -- siteman mcp`).
Claude can then list the sites, read their logs and caught mail, take and
restore snapshots, run wp-cli and Terminus, switch PHP and pull from Pantheon
(never push). `siteman ai ...` does the same from a terminal.

## Node

Node comes from nvm, which the team already uses. The app's Node page installs
nvm when it's missing, lists the installed versions, installs and uninstalls
them and sets nvm's default, and shows which sites ask for a version (.nvmrc,
.node-version). `siteman node help` does the same from a terminal.

## Pantheon

The app's Pantheon page installs Terminus (and wp-cli), logs in with your
machine token, adds your SSH key to Pantheon and runs Terminus commands. Link a
site to its Pantheon site in its details on the Sites page, then Pull or Push
its database and files (wp-content/uploads, or sites/default/files).

- Pull downloads the environment's database backup (a fresh one by default),
  replaces the local database and, for WordPress, runs wp-cli search-replace
  from every Pantheon domain to the .test one. Files come down with rsync.
- Push backs up the environment's database, copies the local database to it,
  runs search-replace there and clears its cache. ForgeSites never pushes to live.

`siteman pantheon help`, `siteman terminus ...` and `siteman wp ...` do the
same from a terminal.

## Build

`./build.sh` writes `dist/siteman` (Linux) and `dist/ForgeSites-windows.zip`.
The Windows app uses cgo (Fyne): `sudo apt install gcc-mingw-w64-x86-64`.

## Layout

| Path | What |
| --- | --- |
| `cmd/siteman` | CLI; `siteman daemon` is the daemon |
| `cmd/siteman-app` | Windows app (Fyne) |
| `cmd/siteman-helper` | Windows service for `.test` names |
| `internal/daemon` | sync loop and local API (127.0.0.1:53581, token in `api-token`) |
| `internal/web` | Caddyfile generation and the embedded Caddy |
| `internal/php`, `internal/mariadb` | the PHP-FPM pools and the MariaDB server |
| `internal/dnsserver`, `internal/hostsfile` | `.test` DNS and the hosts fallback |
| `internal/project`, `internal/versions` | site detection and version rules |

Data lives in `~/.local/share/siteman` (`$SITEMAN_HOME` to move it).

Not built yet: importing an existing nginx/MariaDB setup.
