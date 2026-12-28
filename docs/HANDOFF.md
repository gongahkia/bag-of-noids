# Handoff, 17 December 2026

Work moves from the company laptop to another machine. Everything up to the
17 December items is on `origin/main`; the commits listed in section 2 are
local only, not pushed. The record of what was built is in
[NEXT-WORK-2026-12-16.md](NEXT-WORK-2026-12-16.md) ("The 13 agreed items")
and [ENGINEERING-REVIEW-2026-12.md](ENGINEERING-REVIEW-2026-12.md)
("Changes made, 17 December 2026").

## Work on next, noted 27 December 2026

Built and passing tests, but never tried for real. Live checks so far used
Codex (`gpt-6.2-sol`) on one Mac, with phones only simulated in Chromium.

First:

- **A real phone.** Swiping the menu closed, pulling a page down to close it,
  the phone's own back gesture, space around the notch, typing with the
  on-screen keyboard open, and questions with answers to tap (the "Something
  else" field must not make an iPhone zoom in).
- **Claude as the model.** Ordinary chat, file edits, memory, schedules,
  browser use, asking a question to tap, and drawing its answer noids
  ([CHAT-QUESTIONS.md](CHAT-QUESTIONS.md)). Check how long a drawing takes and
  what it costs; on Codex it was 12 to 24 seconds and 6,500 to 8,000 tokens.

Also not tried:

- A second laptop, a friend's bag, Gmail and Calendar, voice, and the owner's
  own Chrome with signed-in sites.
- A question asked by a scheduled run, schedules repeating over several days,
  noids sharing a big job, and very large files.

The owner's real copy, since 28 December 2026:

- **It runs as a background service** on port 4317
  ([BACKGROUND-SERVICE.md](BACKGROUND-SERVICE.md)). Started from
  `.claude/launch.json`, it was stopped by the Claude app after 38 minutes, and its
  schedules with it. Treat 4317 and 4396 as real.
- **To rebuild it, only when asked:** check it isn't busy, run `make build`, then
  reinstall the service with Node 26.7.0. Don't start the launch entry; the port is
  taken.
- **The service keeps the `PATH` of the shell that installs it.** Leave out
  temporary folders (`fnm_multishells`, `.claude/rm-guard`) and include
  `~/.local/share/fnm/aliases/default/bin`, where Codex is. A plain
  `make service-install` doesn't do this.
- It runs from this folder, so moving or renaming the folder means reinstalling.
- Untried: starting at sign-in, and a schedule or a Codex reply from the service.

Changed on 28 December 2026, with tests and a real Codex check:

- **A waiting card or plan no longer blocks the chat.** Every message reaches
  the noid, a change in words redoes the request, and Stop or "forget it" puts
  a plan away ([APPROVALS.md](APPROVALS.md), "Talking while something waits").
  A plain yes approves the small, undoable kinds and plans; sends, browser steps
  and commands keep their button.
- **It can rename and move files** (`filesystem` operation `move`,
  `internal/fileaccess/move.go`), with the usual folder approval. It never
  replaces a file and cannot move to another drive.
- **A plan left from before a restart** no longer keeps the Plan button in the
  message box. It is still there to open from its task in the chat.
- **Replying to a card.** "nah" puts away the follow-up card it answers
  ([PHONE-ACCESS.md](PHONE-ACCESS.md)); cards have two buttons.
- **Setup is asked in the chat.** After the introduction, the noid asks about
  one setup step at a time in a plain message, and a yes does it
  (`web/setup-checklist.mjs`, `web/followups.mjs`). Only signing in keeps a
  button, since there is no model to answer before it. Untried: a yes with a
  real Gmail connection, and the brief it then offers.
- **Quicker replies once something was forgotten.** Old messages are checked against
  what was forgotten before each reply. The newest ones are now checked right after
  the reply before (`cmd/bag-of-noids/history_ahead.go`), so that step took 0.9
  seconds instead of 7.0. The first message after a start can still wait for it.

Fixed on 27 December 2026, with tests:

- **A model call that hung for minutes.** Codex had lost its connection and said
  nothing. On macOS, a Codex that is quiet for 45 seconds and connected to nothing
  at two checks is stopped, and the turn runs once more on a new one
  (`internal/cliagent/codex_stall.go`). Why Codex lost it is still unknown. Linux and
  Windows keep the ten-minute limit. Each Codex turn now adds a `log: codex` line to
  the chat log, which Save diagnostics includes.
- **Choosing a backup file.** File and folder fields have a Choose button on the
  laptop. "Folder for the restored copy" is filled in for you.
- **Questions to tap on small models.** They get a shorter wording when a quarter of
  their input stays free; the very smallest still go without.
  A small Codex model (gpt-6-luna) given that prompt used it for 13 of 16 questions.
  No model running on a laptop has been tried; none is installed here.

## Ground rules (unchanged)

- Keep README.txt and every other README byte-for-byte unchanged; notes go
  in `docs/`.
- Atomic commits; push only when asked.
- Tests use isolated fixture profiles and synthetic data; never touch a real
  Noids profile (the owner's runs on port 4396), chats, schedules or accounts.
  Keep credentials out of logs and commits.
- On a small machine: run tests one file at a time at low priority, never
  two Chromiums at once.

## 1. Test results, 17 December 2026

Run on the 16 GB machine one package or file at a time, at low priority.

- **Everything passes** after the fixes below: every `internal` package,
  all 495 `cmd/bag-of-noids` tests, and all 91 web files (459 tests; 3
  opt-in live tests skip without their environment).
- Five tests that failed on `origin/main` too are fixed:
  - Two `workrun` small-window tests: guidance for app chats (clashes,
    steering, remembering skills, routines) went into every run's compact
    prompt. Only app chats get it now, at every window size.
  - `work-journeys` 16384: the tool the router picked for a turn now gets
    the same headroom as other required tools.
  - `browser-extension` "two shared tabs": the test hides the built-in
    split-view API itself, so it no longer depends on the Chromium version.
  - `harness-recovery`: a connection that drops before any response
    (EOF, reset, broken pipe) is now retried for every provider, within
    the usual bounded attempts (`agent.InterruptedTransport`).
- The 21 `cmd` failures were all tests of the retired own-Google route;
  they were deleted (`61aa7ecf9`).
- **Not run:** the scripted day (`node scripts/scripted-day.mjs`, spends
  subscription usage), the opt-in live tests, and the manual checks in
  section 2.

How to run them on this machine:

- Use **Node 22.12 or newer**. fnm's default here is 20.19.5, which fails
  most page tests (`node:sqlite`, undici in jsdom). Run with
  `fnm exec --using=26.7.0 node --test tests/<file>.test.mjs`.
- Install packages first: `npm ci --prefix web` and
  `npm ci --prefix app-host` (the web fixture imports
  `app-host/tests/pdf-fixture.mjs`). Then `node web/build.mjs` and
  `node web/build.mjs extension` for `browser-extension/vendor/bread.js`.
- Build the runtime with `node scripts/build-runtime.mjs`, then set
  `BAG_OF_NOIDS_WEB_BINARY` to `runtime/bag-of-noids-runtime`.
- Browser tests need `NOIDS_BROWSER_EVAL_RUNTIME`, a folder with
  `node_modules/playwright`. Here that is
  `~/.npm/_npx/31e32ef8478fbf80`; without it they skip.
- Set `NOIDS_TEST_SECRETS_DIR` to a temporary folder.
- For `cmd`, compile once with `go test -c`, then run in slices of 30
  with `-test.run`.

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
   of the probes Noids knows is listed, the result is inconclusive and the
   run goes ahead.
5. **Claude Code connectors** (`f8087675b`). Connections → "Use Claude
   Code's Gmail and Calendar instead" (or `setup use-subscription-google
   --via claude`) saves `subscription://claude/<service>`. Claude Code has
   no direct tool-call command, so each call is one locked-down `claude -p`
   turn: no built-in tools, only that one tool allowed, `dontAsk`. Noids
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
   **Since 22 December:** clash warnings are a built-in plugin, and the
   store, app setting and line format above are gone. See
   [PLUGINS-PLAN.md](PLUGINS-PLAN.md).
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
