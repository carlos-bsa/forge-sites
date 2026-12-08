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
Sites with a `pantheon.yml` are often matched already.

## Pull (Pantheon to your computer)

**Pull...** lets you choose the environment (dev, test, live or a multidev)
and what to bring down:

- **Database:** downloads a backup (a fresh one by default), takes a local
  snapshot first, replaces the local database and, for WordPress, replaces
  every Pantheon domain with the `.test` one.
- **Files:** `wp-content/uploads` (or `sites/default/files`) with rsync.

**Pull Again** repeats the last pull.

## Push (your computer to Pantheon)

**Push...** backs up the environment's database first, copies the local one up,
replaces the `.test` domain with the environment's, and clears its cache.
Files can go up too.

**SiteMan never pushes to live.** Code is not pulled or pushed; that goes
through git.
