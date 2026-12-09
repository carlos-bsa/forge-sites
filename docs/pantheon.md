# Pantheon

## Connect once

On the **Pantheon** page:

1. **Install Terminus** (wp-cli comes with it).
2. **Log In** with a Pantheon machine token
   (Pantheon dashboard > Personal Settings > Machine Tokens).
3. **Add to Pantheon** adds your SSH key, needed to copy files.

The page can also run any Terminus command for you.

## Link a site

On a site's **Pantheon** tab, pick its Pantheon site and press **Link**.
When a Pantheon site has the same name as the local one, it is picked for you.

## Pull (Pantheon to your computer)

**Pull...** lets you choose the environment (dev, test, live or a multidev)
and what to bring down:

- **Database:** downloads a backup (a fresh one by default), takes a local
  snapshot first, replaces the local database and, for WordPress, replaces
  every Pantheon domain with the `.test` one.
- **Files:** `wp-content/uploads` (or `sites/default/files`) with rsync.

**Pull Again** repeats the last pull.

## It keeps running

A pull or push runs inside SiteMan, not in the window. You can close the
window, or even the app, and it carries on. The site's **Pantheon** tab shows
it as running (or finished, or failed) with **Show Progress** / **Show Log**,
which opens the full output again. Home's Pull button says "Running..."
meanwhile, and you get a notification when it ends. One pull or push per
site runs at a time.

## Push (your computer to Pantheon)

**Push...** backs up the environment's database first, copies the local one up,
replaces the `.test` domain with the environment's, and clears its cache.
Files can go up too.

**SiteMan never pushes to live:** live isn't even in Push's list of
environments, and SiteMan refuses it anyway. Code is not pulled or pushed; that goes
through git.
