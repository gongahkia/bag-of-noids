# Handoff, 17 December 2026

Work moves from the company laptop to another machine. Everything below is
on `origin/main` as of this commit. The record of what was built is in
[NEXT-WORK-2026-12-16.md](NEXT-WORK-2026-12-16.md) ("The 13 agreed items")
and [ENGINEERING-REVIEW-2026-12.md](ENGINEERING-REVIEW-2026-12.md)
("Changes made, 17 December 2026").

## Ground rules (unchanged)

- Keep README.txt and every other README byte-for-byte unchanged; notes go
  in `docs/`.
- Atomic commits; push only when asked.
- Tests use isolated fixture profiles and synthetic data; never touch a real
  HCB profile (the owner's runs on port 4396), chats, schedules or accounts.
  Keep credentials out of logs and commits.
- On a small machine: run tests one file at a time at low priority, never
  two Chromiums at once.

## 1. Finish testing (nothing below has had a full run)

The full web suite and the full `cmd/hot-cross-buns` Go package were not run
after the 13 items (the owner asked to keep memory free). Do this first:

- Web: each `web/tests/*.test.mjs` on its own (`node --test <file>`), from
  a detached worktree with `browser-extension/vendor/bread.js` copied in.
  The web fixture now sets `HCB_TEST_SECRETS_DIR`.
- Go: `go test ./internal/...` per package; for `cmd/hot-cross-buns`
  compile once (`go test -c -o /tmp/cmd.test ./cmd/hot-cross-buns/`) and
  run it in slices with `-test.run` (the whole package at once ran out of
  memory on 8 GB).
- Rebuild the runtime binary first: the prebuilt
  `runtime/hot-cross-buns-runtime` the web fixture uses is stale (it
  predates the local-model removal). Point tests at a fresh build with
  `HOT_CROSS_BUNS_WEB_BINARY`.
- Expect failures in old `cmd` tests of the retired own-Google route
  (`add-google`, `usesBundledGoogle`, `googleAccessField`, KindGoogle setup
  and sign-in flows); update or delete them to match the notice.
- Written but never run: `TestConnectorSecretsLeaveTheFileAndComeBack`
  (internal/auth), `TestConnectorSourcesLookBeforeBuilding`,
  `TestScorecardCountsWhatHappenedToEachItem` (cmd), `web/tests/secrets.test.mjs`,
  and the web suites touched by voice, Models and the setup checklist.
- Then run the scripted day once (`node scripts/scripted-day.mjs`; spends
  subscription usage) and paste its table into ASSISTANT-ATTENTION.md.

## 2. Agreed but not built yet

From comparing the code with the agreed scope on 17 December 2026:

1. **Gmail-triggered checks are broken (regression).** `new_mail`,
   `reply_by` and `before_meeting` account triggers
   (`cmd/hot-cross-buns/job_account_trigger.go`, `internal/jobs/account_trigger.go`)
   still require a `KindGoogle` connection, which is retired. Make them work
   on `KindSubscription` connections: use the subscription `read`
   operation with a read-only tool chosen from the service's tool list
   (for example a Gmail search tool with a query such as `in:inbox
   after:<unix>`, a thread read for `reply_by`, a Calendar events tool with
   a time window), and pull item IDs out of the result generically. First
   list the real tool names and input schemas from Codex (`codex app-server
   --stdio`, `initialize` with `capabilities.experimentalApi`, then
   `mcpServerStatus/list` with `serverName: codex_apps`); the setup check
   already uses `gmail.get_profile`, `gmail.list_labels`,
   `google_calendar.get_profile`, `google_calendar.list_calendars`. Sending
   mail already works through the subscription connector's `action`
   operation (it waits for exact approval); Gmail attachments were not
   checked.
2. **Connector self-test before a scheduled brief.** `checkSubscriptionConnectors`
   runs at `setup check` and in the setup checklist only. Run it before a
   brief (`command_job.go`, `preparedJobWorkRequest`); if it fails, say
   which connector is missing and how to fix it, and don't send a brief
   built on nothing.
3. **Keys for chat-written extensions.** Only remote MCP connectors got
   Keychain secrets (`internal/keychain`, `internal/auth/connector_secrets.go`).
   Add a per-extension secret pasted in Settings or a review card, kept in
   the Keychain, injected at call time, never shown to the model or written
   to history (see EXTENSIONS.md).
4. **Calendar clashes as follow-ups.** Clashes are raised in chats and
   briefs by guidance (`workrun.ClashGuidance`) but don't arrive as
   follow-up items. Add them to what `web/followups.mjs` shows, mutable by
   "less of this".
5. **Steering in follow-ups.** Briefs and scheduled checks read
   `steering.json`; the follow-up list does not. Filter or rank follow-ups
   by the saved preferences.
6. **Claude Code connectors.** Gmail and Calendar come only through Codex
   (`subscription://codex/...`). Add a Claude Code bridge (claude.ai
   connectors) once the `claude` CLI is installed.
7. **Setup checklist: notifications.** `web/setup-checklist.mjs` has
   coding, Google, Google check and brief steps; add "notifications
   working".
8. **"Remember how you did that" is guidance only** (`workrun.LearnFromUseGuidance`).
   Make it draft the skill from the run's recorded tool calls, not the
   model's recollection.
9. **Draft sync of the reply being answered.** Text and attachments sync
   between laptop and phone; check that the quoted or replied-to message
   syncs too (`web/public/draft-merge.mjs`, `draft-sync-page.test.mjs`).

## 3. Other open items

- Calendar isn't connected on the owner's Codex, so its live check skips.
- Unused Google HTTP code remains in `internal/connector`; remove once the
  triggers above no longer need it.
- Checks on a real phone over Tailscale (send later, push, the Shortcut,
  draft sync, phone voice).
- Correcting a follow-up and routine offers are built; spotting routines is
  guidance-driven (`workrun.RoutineGuidance`).

## Machine notes

- The memory-guard scripts used on the old laptop lived in a temporary
  folder and are gone. The idea: wait for about 20% free memory, run at
  `nice 19` with `GOMAXPROCS=2`, stop the test if memory pressure rises.
- Needed locally: Go, Node, Codex CLI signed in with ChatGPT
  (`codex login status`), optionally Pi and ACP agents, local Whisper for
  voice.
