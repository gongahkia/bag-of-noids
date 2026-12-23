# Engineering review: what limits Noids as a product

15 December 2026. A read-only review of the Go runtime, the Node host, the
web app and the browser extension. Nothing was run for it. Each finding
below was checked against the cited code; items marked *inferred* were not.

The question was which engineering gaps or decisions most limit how useful
Bag of Noids is as a daily personal assistant.

## Who can use it at all

**1. No installable app and no update path.** Large.
- Evidence:
  - The only install is a source checkout with Go and Node, then `make run` (`docs/DEVELOPMENT.md`).
  - The login service hard-codes the current Node binary and the checkout's `web/main.mjs` (`web/service.mjs`).
  - `app-host/src/updates.mjs` is Electron updater code that the web host never calls.
  - There is no release workflow in `.github/workflows`, yet `command_update.go` polls GitHub releases.
- Effect:
  - A Node upgrade or an nvm switch can silently break the always-on service.
  - Every pull needs a rebuild.
  - Nobody but the owner can realistically install it.
- Direction: a signed bundle with a pinned Node, or the host folded into Go, plus a release pipeline and in-app updates.

**2. Google needs the person's own Cloud project.** Medium in code, large in policy work.
- Evidence:
  - A bundled OAuth client exists only when the build sets distributor variables (`scripts/google-oauth-build.mjs`, `google_distribution.go`). A normal build falls back to "create your own desktop client" (`work_connections.go`).
  - Calendar is a separate later step.
- Effect: a new user's first "check my email" ends in Google Cloud Console.
- Direction:
  - Ship a verified bundled client.
  - Ask for Gmail and Calendar in one sign-in.
  - *Inferred:* `gmail.readonly` is a restricted scope, so verification includes a security assessment. Unverified clients show a warning, and their refresh tokens expire after 7 days while the client is in Testing.

## Whether it feels fast

**3. The Codex chat model starts a new process for every step.** Medium.
- Evidence:
  - Each model call opens a fresh temporary home and `codex app-server`, then closes it when the call returns (`internal/cliagent/codex_model.go`, `defer closeProcess()`).
  - The full history is re-sent every time.
  - The ACP path already keeps sessions warm.
  - Recorded cost: 9 requests used about 150k tokens and 46 s, with median decisions of 32–45 s (`docs/ASSISTANT-EVALUATION-RESULTS.md`).
- Direction: one warm app-server thread per conversation, evicted after a period idle.

**4. Every change resends the whole state, and the browser rebuilds the whole transcript.** Medium to large.
- Evidence:
  - The Go bridge marshals the full state after each update (`ui_bridge.go`).
  - The Node host sends the full projection to every open tab (`web/server.mjs`).
  - The browser builds its change key with `JSON.stringify` over all messages (`client.mjs`), then rebuilds every message with `replaceChildren`.
  - Message IDs are computed with `messages.indexOf` inside that loop, which is O(n²).
  - *Inferred:* this happens for each streamed chunk.
- Effect:
  - Long chats get janky, and focus inside the transcript is lost on every change.
  - The phone, through Tailscale, re-downloads the transcript several times a second while a reply streams.
- Direction:
  - Throttle broadcasts.
  - Send streaming text as its own event.
  - Cache one node per message ID and patch only what changed.

**5. Too many processes for an 8 GB Mac.** Medium.
- Evidence:
  - What can run at once:
    - the Node host;
    - up to four Go chat workers (`app-host/src/sessions.mjs`);
    - a job supervisor;
    - a Codex child for each step;
    - optionally Ollama.
  - The runtime sets no Go memory limit; only the test target does.
- Direction: set `GOMEMLIMIT` for workers, shrink idle workers sooner, and consider one Go process with a goroutine per chat.

## Whether it can be trusted to keep working

**6. Scheduled work can stop silently.** Small.
- Evidence:
  - The web host starts the job supervisor once with output discarded and never restarts it (`app-host/src/application.mjs`).
  - A separate launchd service with KeepAlive exists for the supervisor, so there are two service models.
  - Nothing wakes the Mac for a job. Missed-run catch-up does exist.
- Effect: the supervisor dies overnight, the morning brief never runs, and chat still looks healthy.
- Direction: restart with backoff, show a heartbeat in the app, have one service, and offer optional wake scheduling.

**7. Crash diagnostics are discarded.** Small.
- Evidence:
  - Go worker stderr is kept only as the last 4,000 characters in memory (`app-host/src/backend.mjs`).
  - The user sees "exited (code)".
  - Supervisor output is dropped entirely.
- Direction: rotating log files per process and a "save diagnostics" bundle built on `internal/telemetry`.

**8. No fallback when the model provider fails.** Medium.
- Evidence:
  - The runner retries the same provider (`internal/agent/transient.go`, `runner.go`).
  - The code states "There is no live-provider fallback" (`work_eval_watch.go`).
