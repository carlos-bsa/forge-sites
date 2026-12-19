# Command line

The app runs all of these for you; they're here for people working on
ForgeSites or who prefer a terminal. Run them inside WSL.

```text
forgesites sites                         list every site
forgesites add [path] [--name n] [--php 8.3] [--secure]
forgesites php install 8.3               install a PHP version (ondrej/php PPA)
forgesites php use 8.2 [site]            pin a site's PHP ("project" follows pantheon.yml again)
forgesites secure <site>                 HTTPS for a site
forgesites db install 10.6               install a MariaDB version
forgesites db use 10.6                   use that MariaDB for every site
forgesites db use 10.4 my-site           move one site ("default" to undo)
forgesites wpconfig my-site [--replace]  write the site's wp-config-local.php
forgesites parts                         show the parts
forgesites parts web=off mail=on         switch parts
forgesites snapshot ...                  database snapshots
forgesites mail install                  download Mailpit
forgesites clone <repo> [--https]        clone a repository into the sites folder and add it
forgesites ssh-key [--create]            your SSH public key
forgesites redis [install]               Redis's state; install it (as root)
forgesites search [install 8|7]          Elasticsearch's state; download it
forgesites parts redis=on search=off     switch Redis and Elasticsearch
forgesites node help                     nvm versions
forgesites video install                 install ffmpeg (as root)
forgesites video compress <file> [--format mp4|webm] [--quality high|balanced|small] [--no-audio] [--width 1920]
                                         a smaller copy next to the file (<name>-optimized.mp4)
forgesites pantheon help                 pull and push
forgesites wpengine link|unlink|pull     WP Engine installs (pull only; forgesites wpengine for usage)
forgesites media <site> on [addr] | off  load uploads missing here from live
forgesites terminus ... | forgesites wp ... Terminus and wp-cli
forgesites ai ...                        Claude Code and the MCP server
forgesites mcp                           the MCP server itself
forgesites status | doctor
forgesites start | stop | restart        the systemd unit
forgesites setup                         root setup (the app does this)
```
