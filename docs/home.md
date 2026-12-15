# Home and the services

## Finding your way

A slim bar on the left takes you to the five places: **Home**, **Sites**,
**Services** (Web, PHP, MariaDB, Mail, .test DNS, Redis, Elasticsearch, Node),
**Hosting** (Pantheon, WP Engine) and **Settings** (General, Setup and repair,
AI assistants, About and updates). Its foot has shortcuts to the mail
**Inbox**, **Adminer** and **Search**.

Press **Ctrl+K** anywhere (or Search) to find a site, service or action by
typing: "pull acme", "adminer", "php"... **Enter** runs the first match, **Esc**
closes it.

## Home

The app opens on **Home**:

- **Banners** for anything that needs you (MariaDB stopped, Mailpit missing,
  another program using the web ports...), each with a button that fixes it.
- **Service cards** with an on/off switch each. Redis and Elasticsearch get
  a card only while they are on.
- **Recent sites** with Open, Logs and Pull, and badges for Pantheon and for PHP
  errors in the last 24 hours (notices and deprecations aren't counted).
- **Connections**: Pantheon, Claude Code, Claude Desktop, Node.
- **Latest mail** caught by Mailpit.

## ForgeSites and its parts

ForgeSites in WSL has two layers:

- **ForgeSites itself** (the "agent") always starts when the app opens. It knows
  your sites, settings, logs and snapshots, and it holds no ports, so it never
  gets in the way of anything else.
- **The parts** are what actually serve your sites. Each has a card on Home:

| Part | What it does |
| --- | --- |
| Web | Serves `<site>.test`. Pick **Caddy** (ForgeSites' own), **your Apache or nginx**, or **Off**. |
| .test DNS | Makes `.test` names reach WSL. |
| PHP | Runs PHP-FPM for every site, each with its own version. |
| Mailpit | Catches every email the sites send. |
| Redis | Object cache, for sites that use one. **Off until you turn it on.** |
| Elasticsearch | Search for ElasticPress. **Off until you turn it on** (about 1 GB of memory). |

Flip a card's switch, or press **Start All** / **Stop All**.
Start All leaves Redis and Elasticsearch alone; Stop All stops them too.
Turning Redis or Elasticsearch on the first time (on **Services**) installs it (see
[Redis and Elasticsearch](services.md)).
ForgeSites remembers each switch, also after a restart.

**Closing the app stops nothing.** Turn parts off on Home when you're done.
To have some parts start whenever the app opens, tick them on **General >
Start when the app opens** (all off by default).

## Your own Apache or nginx

If you already run Apache or nginx in WSL for other projects, choose it on the
Web card. ForgeSites then only stops Caddy and starts yours, to free the ports.
**ForgeSites never writes or changes your Apache or nginx configuration**, so
those projects stay exactly as you set them up.

## Using Lando at the same time

Press **Stop All** on Home before starting Lando; that frees every port.
Or give ForgeSites other ports under **Services** (the site addresses
then include the port, like `http://acme.test:8080`).