- Effect: a rate limit or expired login stops chat and scheduled jobs until the user switches model by hand.
- Direction: a user-ordered fallback list, at least for scheduled work.

**9. The browser pairing is short-lived.** Medium.
- Evidence:
  - The pairing token lives only in memory, in both the extension worker and the server.
  - Pairing ends when any of these happens:
    - the side panel closes (`worker.mjs`, `port.onDisconnect`);
    - the app switches chats;
    - one long-poll fails, for example after sleep or a restart.
- Effect: closing the panel to read a page means a new Allow in chat each time, and sleep silently drops access mid-task.
- Direction: keep the pairing in `chrome.storage.session` with the server re-checking the token, bind it to a conversation rather than the selected chat, and retry with backoff before ending.

**10. A refused event stream is never reopened.** Small.
- Evidence: the client creates one `EventSource`, and its error handler only marks the app offline (`client.mjs`). The server answers a ninth tab with 429. An EventSource closes for good on a non-200 answer.
- Effect: a tab can show "Connecting…" until reloaded.
- Direction: reopen with backoff when closed, send a ping every 20 s, and include a build hash so an updated server prompts a reload.

## How much effort each task costs the person

**11. Approvals ask too often for routine work.** Small to medium.
- Evidence:
  - Schedule, follow-up, routine and memory changes always ask (`internal/workrun/approval_rules.go`).
  - In the browser, each change and each screenshot asks separately (`docs/BROWSER.md`).
  - *Inferred:* filling a four-field form and submitting takes about seven decisions.
- Direction:
  - Allow "Always allow" for reminders that stay in the person's own chat and send nothing out.
  - Review a planned form fill on one site as one decision, keeping single review for submit, download and upload.

**12. Memory recall degrades as it grows.** Medium.
- Evidence:
  - Each memory is a JSON file.
  - Semantic search reads the whole index and refuses above 4,096 documents (`internal/retrieval/index.go`).
  - Without local Ollama embeddings it falls back to word overlap.
- Direction: SQLite (already a dependency) with full-text search and stored vectors, and cloud embeddings when a key exists.

## Engineering quality

**13. Extension tests never run in CI, and the long ones are fragile.** Small to medium.
- Evidence:
  - All 33 Playwright tests skip unless `NOIDS_BROWSER_EVAL_RUNTIME` is set, and CI does not set it.
  - The "Memory skills" journey fits two app starts, two browser profiles and visual checks into one 80 s budget, with fixed 15 s waits. On this Mac it timed out while the draft was in fact correct.
- Direction: a CI job with the runtime at concurrency 1, split long journeys, and scale timeouts by a machine factor.

**14. `client.mjs` is one large file with global state.** Large, can be done in steps.
- Evidence:
  - About 1,600 lines and around 50 top-level mutable variables.
  - The server keeps a hand-written asset allowlist.
  - The UI matches exact English backend sentences, including curly and straight apostrophe variants, to decide what to show.
- Direction:
  - Move the transcript, composer and event store into modules.
  - Have Go send a structured flag instead of matching text.
  - Serve `public/` by directory with an extension allowlist.

**15. Data safety and reach.** Medium.
- Backups are manual, unencrypted and CLI-only (`docs/RECOVERY_USAGE_DATA.md`).
- The phone needs the laptop awake.
- The phone app caches nothing, so a sleeping laptop shows a failed page instead of the last state.

## Strengths to keep

- **Durable writes.** Temp file, fsync, then rename.
- **Recovery after crashes.** Runs resume from checkpoints, and unconfirmed sends are never repeated.
- **Durable jobs.** Versioned definitions, attempt records and a missed-run policy, kept apart from the chat process.
- **Clear approval rules.** Sends, payments and deletions never get "Always allow", and the reasons are written down.
- **Careful browser extension security.** Origin and bearer checks with timing-safe comparison, no cookies, no redirects, loopback-only, no incognito, and takeover on Escape.
- **Idempotent sends.** Request IDs, and a retained pending message for manual retry.

## Suggested order

1. **Cheap reliability:** 6, 7 and 10. A day or two together.
2. **Speed on 8 GB:** 3, 4 and 5.
3. **Daily friction:** 9 and 11.
4. **Reach beyond the owner:** 1 and 2.

## Changes made, 15 December 2026

All local commits; nothing was pushed. For item 13, the full extension suite
stays local (a full Chromium per test would strain CI and an 8 GB machine);
`.github/workflows/extension-smoke.yml` runs three core tests on one Linux
runner, only when browser-sharing code changes.

