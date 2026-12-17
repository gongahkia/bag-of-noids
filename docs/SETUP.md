# Setup

How Hot Cross Buns gets connected, as of 17 December 2026. It works through
a coding subscription you already pay for (Codex on a ChatGPT plan, Claude
Code on a Claude plan, or Pi), or an API key. There are no local chat models
(removed 17 December 2026); local Whisper voice stays.

## Gmail and Google Calendar through the subscription

Gmail and Google Calendar are reached through the signed-in Codex CLI's own
connected apps, not through a Google Cloud project of yours. HCB never holds
a Google credential: Codex signs in, and you connect Gmail and Calendar once
in Codex (`/plugins`, or ChatGPT's connected apps).

- Connector kind `subscription` (`internal/connector/subscription.go`),
  resource `subscription://codex/<namespace>`. Operations: `status`, `read`
  (read-only tools only) and `action` (any other tool), which goes through
  the same exact review as every external action; a failed write is marked
  uncertain, never retried.
- Bridge: `internal/cliagent/codex_connectors.go` lists the Codex app-server's
  `codex_apps` tools (`mcpServerStatus/list`) and calls one directly
  (`mcpServer/tool/call`) in an ephemeral read-only thread. Every connector
  runtime in the app gets the bridge.
- Connections → "Use your subscription's Gmail and Calendar" (or `hot-cross-buns
  setup use-subscription-google`, or asking in the chat) adds the two
  connections. They hold no credential.

### The connector self-test

A listed tool is not proof: on 17 December 2026 the owner's Codex listed
Google Calendar tools but answered "Google Calendar is not connected" to a
real call. So the self-test makes one real read-only call per service
(`gmail.get_profile` or `gmail.list_labels`; `google_calendar.get_profile`
or `google_calendar.list_calendars`) and reports only whether it worked and
how to fix it, never account data (`checkSubscriptionConnectors`). It runs
from `hot-cross-buns setup check --google --json`, from the setup checklist,
and when the assistant is asked whether Gmail or the calendar works
(inspection topic `setup`).

This is a deliberate deviation from "ask the model to try a read": a fixed
read by HCB itself is deterministic, costs no model turn, and cannot be
talked into reporting success.

Open: Claude Code subscriptions are not bridged yet. The plan is to allow
claude.ai connector reads through the SDK's `can_use_tool` and gate writes
the same way; the `claude` CLI was not installed on the development Mac.

### The own-Google-project route is removed

Connecting Google with your own Google Cloud desktop OAuth client, and the
build-time bundled client, are removed (`add-google`, `add-google-bundled`,
`google_distribution.go`, the Google sign-in). A Google connection saved
before then stays in the settings file untouched but no longer runs: every
read, action, sign-in or new-mail trigger on it stops with the notice
"Google connections through your own Google Cloud project were removed…",
which points to the subscription route (`connector.RetiredKinds`). New-mail
triggers are replaced by a schedule made in the chat that reads Gmail through
the subscription. The connector package's Google HTTP client code is still
present and unused by the app; removing it is a follow-up. Mac Calendar is
deliberately not supported (too Mac-specific).

## Coding subscriptions

Models → Coding agents lists Codex, Claude Code and Pi with whether each is
installed and signed in (`web/coding-clis.mjs`). Detection reads status only,
never tokens: `codex login status`, `claude auth status`, and whether Pi's
`~/.pi/agent/auth.json` holds a sign-in. "Sign in" starts the tool's own
sign-in: Codex opens the browser; Claude Code and Pi open a Terminal window.
HCB never sees a password. The page re-checks every few seconds while a
sign-in is under way. Laptop only (op `coding-clis`).

## Voice without keys

Live voice needs no key: a voice conversation uses local Whisper for what you
say and this computer's own voices for replies. ElevenLabs is optional. Add a
key (and, optionally, a voice ID) in Settings → Voice; it is stored in the
macOS Keychain under the service `hot-cross-buns` (`web/secrets.mjs`), written
through `security -i` on standard input so it never appears in a process
list, a log or a file, and never shown again. `ELEVENLABS_API_KEY` in the
environment still works. Tests use a private folder
(`HCB_TEST_SECRETS_DIR`), never the Keychain. Laptop only (op `voice-key`).

## The setup checklist

There is no setup walkthrough or health page. Each time follow-ups are
checked, the checklist (`web/setup-checklist.mjs`) looks at what is actually
true and raises only the next missing step as a follow-up with a button that
does it:

1. No coding subscription signed in → "Sign in…" opens Models → Coding agents.
2. No subscription Gmail and Calendar connections → "Connect" adds them.
3. Gmail or Calendar failing the real read → the fix, and "Check again".

A step that becomes true disappears. Dismiss leaves a step alone for as long
as it stays the same (`followups.mjs`), so you are asked once. The Gmail and
Calendar read runs at most every six hours, or at once after a setup change.
`hot-cross-buns setup check --json` reports what the checklist sees.

## Offering the daily brief

Once Gmail and Calendar pass the real read and no brief is scheduled, the
checklist's last step offers one: "Want a short brief each morning?". "Yes,
set it up" puts the request in the box ("Set up a daily brief each weekday at
8am…") for you to send; the assistant then proposes the schedule for review.
Dismiss means it is not offered again while nothing changes.

## Connecting other services from the chat

Ask in the chat ("connect Linear"). The assistant:

1. Looks first (inspection topic `connector_sources`): saved connections, the
   subscription's own apps (Codex's connected apps), and remote servers in
   the official MCP registry (`registry.modelcontextprotocol.io`; only the
   service name is sent). It uses one that fits and says what it found.
2. Builds only if nothing fits: update setting `connector`, action `add`, a
   remote MCP server (HTTPS only) with `none`, `bearer` or `oauth` sign-in
   and the tool it reads or searches with. You review it before it is saved.
3. Keys never go through the chat. You paste a key in Connections → the
   connection, or press Sign in for OAuth (in your browser). Connector
   secrets (`connector-…` credentials) are kept in the macOS Keychain under
   the service `hot-cross-buns-connector` (`internal/keychain`); the private
   credential file holds only a placeholder. Provider API keys stay in that
   file as before. An existing connector credential moves to the Keychain
   the next time the file is written. If the Keychain cannot be read, the
   connection reads as signed out; the placeholder is never written over the
   real secret. Tests use a private folder (`HCB_TEST_SECRETS_DIR`).
4. Proves it works (action `prove`): the tool list, then one real read or
   search with real arguments. The assistant says it works only when
   `verified` is true. Actions through the connection still wait for your
   exact approval.

Tests: `TestConnectorSecretsLeaveTheFileAndComeBack` (internal/auth) and
`TestConnectorSourcesLookBeforeBuilding` (cmd/hot-cross-buns).
