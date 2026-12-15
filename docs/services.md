# Redis and Elasticsearch

ForgeSites runs one Redis and one Elasticsearch for all your sites. Both are
**off until you turn them on** (Home, or the Services page), and turning one
off frees its memory and port. Closing the app leaves them as they are.

## Turning them on

- **Redis:** turning it on the first time installs Ubuntu's Redis in WSL, with the
  phpredis extension for your PHP versions, then starts it. Ubuntu's own
  Redis service is switched off so ForgeSites can run it.
- **Elasticsearch:** turning it on the first time asks which version to download:
  **8** (ElasticPress 4 and 5) or **7.17** (older ElasticPress, older
  hosts). It's Elastic's own build, about 600 MB. It takes about a minute to
  start and uses about 1 GB of memory. Services > Elasticsearch can install
  the other version and switch between them; each keeps its own indexes.

## What each site gets

Nothing to assign: while a service is on, **every site gets its own space**
and its settings are written for it.

| | Redis | Elasticsearch |
| --- | --- | --- |
| Each site's space | its own database number (1, 2, 3...) and key prefix `<site>:` | indexes starting with `<site>-` |
| WordPress | `WP_REDIS_HOST`, `WP_REDIS_PORT`, `WP_REDIS_DATABASE`, `WP_REDIS_PREFIX` and `WP_CACHE_KEY_SALT` in `wp-config-local.php` (Redis Object Cache, WP Redis) | `EP_HOST` and `EP_INDEX_PREFIX` (ElasticPress), set before `wp-config.php` loads, the way Pantheon sets them |
| Pantheon sites with Pantheon's variables on | `CACHE_HOST`, `CACHE_PORT`, `CACHE_PASSWORD`, `CACHE_DB` (WP Redis) | same as above |
| Any PHP site | `FORGESITES_REDIS_*` variables | `FORGESITES_ELASTICSEARCH_*` variables |

A site's number stays the same when you add or remove other sites. The
site's **Database** tab shows its Redis database, prefix and index prefix
with copy buttons, and **Flush Redis Cache** empties only that site's
database.

## Connecting Navicat or another tool

Services > Redis or Elasticsearch shows **Connect a tool** with copy
buttons. From Windows use:

| | Redis | Elasticsearch |
| --- | --- | --- |
| Host | `127.0.0.1` | `http://127.0.0.1:9200` |
| Port | `6379` | `9200` |
| Login | none | none |

Redis works with Navicat (Redis connection), RedisInsight or Another Redis
Desktop Manager; open the site's database number to see its keys.
Elasticsearch works with Elasticvue or any tool that takes a URL.

Both listen on 127.0.0.1 only, so nothing outside your computer can reach
them, which is why there's no password.
