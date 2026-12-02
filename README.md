# SiteMan

Local WordPress and PHP sites in WSL, without Lando. A sibling of LandoMan.

- **Web server:** Caddy, built into the `siteman` daemon. Every folder in
  `/var/www/websites` becomes `<folder>.test` (subdomains too), and a site can
  be switched to HTTPS with a local certificate authority.
- **PHP:** the ondrej/php PPA (`siteman php install 8.2`). Each site uses the
  version in its `pantheon.yml`, or one you pick. The daemon runs php-fpm
  itself, so Ubuntu's `phpX.Y-fpm` services stay off.
- **MariaDB:** one server for every site, from mariadb.org (`siteman db install
  10.6`) or the system's apt install. Root on 127.0.0.1 has no password; each
  site gets a database named after it (`my-site` → `my_site`).
- **.test names:** a DNS server in the daemon (127.0.0.1:53535, used by
  systemd-resolved outside WSL). On Windows, `siteman-helper` answers `.test`
  on 127.0.0.1:53 and an NRPT rule sends only `.test` lookups to it, so no
  hosts-file editing per site. If port 53 is taken it keeps a hosts-file block
  instead.
- **Windows app:** `SiteMan.exe` lists the sites, adds folders, switches PHP and
  HTTPS, and does the Windows setup.

## Set up (once per computer)

In WSL (Ubuntu with systemd; add `[boot]` / `systemd=true` to `/etc/wsl.conf`
first if `siteman doctor` says it is off):

```sh
install -m 755 siteman ~/.local/bin/siteman
siteman setup                 # systemd unit + polkit rule, asks for sudo
siteman php install 8.3       # and any other versions your sites use
siteman db install 10.6       # or keep the apt mariadb-server you have
siteman doctor
```

On Windows, unzip `SiteMan-windows.zip` anywhere, open `SiteMan.exe`, press the
gear and:

1. **Set up .test names**: one admin prompt; installs the helper service.
2. **Trust SiteMan's HTTPS certificate**: adds the local CA to your user's
   certificate store (Windows asks to confirm). Firefox also needs
   `security.enterprise_roots.enabled`.

## Everyday commands

```text
siteman sites                     list every site
siteman add [path] [--name n] [--php 8.3] [--secure]
siteman php use 8.2 [site]        pin a site's PHP ("project" to follow pantheon.yml again)
siteman secure <site>             HTTPS for a site
siteman db use 10.6               switch the MariaDB version (each keeps its own data)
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

## Build

`./build.sh` writes `dist/siteman` (Linux) and `dist/SiteMan-windows.zip`.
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

Not in phase 1 yet: Node versions, Mailpit, Pantheon and WP Engine sync,
importing an existing nginx/MariaDB setup.
