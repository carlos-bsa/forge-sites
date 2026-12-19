# Mail, Node and AI

## Mail (Mailpit)

Every email your sites send is caught, so nothing reaches real people. Open
the inbox from the **Mail** page or at `http://mailpit.test`. PHP's `mail()`
goes there, and ForgeSites' local config points WP Mail SMTP at it. If Mailpit
is missing, Home offers to install it.

## Node

Node versions come from **nvm**, which the team already uses. The **Node**
page installs nvm if it's missing (Set up this computer installs it too), lists, installs and uninstalls versions,
sets the default, and shows which sites ask for a version (`.nvmrc`,
`.node-version`).

## AI (Claude Code)

The **AI** page:

- installs or updates **Claude Code** in WSL (Set up this computer installs
  and connects it too),
- connects ForgeSites to it (and to Claude Desktop), so Claude can list your
  sites, read their logs and caught mail, take and restore snapshots, run
  wp-cli and Terminus, switch PHP and pull from Pantheon. It can never push.
