# Handoff, 17 December 2026

Work moves from the company laptop to another machine. Everything up to the
17 December items is on `origin/main`; the commits listed in section 2 are
local only, not pushed. The record of what was built is in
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
after the 13 items (the owner asked to keep memory free), nor after the
17 December items in section 2. Every change since then has been
compile-checked only (`go vet`, `node --check`). Do this first:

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
- Old `cmd` tests of the retired own-Google route may still fail. The Gmail
  watch ones were deleted (section 2, item 12). Others still build
  KindGoogle connections: `TestGoogleGoalWatchFollowsSameAccountAndStopsBeforeReadingDifferentAccount`,
  `TestGoalAccessChecksSelectedReadsWithoutChangingWatchHistory`,
  `TestScheduledNotificationConditionsCannotHideFailedAccountReads`,
  `TestWorkGmailReconcileChecksSentWithoutRetryingOrChangingSealedAction`,
  `TestCalendarWatchStableWithinLocalDayAndDetectsChangedEvents`,
  `TestCalendarPermissionModePreservesOtherServicesAndRejectsInvalidMode`,
  and the catalog and sign-in tests. Delete or update each one that fails.
- Written but never run:
  - Earlier: `TestConnectorSecretsLeaveTheFileAndComeBack` (internal/auth),
    `TestConnectorSourcesLookBeforeBuilding`,
    `TestScorecardCountsWhatHappenedToEachItem` (cmd),
    `web/tests/secrets.test.mjs`, and the web suites touched by voice,
    Models and the setup checklist.
  - 17 December, Go: `job_account_trigger_subscription_test.go`,
    `TestSubscriptionTriggerToolMustMatchTheKind` (internal/jobs),
    `codex_native_executable_test.go`, `subscription_preflight_test.go`,
    `job_clashes_test.go`, `claude_connectors_test.go`,
    `TestRetiredGmailWatchFailsBeforeAnyNetworkAccess` (cmd),
    `internal/steering/judge_test.go`, `internal/clashes/clashes_test.go`,
    `internal/workhome/overview_clash_test.go`,
    `internal/extension/secrets_test.go` and
    `internal/tools/skill_recorded_test.go`.
  - 17 December, web: additions to `web/tests/followups.test.mjs` and
    `web/tests/setup-checklist.test.mjs`, and the new
    `web/tests/draft-sync-page.test.mjs` case (Chromium).
- Then run the scripted day once (`node scripts/scripted-day.mjs`; spends
  subscription usage) and paste its table into ASSISTANT-ATTENTION.md.

## 2. Built 17 December 2026, waiting for tests and manual checks

All local commits on `main`; none pushed.

1. **Gmail-triggered checks run through the subscription** (`d16418597`).
   `new_mail`, `reply_by` and `before_meeting` bind to the subscription's
   Gmail or Google Calendar connection and record one read-only tool
   (`AccountTrigger.Tool`, from `jobs.SubscriptionTriggerTools`):
   `gmail.search_email_ids`, `gmail.read_email_thread` and
   `google_calendar.search_events`. These names come from Codex 0.178.0.
   Their result format hasn't been seen, because Gmail and Calendar
   return `USER_NOT_LOGGED_IN` in this machine's Codex. So
   `job_account_trigger_subscription.go` reads the common layouts and fails
   closed: a result it can't read is an error, never "nothing new".
   **Manual:** connect Gmail and Calendar in Codex (`/plugins`), make one
   real call to each tool, and adjust the readers if the layout differs.
   Triggers work only through Codex, not Claude Code (item 5).
2. **Codex bridge `EOF` fixed** (`b66b9dd3b`). The npm launcher
   `bin/codex.js` couldn't read its own `package.json` inside the sandbox.
   `nativeCodexExecutable` now runs the platform binary under
   `@openai/codex-<platform>/vendor/<triple>/bin/codex`. Checked once by
   hand: a real tool listing returned 23 Gmail tools.
3. **One Codex session per check** (`7b232f19f`). `heldSubscriptionBridge`
   keeps one app-server for every page an account check reads.
4. **Connector self-test before scheduled checks** (`ee5252864`).
   `preflightSubscriptionConnectors` runs in `executeJobAttempt` for jobs
   with connectors. If a source isn't answering, the run fails with "Not
   run, so nothing was built on a missing source" plus the fix. When none
   of the probes HCB knows is listed, the result is inconclusive and the
   run goes ahead.
