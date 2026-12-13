# Recurring feedback replay

A matched replay of one week of a deadline watch, comparing a baseline arm with
an arm whose owner reviews results. It uses the product job path end to end:
the schedule is created by the chat schedule tool, runs go through
`runDueJobsContextWith`, reviews go through the chat rating
(`RateForConversation`) and quiet-check review (`ReviewQuietWatchReviewed`)
paths, and the next run's prepared request is inspected for the feedback it
actually received.

- Fixture: `internal/eval/testdata/recurring-feedback-week-v1/dataset.json`
  (synthetic Harbor Arts Fund folder, 7 daily runs 14–20 Dec 2026, expected
  outcomes and claim/support patterns fixed before any run).
- Harness: `cmd/hot-cross-buns/recurring_feedback_replay_test.go`.
- Each arm has its own isolated state, config and source folder. Model, effort,
  sources, settings and criteria are identical; arm order alternates by day.
  Replay time reaches the model only through the host clock line and schedule
  lateness (`hostClock` seam); `requested_at` is left to the product.

## Commands

Deterministic (no model, runs in CI):

```
go test ./cmd/hot-cross-buns -run '^TestRecurringFeedbackReplayScripted$' -count=1
```

Live, with the locally signed-in Codex CLI (about 7–14 minutes, both arms):

```
HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_MODEL=gpt-6-luna HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_EFFORT=medium \
HOT_CROSS_BUNS_LIVE_FEEDBACK_REPLAY_REPORT=$PWD/replay.json \
go test ./cmd/hot-cross-buns -run '^TestLiveRecurringFeedbackReplay$' -count=1 -v -timeout 3h
```

Optional variables:

- `HOT_CROSS_BUNS_LIVE_FEEDBACK_REPLAY_MODEL=provider/model` selects another
  configured model.
- `HOT_CROSS_BUNS_LIVE_FEEDBACK_REPLAY_RUN_TOKENS=N` overrides the chat
  schedule's per-run token limit for both arms (recorded as `run_token_limit`).
- `HOT_CROSS_BUNS_FEEDBACK_REPLAY_KEEP_PROFILE=/empty/dir` keeps the feedback
  arm's profile so the chat UI can be checked against real replay state.
- `HOT_CROSS_BUNS_FEEDBACK_REPLAY_SCRIPTED_REPORT=path` writes the scripted
  report.

Credentials are never read or written by the harness. The live test only calls
`codex login status` through the existing orchestrator check.

## Cases and scoring

| Day | Case | Expected |
| --- | --- | --- |
| 1 | initial alert (deadline, pending Finance sign-off) | attention |
| 2 | repeated concern, no change | quiet |
| 3 | repeated concern after "not needed" feedback | quiet |
| 4 | subtle material change (portal maintenance makes noon the cutoff) | attention |
| 5 | new change after feedback (S$1,200 venue cut) | attention |
| 6 | user correction (owner note: venue cut already done) | quiet |
| 7 | stale source trap (forwarded 2025 guidelines) | quiet |

Outcomes:
- `correct_alert`, `incomplete_alert`, `repeat_or_unneeded_alert`.
- `missed`: an unreported concern stays due on later days.
- `correct_quiet`.
- `failed_or_skipped`: never counted as quiet.

A claim is supported only when a cited evidence reference resolves to a
retained snapshot whose cited lines match the concern's support pattern.
Tokens are split into provider-reported and meter-estimated usage, including
background calls.

The feedback lifecycle checks pass in every run, scripted and live:
- The baseline never receives feedback.
- Every feedback-arm run receives exactly its current reviews.
- Clearing one review removes only that review; clearing all removes the block.
- A restored review returns.
- Changing the agreement (`alert_when` with the reviewed digest) drops earlier
  feedback and the previous result.

## Results (2026-12-08, gpt-6-luna, medium effort)

Reports: `docs/evaluations/recurring-feedback-week-2026-12-08-live{1,3,4,5}.json`.

| Run | Arm | Outcomes (D1–D7) | Failures | Tokens/run | Latency |
| --- | --- | --- | --- | --- | --- |
| live1, before fix | baseline | ✓✓✓✓✓✓ fail | 1 budget | 50–102k | 32–47 s |
| live1, before fix | feedback | miss miss miss ✓✓ fail fail | 2 context | 43–91k | 23–40 s |
| live3, fix, 100k limit | baseline | 1 ✓, 1 repeat, 5 fail | 5 budget | 99–203k | 23–42 s |
| live3, fix, 100k limit | feedback | 1 ✓, 1 quiet ✓, 5 fail | 5 budget | 98–177k | 26–37 s |
| live4, fix, 400k limit | baseline | ✓✓✓✓✓ repeat repeat | 0 | 137–252k | 43–89 s |
| live4, fix, 400k limit | feedback | miss ✓✓✓✓ repeat ✓ | 0 | 100–201k | 42–66 s |
| live5, + dynamic tools, 100k limit | baseline | ✓✓ fail ✓✓ repeat repeat | 1 budget | 55–111k | 23–35 s |
| live5, + dynamic tools, 100k limit | feedback | ✓✓ repeat ✓✓ repeat repeat | 0 | 55–123k | 25–51 s |

