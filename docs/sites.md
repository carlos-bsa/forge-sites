# Sites

## Where sites come from

Every folder in `/var/www/websites` is a site named after the folder:
`/var/www/websites/acme` opens as `http://acme.test` (subdomains such as
`www.acme.test` work too). Add more folders to scan on **General > Project
folders**.

To add a folder from somewhere else, press **Add Site** on the Sites page and
pick the folder, a name, its PHP version ("From the project" reads
`pantheon.yml`) and whether to serve it over HTTPS.

### Clone a site from its repository

**Add Site > Clone a Git repository** clones a repository straight into the
sites folder (the first one on General, `/var/www/websites` by default) and
adds it:

- **Repository:** paste the address from Bitbucket (or GitHub...), SSH
  (`git@bitbucket.org:team/site.git`) or HTTPS
  (`https://you@bitbucket.org/team/site.git`).
- **Clone over:** SSH or HTTPS. ForgeSites turns the address into the form you
  pick, so either one pasted works.
- **Folder name:** the repository's name unless you type another; the site
  is named after it (`acme-site.test`).
- **SSH** uses your SSH key in WSL. Add it once to your account (Bitbucket:
  Personal settings > SSH keys); **Copy My SSH Key** copies it, and creates
  one first if you have none.
- **HTTPS** uses a saved login (Git Credential Manager from Git for Windows).
  Git never stops to ask for a password; if there's no saved login the clone
  says so, and SSH is the easy way.

The clone shows its progress in a window; a failed clone leaves no folder
behind.

**Remove from ForgeSites** (on a site's Overview) only stops serving it. Nothing
is deleted.

### When a site's folder is deleted

ForgeSites cleans up after a site whose folder is gone:

- **After an hour:** its logs, environment file, Pantheon job logs, its Redis
  cache and Elasticsearch indexes, and its settings in ForgeSites.
- **After a day:** its **database and snapshots**, with no undo. Until then
  Home says when they'll go, with **Delete Now**. Put the folder back (or
  re-clone it) before then and nothing is lost.

Nothing is cleaned while a sites folder can't be read (say, a drive that
isn't mounted yet), so a missing drive doesn't count as deleted sites.

## A site's page

Pick a site on the **Sites** list to see its page. At the top: **Open Site**
and **WP Admin**, then its folder, a terminal, your code editor (**Code**; pick
the editor on General), its database in **Adminer**, **Share** and **Pull**
(from Pantheon or WP Engine). The tabs are **Overview**, **Database** (with the
snapshots), **Hosting** (Pantheon and WP Engine) and **Logs**.

### Overview

- **PHP version.** The site uses the version in its `pantheon.yml`, or the one
  you pick here. Missing versions are installed from the **PHP** page.
- **Serve over HTTPS.** Uses ForgeSites' own certificate, which Windows already
  trusts after Setup.
- **Domains** the site answers on.

### Database

Each site gets its own database named after it (`my-site` becomes `my_site`)
on the shared MariaDB. You can move one site to another MariaDB version; it
then runs on its own port next to the shared one.

The tab shows the database, host, port, user and password, each with a copy
button. **Copy All** copies all of them at once (plus a ready `mysql`
command) for HeidiSQL, TablePlus or DBeaver. **Open in Adminer** opens the
site's database in the browser, already logged in (see below).

**Change Password** sets an easier password for ForgeSites' database user
(letters, digits and `_`). It is one password for every site; ForgeSites changes
it in MariaDB and updates every site's local config and environment
variables by itself.

**Import Database...** replaces the site's database with one from:

- **This site's Lando app** (the folder has a `.lando.yml`). ForgeSites reads
  Lando's database container through Docker; Lando doesn't have to be
  running (a stopped database container is started for the import and
  stopped again).
- **Another database on this computer**, for example from an nginx or Apache
  setup you had before ForgeSites.
- **A database on another server** (host:port, user, password, database).
- **A .sql or .sql.gz file**, in WSL or on Windows.

ForgeSites saves a snapshot of the current database first (Database tab, under Database snapshots). For
WordPress it then moves the imported site's address (for example
`acme.lndo.site`) and a multisite network's domains to the `.test` address.
The import runs in the background like a Pantheon pull: closing the window
doesn't stop it.

### Adminer

