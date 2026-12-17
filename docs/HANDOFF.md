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

1. **Gmail-triggered checks: rebuilt on the subscription, not yet run.**
   Done 17 December 2026. `new_mail`, `reply_by` and `before_meeting` now
   bind to the subscription's Gmail or Google Calendar connection.
   `bindAccountTriggerSource` in `job_account_trigger.go` records one
   read-only tool on the trigger (`AccountTrigger.Tool`, from
   `jobs.SubscriptionTriggerTools`): `gmail.search_email_ids`
   (`in:inbox after:<unix>`, `max_results`, `next_page_token`),
   `gmail.read_email_thread` (`thread_id`, `max_messages`) and
   `google_calendar.search_events` (`calendar_id`, `time_min`, `time_max`).
   The check then uses the connection's `read` operation, so the reviewed
   scope is `read`. A Google connection saved before the change gets the
   removal notice. Todoist `new_task` is unchanged. These tool names and
   input schemas come from Codex 0.178.0 (`mcpServerStatus/list`).
   Their result format could not be seen, because Gmail and Calendar are
   not connected in this machine's Codex (`USER_NOT_LOGGED_IN`). So
   `job_account_trigger_subscription.go` reads the common layouts and
   fails closed: a result it can't read is an error, never "nothing new".
   Still to do:
   - Run the new tests: `job_account_trigger_subscription_test.go` and
     the addition to `internal/jobs/account_trigger_mail_test.go`. They
     compile (`go vet`) but have not been run.
   - Connect Gmail and Calendar in Codex, then make one real call to each
     tool. If the result layout differs, adjust the readers.
   - HCB's own Codex bridge (`cliagent.CodexModel.ConnectorTools`) got
     `EOF` when called from a standalone program on this machine, though
     running `codex app-server` directly with the same flags works. Check
     whether `setup check` works on a fixture profile; if it fails, read
     the sandboxed CLI's stderr in `openArgs`/`prepareCLI`.
   - Each subscription read starts Codex, so the check's read timeout is
     now 3 minutes, against 20 seconds before. A 5-minute schedule with
     several pages may be slow; consider caching one app-server session
     per check.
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
- Unused Google HTTP code remains in `internal/connector`. The account
  triggers no longer need it, so it can go once the old route's tests
  (section 1) are settled.
- Checks on a real phone over Tailscale (send later, push, the Shortcut,
  draft sync, phone voice).
- Correcting a follow-up and routine offers are built; spotting routines is
  guidance-driven (`workrun.RoutineGuidance`).

## 4. Proposed, not agreed: a local voice that sounds human (Caramel-2)

Added 17 December 2026 at the owner's request, to be built later. Spoken
replies today use either the browser's local system voices
(`web/public/voice-playback.mjs`, `speechSynthesis`, which sounds robotic)
or ElevenLabs, which is cloud-based and needs a key
(`web/elevenlabs.mjs`, `voice.speak` in `web/server.mjs`). Caramel-2 would
add a third choice: a natural-sounding voice that needs no key, keeps the
reply text on the laptop and works offline. It is local inference like
Whisper, so it fits the "key-free voice" direction. It does not bring back
the removed local chat models.

