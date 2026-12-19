# Install and first run

## What you need

- Windows 10 or 11 with WSL and an **Ubuntu** distribution.
- Your sites in `/var/www/websites` inside Ubuntu (other folders can be added later).

## Download

Get the newest release from the repository's
[Releases](https://github.com/carlos-bsa/forge-sites/releases):

- **Installer (recommended):** `ForgeSites-Setup-<version>.exe` (or the same in
  `ForgeSites-Setup-<version>.zip` if your browser won't download an .exe). It
  installs for you only, with no admin prompt, adds ForgeSites to the Start menu
  (and the desktop if you tick it) and to Windows Settings > Apps. To update,
  run the newer installer: it closes ForgeSites and upgrades it in place.
  Windows may say "Windows protected your PC" because the installer isn't
  signed yet: choose **More info > Run anyway**.
- **Portable zip:** `ForgeSites-windows-<version>.zip`. Unzip it anywhere (for
  example `C:\Tools\ForgeSites`) and open **ForgeSites.exe**. Keep the three files
  together.

**Updates:** ForgeSites checks for a newer version when it opens and every few
hours. Home then shows "ForgeSites X is available" with **Update**, and
**About > Check for Updates** checks right away. Updating downloads the new
version, checks it, installs it and opens ForgeSites again; your sites keep
running.

Uninstalling from Windows Settings > Apps asks whether to also remove
ForgeSites from WSL (its service, the `.test` names and its certificate). Site
folders and databases are never touched.

## Set up this computer (once)

On first run ForgeSites shows **Set up this computer**. Press **Start**. It:

1. checks that WSL has Ubuntu,
2. copies ForgeSites into WSL,
3. turns on systemd in WSL if needed (WSL restarts once),
4. installs ForgeSites as a service in WSL,
5. installs PHP (the version you already use, or 8.3) and uses Ubuntu's
   MariaDB, or asks which MariaDB version to install if there is none,
6. installs Mailpit, which catches outgoing mail,
7. sets up `.test` addresses in Windows (**one admin prompt**),
8. trusts ForgeSites' local HTTPS certificate (**Windows asks to confirm**),
9. installs **Terminus** and **wp-cli** for Pantheon (and rsync and the PHP
   extensions they need); a Terminus you installed yourself is kept,
10. installs **Claude Code** (Anthropic's official installer) and connects it
    to ForgeSites (see [AI](tools.md#ai-claude-code)),
11. installs **nvm**, which manages Node versions.

No sudo password is needed. Setup is safe to run again from the **Setup** page;
finished steps are skipped, and so are tools you already have.

Redis, Elasticsearch and Node versions aren't installed by Setup: add them when
a site needs them (Redis and Elasticsearch from their switches on Home or
Services, Node versions from **Services > Node**).

When it's done, every folder in `/var/www/websites` opens in your browser as
`http://<folder>.test` once the services are on (see [Home](home.md)).

## Updating

Download the newer zip and replace the files. When the app opens it notices
the new version and updates ForgeSites inside WSL by itself. Your sites,
databases and settings stay.

## Uninstalling

**Setup > Remove ForgeSites > Uninstall...** removes ForgeSites from WSL and Windows
(the `.test` rule and the certificate too). Your site folders and databases
stay unless you also tick "Also delete ForgeSites' databases and settings in WSL".
