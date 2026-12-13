# Running in the background

Hot Cross Buns can keep running after its window closes, so chat, scheduled
work, connector triggers and notifications stay available. Turn it on in
**Settings → This device → Run in the background**, or from a checkout:

    make service-install   # start at sign-in and now
    make service-status
    make service-remove

`web/service.mjs` installs the existing web host (`web/main.mjs`) as a
per-user service:

| System | Service | Log |
| --- | --- | --- |
| macOS | LaunchAgent `com.hot-cross-buns.web` in `~/Library/LaunchAgents` | `~/Library/Application Support/Hot Cross Buns/logs/service.log` |
| Linux | systemd user unit `hot-cross-buns-web.service` | `journalctl --user -u hot-cross-buns-web.service` |
| Windows | Task Scheduler task "Hot Cross Buns" at logon, running a wrapper script that restarts after a crash | `%APPDATA%\Hot Cross Buns\logs\service.log` |

It runs only while the computer is on and the user is signed in. It listens on
`127.0.0.1` only, like `make run`. The service file carries `PATH` and the
Hot Cross Buns configuration variables so installed agent CLIs (Codex, Pi, …)
are found; it copies no other environment. A second start on the same port
prints the running address instead of failing.

Turning the switch on from a window started with `make run` installs the
service; it takes over once that window's process exits. Turning it off from
the service's own page answers first, then stops the service.

Tests inject `backgroundService` into `startWeb` (see `web/tests/fixture.mjs`)
so they never change the login items of the machine running them.

Verified 9 December 2026 on macOS: the generated plist passes `plutil -lint`;
the host started with a stripped environment and an isolated profile served
its page; a second start reported the running address. Linux and Windows
service files are unit-tested only.

## Where to host HCB

Keep the personal assistant on the computer where you use your files, model
logins and browser. The Node app manages local processes and a persistent
profile. Its desktop listener checks loopback requests. The paired Chromium
[extension](BROWSER.md) can contact only `127.0.0.1` on the browser's own
machine. Those boundaries are part of the design.

For access from your phone, keep the desktop port private. Use the separate
[paired phone listener](PHONE-ACCESS.md) over
[Tailscale Serve](https://tailscale.com/docs/features/tailscale-serve).
Restrict access in the tailnet, retain HCB's device pairing and leave
public Funnel off. With a sleeping or disconnected host, phone requests
and background work must wait for the host to return.

| Option | What works | What changes |
| --- | --- | --- |
| Signed-in Mac, Linux PC or Windows PC | Existing app, local agents, files, schedules and same-machine browser pairing | The host must be awake and reachable. |
| A private, always-on computer | A separate installation could run its own schedules and serve paired phones | It has its own files, permissions, browser and model access. Signing into it and managing its storage, updates and access are separate decisions. There is no live sync or remote control of a laptop's tabs. |
| Vercel | A separate public information site or static demonstration using invented data | The full assistant depends on local listeners, durable writable state and resident workers. Moving the front end alone would also break its local trust boundary. |

[Vercel Functions](https://vercel.com/docs/functions/runtimes) provide
temporary writable space and have
[request duration limits](https://vercel.com/docs/functions/configuring-functions/duration).
[Vercel Sandbox](https://vercel.com/kb/guide/vercel-sandbox-duration-and-persistence)
can preserve a filesystem snapshot between sessions. A snapshot cannot keep
a user's desktop session running or reach the local extension. This is an
architecture assessment. No hosted environment or public endpoint was
provisioned or tested.

## Notifications

**Settings → This device → Notifications** (on by default) controls native
system notifications:

- scheduled results (supervisor, `cmd/hot-cross-buns/desktop_notification.go`);
- an action waiting for review;
- a task that finishes while no Hot Cross Buns window is open.

| System | Mechanism |
| --- | --- |
| macOS | the bundled `HCBNotifications.app` (opens the exact review or update when clicked); `osascript` when the helper is absent |
| Linux | `notify-send` |
| Windows | a PowerShell toast; title and body travel as base64 literals so untrusted text never becomes script |

The web host notifies only through `options.desktopNotify`, which
`web/main.mjs` supplies; test fixtures pass none or a recorder. A change to
the setting applies to chats opened afterwards. Windows toasts are
unit-tested and cross-compiled only.