| # | What changed | Not covered |
| --- | --- | --- |
| 1 | `make update` (fast-forward, rebuild, restart the service); the service prefers a stable Node link that follows upgrades; a tag-only workflow builds macOS arm64 and Linux x64 bundles into a draft release. | Signed and notarized macOS app (needs an Apple Developer ID), Windows and Intel Mac bundles. With nvm there is no stable link, so switching Node needs `make update`. |
| 2 | One Google sign-in can read both Gmail and the calendar (the default); the release workflow takes an optional distributor client from repository secrets. | Google verification of a shared client is Google's process. |
| 3 | A Codex App Server process is kept warm for 90 s between steps (second step 7.9 s → 2.0 s in a live check). | — |
| 4 | State frames are coalesced to at most one per 50 ms, except that a change of chat or chat status goes out at once; message positions use a map instead of `indexOf`; keyboard focus returns to the same message control after a redraw. | Go still sends the whole state, and the transcript is still rebuilt when messages change. Streamed text was already drawn separately, so this mostly matters for long chats and the phone. |
| 5 | Memory limits for the runtime processes; idle chat processes stop after 5 minutes. | — |
| 6 | The app restarts a crashed job supervisor with growing pauses, defers to the login service, and the status line says when scheduled tasks may be late. | — |
| 7 | Chat and scheduler errors go to rotating logs; **Settings → This device → Save diagnostics** saves a masked report. | — |
| 8 | Up to three backup models, used when the chosen provider is unavailable; the activity says when it switched. | — |
| 9 | Closing the side panel stops sharing tabs but keeps the pairing; the pairing survives a restarted extension worker (memory-only session storage); dropped polls are retried before the pairing ends. | The pairing is still bound to the selected chat, and the app still ends one it has not heard from for 30 s. |
| 10 | The page reconnects its event stream with growing pauses, gets the state every 20 s while idle, and offers Reload after an update. | — |
| 11 | A field-fill review offers **Allow for this page**, covering other fills and option choices on that tab until a click, key press, navigation, upload or download, which always ask. | The review overstated one point: schedule and follow-up changes already offered "Always allow scheduling". Routine and memory changes still always ask, on purpose. |
| 12 | Keyword recall uses SQLite full-text search with stemming and ranking; vectors moved to SQLite, and the limit rose from 4,096 to 16,384 memories. | Cloud embeddings when a key exists. |

## Changes made, 16 December 2026

These follow the review: an engineering batch, then the product features
agreed after it. All are local commits; nothing was pushed.

| What changed | Checked by | Not covered |
| --- | --- | --- |
| A paired phone shows the last saved chats, read-only, while the laptop sleeps (`web/public/offline.mjs`, `sw.js`). | `phone-offline.test.mjs` (Chromium) | A real phone on Tailscale. |
| `client.mjs` lost its backend panels, provider setup, source chips and focus keeping to their own modules; every page module needs a server route, which a test now checks. | `panels-page`, `transcript-focus`, `static-routes` tests | The rest of `client.mjs` (about 2,000 lines) is still one module. |
| Typing while a chat's draft loads is kept, and **Add to draft** from Memory waits for a draft that is still loading instead of refusing with "Reopen Memory…". | `rich-composer`; the memory skills extension test now always loads the draft 2.5 s late (it failed about one run in six before) | — |
| The main page asks for changes: a full state on connect, then patches (`web/frame-diff.mjs`, `public/frame-patch.mjs`). On a 30-turn chat, updates fell from about 44 KB to about 2 KB each. | `frame-diff.test.mjs`; `frame-changes-page.test.mjs` compares a patched page with a fresh load | Go still sends Node the full state; only the Node-to-page step is patched. |
| Three core browser-extension tests run in CI (`.github/workflows/extension-smoke.yml`). | — | Runs only when browser-sharing code changes. |
| Phone notifications open the chat, review or update they are about. | `notification-open.test.mjs`, work-journeys | iOS shows no notification buttons. |
| Share into the app from other phone apps (Android). | `phone-capture-page.test.mjs` | iPhone Safari has no web share target. |
| Camera button on touch screens; large or HEIC photos are shrunk to a JPEG under 4 MiB. | `phone-capture-page.test.mjs` (a 14 MB photo) | HEIC decoding depends on the phone's browser (Safari decodes it; Chrome on Android may not). |
| Follow-ups in the main chat replace the planned Today screen. | `followups.test.mjs`, `followups-page.test.mjs` | Items come from the overview. Since the later commit below, a background check finds them within ten minutes even with no page open. |
| A phone page notices a laptop that went quiet (no frame for 45 s) and its own network going offline or online, and reconnects. | `live-events.test.mjs` | — |
| A paired phone can write while the laptop sleeps; messages wait on the phone (IndexedDB) and are sent, once each, when it wakes (`web/public/send-later.mjs`). | `send-later.test.mjs`, `send-later-page.test.mjs` (Chromium, offline simulated) | A real phone over Tailscale; messages wait on that one phone only. |
| New follow-ups are found in the background every ten minutes and one push goes to paired phones per batch; the notification opens the follow-up card. | `followups.test.mjs`, `followups-push.test.mjs`, `followups-page.test.mjs` | Correcting an item from its card is still open. |
| Chat search also finds what was said in each chat's dialogue, the main chat included; a match is checked against the saved chat before it is shown, and opening it starts Find on the words. | `catalog_history_test.go`, `search-chats-page.test.mjs` | Chats from before an upgrade become findable as the background indexer reaches them. |
| **Do this regularly…** on a response asks the assistant to schedule its request, with an exact cron line, through the usual review. | `routine.test.mjs`, `routine-page.test.mjs` | Spotting routines from repeated requests without being asked. |
| An iPhone Shortcut can add text, links or photos to the draft with a per-device share key (shown once, hash-only, revocable, good for nothing else). | `phone-share.test.mjs`, `phone-share-page.test.mjs` | A real Shortcut on an iPhone. |

