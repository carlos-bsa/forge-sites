# ForgeSites roadmap (formerly SiteMan)

Future releases and ideas. Add a line whenever an idea comes up; move it up
when it's decided, and to `CLAUDE.md` (decisions) once it's built.
Current version: see `internal/api/api.go`. Versions stay 0.x until the
redesign, which will be 1.0.

## Next release

(Nothing picked yet.)

## Released

- **0.23.0:** A new **Tools** place in the rail, with **Video
  compression**: choose a video, pick MP4 (H.264) or WebM (VP9), a
  quality (High quality, Balanced, Smallest file), an optional largest
  width and whether to keep the sound, then Compress. The smaller copy is
  saved next to the original as `<name>-optimized.mp4`, with a progress
  bar, Cancel, and Play / Show Folder when it's done. ForgeSites installs
  ffmpeg in WSL on the first click.
- **0.22.9:** Set up this computer also installs **Terminus** (with
  wp-cli), **Claude Code** and **nvm** in WSL, so a new teammate has
  them from the start. Redis, Elasticsearch and Node versions stay on
  demand. Running Setup again skips the ones already there.
- **0.22.8:** The ForgeDB button opens ForgeDB again: ForgeSites runs
  the program ForgeDB registered for its links instead of Windows' URL
  handler, which opened nothing.
- **0.22.7:** The Hosting tab's Environments line shows on one line
  again (it ran down the page one letter per line).
- **0.22.6:** A site's quick actions open its database in **ForgeDB**
  and the site in **ForgeGIT** (each button shows when that app is
  installed; ForgeDB needs 0.36.3). The Hosting tab shows a Pantheon
  push or pull under Pantheon only, and a WP Engine pull under WP Engine
  only (a Pantheon push showed under both).
- **0.22.5:** Push to Pantheon offers every environment, multidevs
  included, without opening Pull first. ForgeSites keeps each site's
  environments (also after a restart), and the site's Hosting tab lists
  them with Refresh Environments to ask Pantheon again.
- **0.22.4:** The Sites list shows each site's PHP version and branch
  without its `.test` address, so the list is less crowded (the address
  is still on the site's page).
- **0.22.3:** Updates work again: 0.22.2 was built without its update
  check (no Check for Updates on About, no update banner). Install this
  one by hand once if you're on 0.22.2. The app icon is the S again
  (the rename had changed it to an F).
- **0.22.2:** The rail loses the logo at the top and gains an About button
  between Search and the version. The `.test` helper banner and Windows'
  file details (Task Manager, Properties) say ForgeSites instead of SiteMan.
- **0.22.1:** ForgeSites 0.22.0 as it should have shipped: 0.22.0 was built
  to look for updates in a releases repo that doesn't exist, so it was never
  offered as an update. This one finds updates again.
- **0.22.0:** ForgeSites inside too: the WSL command is `forgesites`, the
  service `forgesites.service`, the data folder `~/.local/share/forgesites`,
  the `.test` helper and the local-config markers carry the new name. A
  SiteMan install moves itself over on first open (Home offers to rename
  the `.test` helper; Windows asks once). `SITEMAN_*` variables still work.
- **0.21.0:** SiteMan is now **ForgeSites**: the window, ForgeSites.exe, the
  installer, Start menu and desktop shortcuts, every page and the guide.
  Installed and portable copies of SiteMan update to it by themselves.
- **0.20.1:** Output windows (pull/push jobs, installs, site logs) wrap long
  lines instead of scrolling sideways.
- **0.20.0:** New, calmer look (the redesign from the Figma file): a slim
  icon rail (Home, Sites, Services, Hosting, Settings, plus Inbox, Adminer
  and Search), list and detail on Sites, Services, Hosting and Settings,
  switches instead of Turn On/Off, site tabs Overview, Database (with
  snapshots), Hosting (Pantheon and WP Engine) and Logs, and Ctrl+K to
  search sites, services and actions.
- **0.19.0:** WP Engine pull (pull only): link installs on a site's WP
  Engine tab (SiteMan finds which SSH key gets in), pull the database,
  uploads, plugins and themes. Media from live: uploads missing here load
  from the live site (WP Engine or Pantheon), so pulling only the database
  is enough.
- **0.18.0:** SiteMan cleans up after a site whose folder was deleted: logs,
  env file, jobs, Redis cache and indexes after an hour, its database and
  snapshots after a day (Home shows when, with Delete Now).
- **0.17.0:** Add Site can clone a Git repository (SSH or HTTPS) into the
  sites folder and add it, with Copy My SSH Key for Bitbucket.
- **0.16.0:** Redis and Elasticsearch: off until turned on, installed on the
  first Turn On, one server each with every site in its own space (Redis
  database and prefix, index prefix) written into its config; connection
  details with copy buttons for Navicat and other tools; per-site Flush.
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

- **Updates available for the services** (Carlos, 2026-12-15). Today
  ForgeSites only checks for updates to itself. Add an "Updates available" row
  on Services (and a Home banner) listing what has a newer version, with an
  Update button that installs it as root, the user's click: PHP, MariaDB
  and Redis through apt (`apt list --upgradable` for their packages, within
  the installed line, no new MariaDB majors), Mailpit, Terminus and
  cloudflared from their latest releases, Elasticsearch within its chosen
  line (8 or 7.17), Node through nvm (newer patch of an installed major).
  Check at most once a day, in the background. Never touch the user's own
  Apache or nginx.

- **Fix: multidevs missing from Push/Pull** (Carlos, 2026-12-11: pushing
  kem-flow to `bsa-stage` only offered dev and test, then it showed up a
  moment later: the list loads in the background, so show "Loading
  environments..." until it's in). Other causes to rule out: the app
  falls back to dev/test/live silently when `siteman pantheon envs` fails
  (e.g. another Pantheon account is active), and the list is cached per site
  until the app restarts, so a multidev made later never shows. Fix: list
  with the site's account, show the error, refresh on open, and let the user
  type an environment name.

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
