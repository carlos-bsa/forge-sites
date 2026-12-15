# Troubleshooting

Start with the banners on **Home**: most problems show there with a button
that fixes them. **Setup > Check everything** runs a full health check.

| What you see | What to do |
| --- | --- |
| `acme.test` doesn't open | On Home, make sure **Web**, **.test DNS** and **PHP** are on. |
| "Another program is using port 80/443" | Press **Stop Lando**, or stop the WSL Apache/nginx from the banner, or pick other ports on **Services**. |
| Browser warns about the certificate | **Setup > Trust HTTPS certificate again**, then restart the browser. |
| "Error establishing a database connection" | Check MariaDB on **Services**. If the site has its own `wp-config-local.php`, use **Let ForgeSites manage it** or the [environment variables](sites.md#environment-variables). |
| Site needs a PHP version that isn't installed | Install it on the **PHP** page (or from the banner). |
| Mail isn't showing up | Turn on **Mailpit** on Home. |
| Closed the pull/push window and don't know if it finished | The site's **Hosting** tab shows it; **Show Log** opens the output again. |
| `db.test` doesn't open | Turn on **Web** and **PHP** on Home. |
| The app is slow to open | **About** shows how long each start step took; **Copy Slow Start Report** and send it over. |
| The app closed unexpectedly | Open it again: it shows what happened (also saved in `%LOCALAPPDATA%\ForgeSites\crash.log`). Send that along. |

When reporting a problem, include **About > Copy Report**.
