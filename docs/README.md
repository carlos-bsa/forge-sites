# ForgeSites docs

ForgeSites runs local WordPress and PHP sites inside WSL, without Lando. You use
it from the Windows app (`ForgeSites.exe`); it installs and fixes what it needs by
itself, so you never have to open a WSL terminal.

![ForgeSites' Home page](img/home.png)

## For everyone

1. [Install and first run](getting-started.md): download, set up the computer, update, uninstall
2. [Home and the services](home.md): the on/off switches, Start All / Stop All, using Lando alongside
3. [Sites](sites.md): add a site, PHP version, HTTPS, the database and Adminer, wp-config-local.php, environment variables, logs and snapshots
4. [Pantheon](pantheon.md): log in, link a site, pull and push the database and files
5. [WP Engine](wpengine.md): link an install, pull the database and files, show media from live
6. [Mail, Node, AI and Tools](tools.md): Mailpit, nvm, Claude Code, video compression
7. [Redis and Elasticsearch](services.md): object cache and search, connecting Navicat or another tool
8. [Settings](settings.md): General, Setup and About, plus the PHP and service pages
9. [Troubleshooting](troubleshooting.md): what to do when something looks wrong

## For people working on ForgeSites

- [Development](development.md): how it's built, the code layout, making a release
- [Command line](cli.md): every `forgesites` command (the app runs these for you)
- [Roadmap](../ROADMAP.md): future releases and ideas
- [Project notes](../CLAUDE.md): what ForgeSites is, every decision and the rules the code keeps