Full web suite after these commits (16 December 2026, at `100f1cadd`, from a
detached worktree, one file at a time under a memory guard): 88 files, 451
tests, all passing. One test failed on the first pass only because the
worktree had a copied `web/.build`, so the build was skipped and the
extension's own bread bundle (`browser-extension/vendor/bread.js`, git-ignored)
was never made; with that file in place, `browser-extension.test.mjs` passed
34 of 34. A worktree prepared this way needs that file copied too.

## Changes made, 17 December 2026

The 13 items the owner signed off (see
[NEXT-WORK-2026-12-16.md](NEXT-WORK-2026-12-16.md) for the commit of each).
All are local commits; nothing was pushed; no README changed.

**Testing is not finished.** The owner asked to keep memory free for other
work, so the full web suite and the full `cmd/bag-of-noids` Go package
were not run after the last items. The memory guard stopped the full `cmd`
package twice before that. What was run is below; everything else is
written but unrun.

| What changed | Checked by | Not covered |
| --- | --- | --- |
| "Do this regularly…" removed from the response menu. | rendering tests | — |
| Dismiss or correct one follow-up from its card. | `followups.test.mjs`, `followups-page.test.mjs` | — |
| Draft kept in step between laptop and a paired phone (`web/public/draft-merge.mjs`; drafts go only to `?changes=1` streams). | `draft-merge` 5/0, `draft-sync-page` 2/0 (about 150–290 ms), `phone-share-page`, `rich-composer`, `send-later-page`, `main-chat` | A real phone over Tailscale. |
| Local chat and embedding models removed; local Whisper kept; old settings read without rewriting. | targeted `cmd` tests, `workrun`, `workapp`, `config`, `retrieval`, `modelcatalog`; web `static-routes`, `rendering`, `models-server`, `server` | The full `cmd` package. The fixture's prebuilt runtime binary is stale. |
| "What are you looking after for me?" (topic `looking_after`). | targeted `cmd` test | — |
| Calendar clashes judged whenever the calendar is read, in chats and scheduled checks. | `workrun` guidance test | Live calendars. |
| Steering by talking (`internal/steering`) and learning from use. | `steering` package, targeted `cmd` tests | — |
| Routines offered from repeated requests. | `workrun` guidance test | — |
| Gmail and Calendar through the coding subscription (connector kind `subscription`, Codex app-server); the own-Google route retired with a notice; `setup check`. | targeted `cmd` tests (Subscription, ConnectorCheck); `go vet` | Old `cmd` tests of the Google route may now fail. Claude Code has no bridge. Calendar is not connected on the owner's Codex. |
| Signed-in coding subscriptions in Models, with Sign in. | `coding-clis` 2/0 | — |
| Voice without a key; optional ElevenLabs key in the Keychain. | `secrets.test.mjs` (written) | Unrun. |
| Next setup step raised as a follow-up; daily brief offered once setup works. | `setup-checklist` + `followups` 9/0 | — |
| Connectors from the chat: look first (saved, subscription apps, MCP registry), add after review, connector secrets in the Keychain, prove with a real read. | `go vet` | `TestConnectorSecretsLeaveTheFileAndComeBack`, `TestConnectorSourcesLookBeforeBuilding` written, unrun. |
| Scorecard from real use and catching misses in briefs. | `followups` 10/0 (incl. the new scorecard test) | `TestScorecardCountsWhatHappenedToEachItem` written, unrun. |
| One scripted day for every subscription (`scripts/scripted-day.mjs`). | grading test 1/0 | Not run against any brain yet. |
| Voice on a paired phone checked and documented. | — | A real phone. |

To finish: run the web suite one file at a time and the `cmd` package from a
compiled test binary in slices, both under the memory guard, from a
detached worktree with `browser-extension/vendor/bread.js` copied in; fix
the old Google-route tests; then run the scripted day once.

