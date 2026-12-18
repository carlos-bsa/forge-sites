# Pantheon

## Connect once

On the **Pantheon** page:

1. **Install Terminus** (wp-cli comes with it). Set up this computer already
   installs both, so this is only needed if you skipped it.
2. **Log In** with a Pantheon machine token
   (Pantheon dashboard > Personal Settings > Machine Tokens).
3. Your SSH key (needed to copy files) is shown on your account's row;
   **SSH Key...** picks or creates it and adds it to Pantheon. ForgeSites also
   adds it by itself before the first file pull or push.

## Run a command

**Run a command** runs any Terminus command. Suggestions show as you type:
start with part of a command (`env`, `backup`, `wp`...) and pick one with
Up/Down and Enter or Tab. A command that needs a site comes with `SITE.ENV`;
picking it offers your Pantheon sites in place of `SITE`, then `dev`, `test`
and `live` in place of `ENV`. Enter with no suggestion selected runs the
command. Commands that ask for confirmation need `--yes`.

## More than one Pantheon account

If you work with several Pantheon accounts (say your BSA login and a
client's), log in to each one: paste the other account's machine token under
**Accounts > Another account** and press **Add Account**.

- Every account is listed; the one in use has a green dot. **Use** switches
  to another one.
- **SSH Key...** picks the key that belongs to that account: one of the keys
  in `~/.ssh`, or **Create a new key for this account**
  (`~/.ssh/id_ed25519_pantheon_<email>`). ForgeSites adds it to that account
  (switching to it first). From then on, file pulls and pushes and Terminus's
  remote commands use that key while the account is in use.
- **Log Out** forgets only that account's token; **Log Out of All** forgets
  every one.
- A site remembers which account it was linked (or listed) with, and its
  pulls and pushes switch to that account by themselves. The job's output
  says when it switched.

## Link a site

On a site's **Hosting** tab, pick its Pantheon site and press **Link**.
When a Pantheon site has the same name as the local one, it is picked for you.

## Pull (Pantheon to your computer)

**Pull...** lets you choose the environment (dev, test, live or a multidev)
and what to bring down:

- **Database:** downloads a backup (a fresh one by default), takes a local
  snapshot first, replaces the local database and, for WordPress, replaces
  every Pantheon domain with the `.test` one.
- **Files:** `wp-content/uploads` (or `sites/default/files`) with rsync.

**Pull Again** repeats the last pull.

**Multisite:** a pull also moves the network's own tables (`wp_site`,
`wp_blogs`) to `.test`: `sub.example.com` becomes `sub.<site>.test`, and a
subsite on its own domain (`brand.com`) becomes `brand.<site>.test`. Every
subsite's tables get the same search-replace.

## It keeps running

A pull or push runs inside ForgeSites, not in the window. You can close the
window, or even the app, and it carries on. The site's **Hosting** tab shows
it as running (or finished, or failed) with **Show Progress** / **Show Log**,
which opens the full output again. Home's Pull button says "Running..."
meanwhile, and you get a notification when it ends. One pull or push per
site runs at a time.

## Push (your computer to Pantheon)

**Push...** backs up the environment's database first, copies the local one up,
replaces the `.test` domain with the environment's, and clears its cache.
Files can go up too.

**ForgeSites never pushes to live:** live isn't even in Push's list of
environments, and ForgeSites refuses it anyway. Code is not pulled or pushed; that goes
through git.

For a multisite network, push does the reverse: `sub.<site>.test` becomes
`sub.<environment's domain>`.