5. **Claude Code connectors** (`f8087675b`). Connections → "Use Claude
   Code's Gmail and Calendar instead" (or `setup use-subscription-google
   --via claude`) saves `subscription://claude/<service>`. Claude Code has
   no direct tool-call command, so each call is one locked-down `claude -p`
   turn: no built-in tools, only that one tool allowed, `dontAsk`. HCB
   checks that the call used exactly that tool and those arguments, then
   returns the tool's own result from the event stream. Tools count as
   read-only only by name (`get_`, `list_`, `search_`, `read_`…), because
   the stream carries no hints. **Found:** `claude mcp list` shows Gmail
   and Calendar connected, but in `claude -p` they report `needs-auth`, so
   the self-test will say so. **Manual:** run `claude`, open `/mcp`, sign
   in, then run the self-test. The probe tools (`get_profile`,
   `list_labels`) are Codex's names; Claude's may differ and give an
   inconclusive result. Adjust `subscriptionServices` once the real names
   are known.
6. **Calendar clashes as follow-ups, and steering in follow-ups**
   (`e17b932d9`). Clashes are stored in `clashes.json`
   (`internal/clashes`), from the `clash` app setting in chats and from
   `Clash: <title> | <RFC3339> | <detail>` lines in scheduled runs. They
   appear in "needs" as kind `clash`. `steering.Judge` marks overview items
   muted or raised, and `web/followups.mjs` hides muted items and lists
   raised ones first.
7. **Setup checklist: notifications** (`a2e9eb10c`). The last step is
   offered when neither desktop notifications nor a paired phone is set
   up.
8. **Reply-quote draft sync** (`41b2cb60f`). The code already synced it. A
   browser test now covers it.
9. **Keys for chat-written extensions** (`c285d5318`).
   `permissions.secrets` lists names such as `WEATHER_API_KEY`. The person
   pastes each one in Settings → Extensions → the extension. It is kept in
   the Keychain (`extension.<id>.<NAME>`), passed to the tool as an
   environment variable at call time, and replaced with `[key removed]` in
   anything the tool prints. Examples run only once the key is saved.
   **Manual:** install one extension with a key and check the key never
   appears in the chat.
10. **"Remember how you did that" uses the real steps** (`bc2aee0ea`). The
    skill offer reads the previous turn's recorded tool calls (names only,
    from the activity record). It refuses a skill that names a tool the
    task never called, and appends the recorded steps.
11. **Retired Google code removed** (`5802bb5ad`). The Gmail change-only
    watch called Google's history and profile endpoints directly, skipping
    the retirement check. It is gone. An old Gmail watch now fails before
    any network access, and new goals and follow-ups refuse a retired
    Google connection. The remaining KindGoogle runtime in
    `internal/connector` (Drive, Docs, Sheets, `gmail_send`) is unreachable
    because invoking a retired kind is refused. Deleting it means
    rewriting many `internal/connector`, `internal/tools` and
    `internal/workrun` tests; that is left for after the test run.

## 3. Other open items

- Checks on a real phone over Tailscale (send later, push, the Shortcut,
  draft sync, phone voice).
- Correcting a follow-up and routine offers are built; spotting routines is
  guidance-driven (`workrun.RoutineGuidance`).
- Dead code that staticcheck reports and that has nothing to do with Google
  (`runJobProcess`, `runDueJobs`, `update` in `command_update.go`,
  `modelFromProviderName`, `addString`/`removeString`): check, then delete.

## 4. Voice: cheaper live voice and continuous conversation (research only)

The Caramel-2 local voice proposal is set aside for now. Its notes are in
git history (`e64e7bc2d`). It was replaced by research into cheaper cloud
voices and a continuous, Claude-style conversation:
[research/voice-cost-2026-12.md](research/voice-cost-2026-12.md).

In short: Deepgram Flux for listening (its model decides when you've
finished a turn) plus Inworld TTS-2 Flash for speaking costs about $0.80
per active hour, against about $1.30 for today's ElevenLabs setup. The
bigger change in feel is design, not vendor:

- keep the microphone stream open;
- start the answer on Flux's "probably done" signal;
- speak the answer sentence by sentence while it is still being written;
- stop playback the moment you talk over it.

Nothing is built. The owner should choose a vendor before work starts.

## Machine notes

- The memory-guard scripts used on the old laptop lived in a temporary
  folder and are gone. The idea: wait for about 20% free memory, run at
  `nice 19` with `GOMAXPROCS=2`, stop the test if memory pressure rises.
- Needed locally: Go, Node, Codex CLI signed in with ChatGPT
  (`codex login status`), optionally Pi and ACP agents, local Whisper for
  voice.
