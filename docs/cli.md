# Command line

The app runs all of these for you; they're here for people working on
ForgeSites or who prefer a terminal. Run them inside WSL.

```text
siteman sites                         list every site
siteman add [path] [--name n] [--php 8.3] [--secure]
siteman php install 8.3               install a PHP version (ondrej/php PPA)
siteman php use 8.2 [site]            pin a site's PHP ("project" follows pantheon.yml again)
siteman secure <site>                 HTTPS for a site
siteman db install 10.6               install a MariaDB version
siteman db use 10.6                   use that MariaDB for every site
siteman db use 10.4 my-site           move one site ("default" to undo)
siteman wpconfig my-site [--replace]  write the site's wp-config-local.php
siteman parts                         show the parts
siteman parts web=off mail=on         switch parts
siteman snapshot ...                  database snapshots
siteman mail install                  download Mailpit
siteman clone <repo> [--https]        clone a repository into the sites folder and add it
siteman ssh-key [--create]            your SSH public key
siteman redis [install]               Redis's state; install it (as root)
siteman search [install 8|7]          Elasticsearch's state; download it
siteman parts redis=on search=off     switch Redis and Elasticsearch
siteman node help                     nvm versions
siteman pantheon help                 pull and push
siteman wpengine link|unlink|pull     WP Engine installs (pull only; siteman wpengine for usage)
siteman media <site> on [addr] | off  load uploads missing here from live
siteman terminus ... | siteman wp ... Terminus and wp-cli
siteman ai ...                        Claude Code and the MCP server
siteman mcp                           the MCP server itself
siteman status | doctor
siteman start | stop | restart        the systemd unit
siteman setup                         root setup (the app does this)
```