Adminer is a database tool in the browser, built into ForgeSites: open
`http://db.test` (or press a site's **Adminer** button) and you are logged
in, no password to type. Browse and edit tables, run SQL, import and export.
It only answers on your own computer, and needs the Web and PHP parts on.

**Local config (WordPress).** ForgeSites never edits `wp-config.php`, because on
Pantheon it is committed. It writes the local file `wp-config.php` loads
(`wp-config-local.php`) with the database, the site's URL, keys and Mailpit
settings, between `// BEGIN ForgeSites` and `// END ForgeSites`. Your own lines go
below that block. The file is kept out of git through `.git/info/exclude`,
which is never committed.

If the site already has a `wp-config-local.php` that ForgeSites didn't write,
ForgeSites leaves it alone. Press **Let ForgeSites manage it** to replace it (a
`.before-forgesites` copy is kept), or use the environment variables below in
your own file.

### Environment variables

Every site gets these, in the browser and in `php` / `wp` commands run in its
folder:

| Variable | Value |
| --- | --- |
| `FORGESITES` | `1` |
| `FORGESITES_DB_NAME`, `FORGESITES_DB_USER`, `FORGESITES_DB_PASSWORD`, `FORGESITES_DB_HOST` | the site's database |
| `FORGESITES_URL` | the site's address |
| `FORGESITES_SMTP_HOST`, `FORGESITES_SMTP_PORT` | Mailpit |
| `FORGESITES_REDIS_HOST`, `_PORT`, `_DB`, `_PREFIX` | the site's Redis database and key prefix, while Redis is on |
| `FORGESITES_ELASTICSEARCH_URL`, `_PREFIX` | Elasticsearch and the site's index prefix, while it is on |

So a team's own `wp-config-local.php` can work on ForgeSites and elsewhere:

```php
if (getenv('FORGESITES')) {
    define('DB_NAME', getenv('FORGESITES_DB_NAME'));
    define('DB_USER', getenv('FORGESITES_DB_USER'));
    define('DB_PASSWORD', getenv('FORGESITES_DB_PASSWORD'));
    define('DB_HOST', getenv('FORGESITES_DB_HOST'));
}
```

**Copy Snippet** copies this for you.

**Pantheon-style variables.** Tick this on a Pantheon site to also get the
variables Lando sets (`PANTHEON_ENVIRONMENT=lando`, `DB_NAME`, `DB_HOST`,
`DB_PORT`, keys and salts). Pantheon's committed `wp-config.php` then works
with no local file at all.

### Git

If the site's folder is a git repository, the Overview shows its **branch**,
how many files are changed (uncommitted or new), and how many commits are
waiting to be pushed or pulled (as of your last fetch). The Sites list and
Home's recent sites show the branch too, and the Sites filter finds sites by
branch.

**Switch Branch** lists your branches and the remote ones (`origin/...`),
with a filter. Picking a remote branch creates the local branch that tracks
it. **New Branch** asks for a name and which branch to start from (local or
remote, so you can start from the latest `origin/develop`), then switches to
it. Either way uncommitted changes come along; if they clash with the other
branch, git refuses and ForgeSites says which files are in the way.

**Fetch** (in both windows) updates the list of remote branches. It never
changes your files or branches. Commit, pull and push stay in your editor or
terminal: ForgeSites never does them.

### Share a site with people outside the team

**Share** (in the site's header) puts the site on the internet so a client,
designer or anyone else can open it from anywhere, with nothing to install on
their side. It goes through a free Cloudflare tunnel (no account needed; the
first time, ForgeSites downloads Cloudflare's small `cloudflared` program by
itself).

- Pick whether visitors need a password (one is suggested; they type any user
  name and that password) and when sharing stops by itself: 1 hour, 2 hours,
  8 hours, 1 day, or until you stop it.
- You get a random address like `https://quiet-river-ab12.trycloudflare.com`
  with **Copy Link** (and **Copy Link and Password**). A new share gets a new
  address.
- For testing on your phone, scan the **QR code** in the same window with the
  phone's camera. It opens the site straight away, without typing the
  password (the code carries it; the phone then remembers it until sharing
  stops). Details (on the Overview) shows the window and the code again.
- The site's Overview shows it while it's shared, with **Stop Sharing**; Home
  lists every shared site under Connections.
- Nothing in the database or files changes: ForgeSites swaps the `.test` address
  for the public one on the way out (pages, CSS, JS, redirects, cookies) and
  back on the way in. Logging in to WP Admin through the link works.
- Only that site is reachable: not your other sites, Adminer or Mailpit.
  Search engines are told not to index it.
- Sharing needs the web server on, and stops when ForgeSites' service stops
  (for example when WSL shuts down). Multisite: the main site and
  subdirectory subsites work; subdomain subsites stay local.

### Multisite networks

WordPress multisite networks work, with **subdomains** or **subdirectories**
(the site header shows a MULTISITE tag). For a site in `sandridge/`:

- The main site is `sandridge.test`. In a subdomain network every subsite
  answers on `<sub>.sandridge.test`; in a subdirectory network on
  `sandridge.test/<sub>/` (its admin at `sandridge.test/<sub>/wp-admin/`).
  Neither needs any setup.
- ForgeSites sets `DOMAIN_CURRENT_SITE` to the `.test` domain before
  `wp-config.php` loads, so a committed live domain doesn't break local, and
  it doesn't set `WP_HOME`/`WP_SITEURL` (each subsite keeps its own).
- A subsite with its own domain (`brand.com`) becomes a subdomain of the site:
  `brand.sandridge.test`.
- Multisite needs the web server on ports **80 and 443**; with other ports
  Home shows a problem banner.

### Logs

**View Logs** opens the site's own PHP error log and its requests, live, with a
filter. WordPress sites can switch on debug mode, which sets `WP_DEBUG` in the
local config and logs errors instead of printing them on the page.

### Snapshots

**Take Snapshot** saves the database; **Restore** puts it back. ForgeSites also
takes one by itself before every Pantheon pull and keeps the last 5 of those.

### Pantheon

Link the site to its Pantheon site, then pull or push. See [Pantheon](pantheon.md).
