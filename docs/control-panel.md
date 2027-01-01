# Control panel

This fork adds a web control panel to [Gatus](https://github.com/TwiN/gatus): add, edit, pause, test and delete monitors,
and set up alerts through Telegram, email, Slack, Discord and every other service that Gatus supports, in the browser. Every alert also says how long the outage lasted.

## Start it
Copy [`.examples/control-panel`](../.examples/control-panel) to the server, put `GATUS_PANEL_PASSWORD=...` in a file called
`.env` next to `compose.yaml`, run `docker compose up -d` and open `http://<server>:8080/admin`.

| Variable               | Meaning                                                                                |
|:-----------------------|:---------------------------------------------------------------------------------------|
| `GATUS_PANEL_PASSWORD` | Password of the panel, at least 12 characters. The panel is off if it is not set.      |
| `GATUS_CONFIG_PATH`    | Must be a **directory** that Gatus may write to.                                       |
| `TZ`                   | Time zone used in alerts, for example `Europe/Berlin`.                                 |

Put a reverse proxy with HTTPS in front of it if it is reachable from the internet. Without HTTPS, the password is sent
in clear text. The proxy should set `X-Forwarded-Proto`, so that the session cookie is marked as secure.

## Good to know
- The panel only writes `panel.yaml`. It contains the passwords and tokens of your alert services in clear text, so keep it private.
  Monitors from your other YAML files are shown, but can only be changed there.
- A change is checked like Gatus would load it before it is saved. Gatus then reloads, which takes one to two seconds in
  which the status page doesn't answer. All checks run again, and failures counted so far start at zero.
- A configuration file that is broken by hand is ignored while Gatus is running, but Gatus won't start with it.
- Gatus identifies a monitor by its group and name. Renaming one deletes its history.
- The status page itself is public unless you configure [security](../README.md#security).
- Each alert service can be set up once, because Gatus has one destination per service. Saved passwords and tokens are
  never shown again. A service that isn't in the list may work with **Webhook (any service)**.
- **Send test** sends an example outage and its recovery. On GitHub, for example, it opens an issue and closes it again.
- Set `concurrency: 50` in your own `config.yaml`, as in the example. With the default of 3, a few sites that don't
  answer hold up all other checks.
- There is one password and no user accounts.

## How many monitors
Measured with the limits of a Google Cloud e2-micro (25% of a core, 45 disk writes per second), HTTPS checks once a minute
and `concurrency: 50`: 1,000 monitors work, and the disk is the limit at about 3,000. Plan with 300 or fewer, because

- the web pages take under a second to load with 300 monitors, and over three seconds with 1,000
- Gatus starts monitors one after the other, 0.2 seconds apart, every time a change is saved: 300 take over a minute

An HTTPS check sends up to 2.3 kB, so one check per minute adds up to at most 0.1 GB of outgoing traffic per month. It is
about a tenth of that for sites that keep the connection open. On Google Cloud, only 1 GiB per month is free by default,
but [200 GiB with the Standard network tier](https://cloud.google.com/network-tiers/pricing).

## Merge a new version of Gatus
All additions live in new files: `panel/`, `config/panel.go`, `watchdog/outage.go`, `web/app/src/panel.css` and
`web/app/src/views/admin/`. Existing files only have a few changed lines, marked with `gatus-panel`: `main.go`, `api/api.go`, `config/config.go`,
`watchdog/alerting.go`, `web/app/src/main.js` and `web/app/src/router/index.js`. Alert services are listed in
`panel/channels.go`. Its test fails if Gatus renames a setting.

```console
git fetch https://github.com/TwiN/gatus.git master
git merge FETCH_HEAD
```
`web/static` is generated. If it conflicts, take either side, then run `make frontend-install frontend-build` and commit.
On GitHub, **Sync fork** does the same when there is no conflict. Never choose **Discard commits**, it deletes the panel.
