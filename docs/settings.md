# Settings and other pages

General, Setup and About are under **Settings** on the left bar; PHP and
the services are under **Services**.

## General

- **Open ForgeSites at sign-in.**
- **Start when the app opens:** which parts (web, DNS, PHP, Mailpit, Redis,
  Elasticsearch) start
  with the app. ForgeSites itself always starts.
- **Start ForgeSites with WSL:** brings ForgeSites back by itself after WSL or
  Windows restarts.
- **Code editor:** VS Code, PhpStorm or Cursor, used by a site's Code button.
- **ForgeSites in WSL:** its state, Restart, Start/Stop.
- **Project folders:** the folders scanned for sites (`/var/www/websites` by default).

## PHP

The installed PHP versions and which sites use each. **Install** adds a
version, **Make Default** picks the one for sites without their own, and
**Extensions** installs PHP extensions. Inside WSL, the `php` command runs the
version of the site whose folder you are in.

## Services

MariaDB versions (**Use for Every Site**, **Install**), the database login
every site uses (copy buttons, **Change Password**, **Open Adminer**), the web
ports (**Save Ports**, **Use 80 and 443**), and buttons to stop Lando or a WSL
Apache/nginx that holds the ports.

## Setup

Runs the computer setup again (safe; finished steps are skipped), **Trust HTTPS
certificate again**, **Check everything** (a full health check), and
**Uninstall**.

## About

The version, how long the last start took, **Copy Report** for bug reports,
and buttons to open the data folder and the logs.
