# Control panel

This fork adds a web control panel to [Gatus](https://github.com/TwiN/gatus): add, edit, pause, test and delete monitors,
and set up Telegram and email alerts, in the browser. Every alert also says how long the outage lasted.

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
- The panel only writes `panel.yaml`. It contains the bot token and the mail password in clear text, so keep it private.
  Monitors from your other YAML files are shown, but can only be changed there.
- A change is checked like Gatus would load it before it is saved. Gatus then reloads, which takes one to two seconds in
  which the status page doesn't answer. All checks run again, and failures counted so far start at zero.
- A configuration file that is broken by hand is ignored while Gatus is running, but Gatus won't start with it.
- Gatus identifies a monitor by its group and name. Renaming one deletes its history.
- The status page itself is public unless you configure [security](../README.md#security).
- There is one password and no user accounts.

## Merge a new version of Gatus
All additions live in new files: `panel/`, `config/panel.go`, `watchdog/outage.go` and `web/app/src/views/admin/`.
Existing files only have a few changed lines, marked with `gatus-panel`: `main.go`, `api/api.go`, `config/config.go`,
`watchdog/alerting.go` and `web/app/src/router/index.js`.

```console
git fetch https://github.com/TwiN/gatus.git master
git merge FETCH_HEAD
```
`web/static` is generated. If it conflicts, take either side, then run `make frontend-install frontend-build` and commit.
On GitHub, **Sync fork** does the same when there is no conflict. Never choose **Discard commits**, it deletes the panel.