What Caramel-2 is. These facts come from the
[repo](https://github.com/naklecha/caramel-2),
[model card](https://huggingface.co/naklecha/caramel-2) and
[launch post](https://cloudy.so/caramel) of 15 December 2026, and have not
been checked here:

- A 1.1B-parameter text-to-speech model under Apache-2.0. It is English
  only and has two voices, `caramel-2-female` and `caramel-2-male`. It
  supports tones (normal, thinking, happy, excited, serious, shout) and
  pause tags `<p:200>`, `<p:500>` and `<p:900>`. It cannot clone voices.
- It runs on Apple Silicon only, through MLX and Python 3.12 (one file,
  `caramel.py`). Setup needs `uv` and `ffmpeg`. The download is about
  2.4 GB of weights, it needs about 4 GB of disk and it peaks at about
  5.3 GB of memory. It has not been tested on Intel, Linux or Windows.
- It has no HTTP server, only a CLI and a Gradio-style page in `web.py`.
  In Python, `CaramelEngine.generate(text, voice=, style=)` writes a WAV,
  and `CaramelEngine.stream(text, voice)` yields chunks of 48 kHz mono
  audio. The first audio arrives in about 0.2 s on an M3 Pro. One take
  runs at roughly real time. Its word error rate rises on numbers and
  letters (about 10%) and on long replies (about 8.5%).

How to build it, following the Whisper pattern in
[LOCAL-VOICE.md](LOCAL-VOICE.md):

1. **Opt in, and never download on its own.** In Settings → Voice, add
   "Spoken replies: Caramel-2 · on this laptop (Apple Silicon)" next to
   "System voice" and "ElevenLabs". Do not bundle Python. Detect a
   user-installed Caramel-2 checkout, found through
   `HOT_CROSS_BUNS_CARAMEL_DIR` or a path chosen in Settings, and check
   for its `.venv/bin/python` and `weights/`. When something is missing,
   show the setup steps rather than running them. Offer a weights
   download only from a pinned Hugging Face revision with sizes and
   SHA-256 values, as `internal/speech/local_models.go` does. Off Apple
   Silicon, or with less than about 8 GB of memory, report "unsupported";
   do not fail at play time.
2. **A long-running helper, not one process per reply.** Loading the
   model costs seconds and about 5 GB of memory, so a process per reply
   would be too slow. Add `internal/speech/caramel.go`, which starts a
   small Python sidecar that HCB ships (for example
   `scripts/caramel-sidecar.py`) on first use. It loads `CaramelEngine`
   once and reads JSON lines on stdin (`{id, text, voice, tone}`). On
   stdout it writes framed PCM chunks, or it writes them to a 127.0.0.1
   socket with a per-launch token. Use fixed argv and no shell, pass no
   credentials in the environment, and cap text length. Stop the sidecar
   after an idle timeout such as 5 minutes to free the memory, and stop it
   when the server stops. Allow one generation at a time, and make it
   cancellable, because barge-in has to stop the current reply.
3. **Stream to the browser.** Add a same-origin endpoint next to the
   ElevenLabs speak path in `web/server.mjs` that streams PCM or WAV
   chunks. In `voice-playback.mjs`, play those chunks through Web Audio as
   a third backend behind the same `speak` and `stopSpeaking` interface,
   so the turn loop, barge-in, review pause and the popup
   (`voice-popup.mjs`, `voice-realtime.mjs`) stay unchanged. Split the
   text by sentence as the code does now, so the first sentence can play
   while the rest are generated.
4. **Clean the text for speech.** Run `voiceText` first, then spell out
   numbers, dates, times and acronyms, because those are where Caramel-2
   makes the most mistakes. Optionally map a reply's mood to a `tone` and
   paragraph breaks to `<p:500>`. Keep each sentence short.
5. **Fall back without surprises.** If Caramel-2 fails or is not ready,
   say so once and use the system voice, which is local, never ElevenLabs.
   The reply always stays in the chat.
6. **Tests.** Write Go tests for detection, the sidecar protocol, the
   idle stop, cancellation, output limits and the absence of credentials,
   using a fake sidecar script. Write web tests for the new playback
   backend with synthetic PCM, and for barge-in during Caramel playback.
   Add an opt-in native test, gated by `HOT_CROSS_BUNS_NATIVE_CARAMEL_TEST=1`,
   that speaks one sentence and checks the time to first audio. Record
   `third_party/caramel` licence and NOTICE provenance, as for Whisper.
   Add a `docs/LOCAL-VOICE.md` section on what was and was not checked:
   how it sounds, memory use while a coding agent runs, and a real
   microphone with barge-in.

Open questions for the owner: is about 5 GB of memory acceptable alongside
the tests on this machine; should Caramel-2 become the default spoken
voice when it is installed; and are English only and Apple Silicon only
acceptable limits.

## Machine notes

- The memory-guard scripts used on the old laptop lived in a temporary
  folder and are gone. The idea: wait for about 20% free memory, run at
  `nice 19` with `GOMAXPROCS=2`, stop the test if memory pressure rises.
- Needed locally: Go, Node, Codex CLI signed in with ChatGPT
  (`codex login status`), optionally Pi and ACP agents, local Whisper for
  voice.
