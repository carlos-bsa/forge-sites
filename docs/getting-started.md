# Install and first run

## What you need

- Windows 10 or 11 with WSL and an **Ubuntu** distribution.
- Your sites in `/var/www/websites` inside Ubuntu (other folders can be added later).

## Download

Get the newest `SiteMan-windows-<version>.zip` from the repository's
[Releases](https://github.com/carlos-bsa/siteman/releases). Unzip it anywhere
(for example `C:\Tools\SiteMan`) and open **SiteMan.exe**. Keep the three files
in the zip together.

## Set up this computer (once)

On first run SiteMan shows **Set up this computer**. Press **Start**. It:

1. checks that WSL has Ubuntu,
2. copies SiteMan into WSL,
3. turns on systemd in WSL if needed (WSL restarts once),
4. installs SiteMan as a service in WSL,
5. installs PHP (the version you already use, or 8.3) and uses Ubuntu's
   MariaDB, or asks which MariaDB version to install if there is none,
6. installs Mailpit, which catches outgoing mail,
7. sets up `.test` addresses in Windows (**one admin prompt**),
8. trusts SiteMan's local HTTPS certificate (**Windows asks to confirm**).

No sudo password is needed. Setup is safe to run again from the **Setup** page;
finished steps are skipped.

When it's done, every folder in `/var/www/websites` opens in your browser as
`http://<folder>.test` once the services are on (see [Home](home.md)).

## Updating

Download the newer zip and replace the files. When the app opens it notices
the new version and updates SiteMan inside WSL by itself. Your sites,
databases and settings stay.

## Uninstalling

**Setup > Remove SiteMan > Uninstall...** removes SiteMan from WSL and Windows
(the `.test` rule and the certificate too). Your site folders and databases
stay unless you also tick "Also delete SiteMan's databases and settings in WSL".