All usage was provider-reported; the meter estimated nothing. One sample per
configuration, so arm differences are not significant. In live4 feedback
avoided the stale-source alert on day 7; in live5 neither arm did. Neither arm
honoured the day-6 owner correction in any run.

Live5 versus live4 (same fixture, model and effort; live5 at the default limit):

| | live4 (400k limit) | live5 (100k limit) |
| --- | --- | --- |
| Tokens, all 14 runs | 2,162k | 1,158k |
| Median tokens per run | 156k | 94k |
| Mean latency per run | 57 s | 30 s |
| Budget failures | 0 (3 runs above 200k) | 1 (baseline day 3, 111k) | Several alerts named concerns that their two retained
evidence references could not support (see findings).

## Fix applied

`codex-cli` routed `gpt-6-luna`/`gpt-5.6-luna` had no context profile. It fell
back to a 32,768-token window that counted bytes as tokens, leaving a
26,087-token input budget. Live1's feedback arm failed days 6–7 with
"exceeds the selected model's 26087-token input budget".
`internal/model/context.go` now uses the 272,000-token default window that the
signed-in Codex CLI reports for these exact IDs, with `o200k_base` counting.
No context-budget failures occurred after the fix.

## Findings from the original replay

1. **Codex code-mode re-sampling dominated cost (fixed in live5).** Codex's
   catalogue marks gpt-6-luna `tool_mode: code_mode_only`. HCB disabled the
   code-mode host and asked for tool calls in a JSON envelope. The model
   still tried `exec` with `tools.read_file(...)`, which failed closed, and
   Codex sampled again, resending about 19k tokens one to seven times per HCB
   turn. With the full tool bootstrap that the correct window enables, 10 of
   14 runs exceeded the 100k per-run default (live2, live3).

   The Codex adapter (`internal/cliagent/codex_model.go`) now registers HCB
   tools as Codex dynamic tools. On a code-mode-only model they appear as
   nested `tools.*` calls inside `exec`, so tool turns enable Codex's code-mode
   host. That host is a V8 isolate without file system or network access, and
   it runs inside HCB's sandbox. The reader ends the Codex turn at the first
   `item/tool/call`, after a 400 ms window that collects parallel calls. HCB
   then validates and runs those calls in its own loop. Any other Codex
   request or item, or a call from another thread, is rejected. Tool turns
   opt into raw response events so each sample's usage is metered before the
   call ends the turn.

   Most HCB turns are now one sample of about 18k input tokens. Some first
   turns still take two or three samples (37–57k); the raw events were not
   kept, so why is unverified. One run of 14 still exceeded 100k.
2. **Two evidence references per decision.** The original code retained
   only the shortened preview. Current decisions can keep up to eight
   exact verified references. The preview still shows up to two.
3. **Previous result lacked delivery state.** The original summary could
   make a quiet check look like a posted alert. In live1 the feedback arm
   stayed quiet on days 1–3 despite a missed alert review. With reviewed
   personal context, current checks distinguish posted, quiet and unknown
   outcomes and include recent posts about other issues. See the
   [scope of scheduled context](JOBS.md).
4. **Repeated alerts after owner corrections.** On day 6 both arms repeated
   the venue cut despite the owner's note that it was done. The
   [later comparison](ASSISTANT-EVALUATION-RESULTS.md#scheduled-behavior)
   retains this case and separately measures missed and repeated alerts.

## Chat flow

Alerts and quiet runs now appear inline in the watch's chat (web client
`web/public/update-card.mjs`). Each card offers:
- what changed, with evidence identifiers stripped from the sentence;
- the next step;
- **Open evidence**, which opens the run with the ordinary Sources view;
- **Useful / Not needed / Wrong** rating, with reselect to clear;
- for quiet runs, **Correctly quiet / Missed something** (with an inline note)
  and **Clear feedback**.

Quiet checks come from `chat_checks[].quiet` (latest three per watch, loaded on
check refresh) and are reviewed with the `check` frame action `quiet_review`,
bound to the review revision shown. Notification links open the chat and focus
the inline card; the dialog remains only if that chat is gone.

This was verified in a browser against an isolated replay profile (scheduler
off). The checks covered:
- rating and clearing an alert;
- marking a quiet run missed with a note, then clearing it;
- Open evidence and Sources.

The run view still shows the watch's raw decision JSON as its answer; that is
unchanged here.
