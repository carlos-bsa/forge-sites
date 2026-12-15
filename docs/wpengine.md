# WP Engine

ForgeSites **pulls** from WP Engine: the database, the uploads, and if you want
plugins and themes. It never sends anything to WP Engine. Code still comes
from git.

## Your SSH key

WP Engine lets you in with an SSH key that belongs to your WP Engine login,
not to a server: one key reaches every install your login can open. Add the
public key in the User Portal under **Profile > SSH keys**. On a site's
**Hosting** tab, **Copy My SSH Key** copies it (and makes one if you have
none). A new key can take a few minutes to work.

You can keep more than one key in WSL (`~/.ssh`), for example one per WP
Engine login. ForgeSites tries every key and remembers the one that gets into
each install.

## Link an install

On the site's **Hosting** tab, type the install's name as the User Portal
shows it (for example `acmeprod`) and press **Link**. Production, staging and
development are separate installs: link each one you pull from. ForgeSites
checks your keys and shows the install's address and the key that worked.

## Pull

**Pull...** on an install (or the **Pull** button in the site's header) asks
what to copy:

- **Database:** ForgeSites takes a snapshot of your local database first, then
  copies WP Engine's (`wp db export` over SSH) and changes its addresses to
  your `.test` address, multisite networks included.
- **Uploads:** `wp-content/uploads` with rsync (only what changed; caches are
  skipped).
- **Plugins and themes:** `plugins`, `themes` and `mu-plugins`. This
  overwrites changed files in your folder; git shows what changed.

The pull runs inside ForgeSites in WSL: closing the window or the app doesn't
stop it, and the tab reopens its output.

## Media from live

You don't have to download the uploads. On the site's **Overview**, turn on
**Media from live**: when a page asks for a file under `wp-content/uploads`
that isn't on your computer, ForgeSites fetches it from the live site. Files you
do have win. Nothing is saved to your computer and nothing is sent to live
(your cookies aren't passed on).

The address is automatic: the first linked WP Engine install's address, else
the Pantheon site's live environment (`live-<site>.pantheonsite.io`). Type
another one (a CDN or the real domain) to use that instead. It also works for
Pantheon sites.
