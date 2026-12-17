# Harness verification

The [T3 browser field trials](verification/t3-field-trials-2026-11-29.md)
record realistic task results, fixes and remaining product gaps.
The [everyday reliability checklist](verification/everyday-reliability.md)
tracks the live browser release checks and their verification limits.

`make harness-check` builds the real runtime, runs the harness packages with the
Go race detector, and exercises recovery, steering, restart continuity, review
queues and filesystem access through the browser HTTP gateway. Concurrency is
bounded to avoid making resource exhaustion a prerequisite for the test suite.
`make check` remains the broader repository check.
`GO_TEST_PARALLELISM` and `WEB_TEST_CONCURRENCY` override its default concurrency
of two. Harness race tests run one package at a time with conservative Go memory
defaults, while respecting explicitly supplied `GOGC` and `GOMEMLIMIT`.

For a T3 Code browser session, run `node scripts/harness-browser-fixture.mjs`
after building. Open its printed loopback URL and send the following prompt.

> Run fixture activity. Read the note and summarize it.

This starts an isolated profile and a scripted local HTTP model provider. The
first two worker model requests return HTTP 503; the next request selects the
real file-reading tool and a later request answers. No personal profile or paid
provider is used. Stop the fixture with Ctrl+C to clean up its private files.

Run `node scripts/harness-browser-fixture.mjs --journeys` for the task suite.
It prints the loopback URL and the prompts to paste into the composer. The
fixture provides a two-page PDF, local inventory sources and a small Git project.

| Journey | Surface exercised | Checks |
| --- | --- | --- |
| Understand a PDF | T3 browser and gateway | Extract page two and answer with evidence. |
| Create a DOCX, PDF, XLSX or PPTX | T3 browser and gateway | Open each artifact preview and validate the downloaded bytes. |
| Use two specialists | T3 browser and gateway | Run two scoped reads and combine their results. |
| Stage code changes | T3 browser and gateway | Review a patch, run a verifier and check that the source checkout is unchanged. |
| Correct a scheduling draft mid-run | Gateway | Read the two inputs, steer the running task, check both busy blocks in one calculation and stage only the corrected draft. |
| Verify a proposed slot | Gateway | Route an ordinary availability question and its correction through conversation and Work. Check the computed intervals and the answer on both small and large context profiles. |
| Route across domains | Gateway and opt-in local model trial | Distinguish ordinary replies and clarification from scoped Work for calculations, files, reminders, and availability. |
| Recover a missing companion document | T3 browser and gateway | Check the source and total, inspect the workbook and note, and compare the recovery turn count against first-pass success. |
| Delegate after a blocked direct attempt | T3 browser and gateway | Discover the isolated Code specialist, retain its verified patch and check the original checkout. |
| Recover after active Work crashes | Gateway | Kill the actual backend after a tool result, reconnect and retain the interrupted request. |
| Recover after approved dispatch | Gateway | Kill the backend after an HTTP fixture receives the request, show the uncertain receipt and reject retry. |
| Change memory synthesis mode | T3 browser and gateway | Exercise Automatic, Off and Review first on a retained profile. |

The T3 browser runs above use an isolated scripted provider. Automated gateway
tests exercise the same Go runtime and persistence features through HTTP and
event streams. Browser runs add composer, rendering and preview coverage.
In one 1281 × 800 artifact run, the composer progress panel obscured the file
buttons. The browser button handlers opened both previews and showed the
expected contents. Pointer access in that layout remains unverified.

Before the full-slot check was added, one live T3 browser trial of OpenVINO
Qwen3 1.7B read both scheduling sources and staged a draft, but gave a
40-minute interval for a 20-minute request. A
natural-language correction with exact times repeated the earlier draft and
made no calculator call. An explicit calculator request called the tool but
sent a single timestamp for the proposed interval, so the correct-looking
answer still failed verification. These checks use the tool inputs and
receipts to grade model behavior on unseen requests.

Availability checks take a proposed start and end or elapsed duration, plus
the supplied busy intervals. Times require explicit UTC offsets. Back-to-back
slots use half-open boundaries. The calculation covers the busy intervals
supplied to it. Reading a calendar or checking additional sources requires
the relevant source access.

Before the calendar-specific routing shortcut was removed, an OpenVINO
Qwen3 1.7B gateway rerun passed a back-to-back slot, a
correction that introduced an overlap, and a duration-based check against two
busy blocks. Each took one model request and one full-slot check, with
end-to-end times of 23.3 s, 18.8 s, and 28.1 s. A fourth case omitted the date
and timezone after earlier scheduling turns. HCB asked for both in 343 ms
with zero model requests. Those figures apply to the old shortcut.

Conversation now chooses among a reply, clarification, and scoped Work across
domains. On the structured route, a Work decision can suggest an allowlisted
read-only tool for initial discovery. The hint has no arguments, does not
grant access, and does not determine completion. The plain route uses its
existing text protocol. Work uses the same runner to check availability,
read files, and do other work. When a plain reply mixes a Work marker with
prose, the existing repair budget permits a compact JSON decision. Work still
receives the user's original request. Run the local routing holdout on a
configured local-only profile with
`HOT_CROSS_BUNS_LIVE_ROUTING_HOLDOUT=1 go test ./cmd/hot-cross-buns -run '^TestLiveGeneralRoutingHoldout$' -count=1`.
With `HOT_CROSS_BUNS_HOLDOUT_STRUCTURED=1` the holdout also measures the
structured protocol on the same configured model.

OpenVINO Qwen3 1.7B passed seven of eight plain-route cases, including
requested writing, advice, arithmetic, document lookup, a reminder, and a
phrased slot comparison. It routed a question with missing appointment
details to Work instead of asking first. Three cases used the existing
repair budget. This trial scores the model's routing decisions. The gateway
fixtures exercise actual tools, approval and recovery separately.
Requiring structured output on the same endpoint passed three of eight.
The Qwen3 4B comparison was skipped because available RAM fell below its
5 GB requirement.

## Recovery contract

`start_agent` accepts an optional ordered `fallbacks` array with at most two
configured alternatives. `list_agents` reports each role's host-derived
`fallback_safe` eligibility. The foreground host presents the exact chain for
authorization before enabling it. The supervisor dispatches approved alternatives
without another manager model turn, consumes the existing delegation allowance,
persists each attempt and starts each alternative with a fresh session. The
delegation budget includes retained attempts when restored after interruption.

Automatic fallback is deliberately restricted to host-marked read-only roles,
fresh assignments without a baseline or custom profile, and CLI failures in
configuration, checkout preparation, or sandbox preparation. A previously
established native session, cancellation, exhausted budget, policy denial,
timeout, model-turn failure, or unknown outcome does not trigger replay.
Read/write live filesystem grants are ineligible. The existing manager recovery
assessment handles cases requiring diagnosis or a different assignment.

A successful retry of the same native read or calculation by the same agent
settles that tool failure. An unrelated result or a mutation receipt does not
settle it. When output verification also rejects completion, the manager
receives the verification failure and recovery guidance together in one turn.
A successful first pass needs no extra recovery turn or model call.

Interrupted foreground requests with a running, executed or uncertain action
receipt stay in the queue and cannot be replayed from the original prompt.
Remote acceptance and loss of the reply can still leave the result uncertain.
This recovery contract covers a local process restart and durable state directory.

The browser reconnects to an existing run when its event connection drops.
After a process loss, the host automatically resumes an interrupted Inspect or
Draft request when the native owner verifies a checkpoint. Gateway startup
also reopens previously running background chats within the existing chat and
execution limits. Previously paused requests remain in **Queued messages**.
The host keeps the same Work ID and frozen snapshot, restores completed tool
results and verified staged outputs, and checks the original processing,
permissions, deadline, and budget. Abandoned inference counts against the
original request limit. In-flight tools, uncertain effects, completed live
operations, specialist sessions, plan-bound runs, and visual input require
separate recovery. A second crash during an automatic resume leaves the
conversation available for manual reconnect.

Work traces distinguish elapsed model attempts and tool calls from optional
provider-reported loading, prompt processing, and generation. The trace leaves
unsupported phases absent. Response-header timing and time to first generated
text are separate measurements. Work automatically feeds bounded observations
from current-run traces into subsequent model turns after source read,
reconciliation, or completion failures. Recovery summaries include counts and
reported timings. Raw logs, prompts, paths, tool arguments, and credentials
are excluded from the feedback. Use the same-model pair runner to compare the
default and open agent paths under equal request and time limits.


Chat routing and Work retry temporary provider failures on the same model
within a bounded request count and the original deadline. A turn gets at most three
calls, including any conversational output repair. Explicit one- and two-call
contracts keep those limits. Compatible HTTP endpoints can supply
`Retry-After`. Pinned local inference connections can recover from refusal or
disconnect before response headers. A wait over one minute, a wait that would
consume the deadline, or a failure after visible streamed output ends recovery
for that turn. Authentication errors and confirmed quota exhaustion are
terminal. An inference retry never dispatches a previous tool call again.

Private traces and optional OTLP events record the retry decision, failure
category, available HTTP status, and scheduled delay. Work diagnostics show
that delay separately from model and tool time. Gateway tests cover soft
failures, a dropped connection, permanent rejection, an excessive retry hint,
and exhaustion. They assert retained prompts and tool-free chat retries.

Eight isolated T3 Code browser trials used Qwen3 1.7B with OpenVINO and Qwen2.5
Coder 1.5B with Ollama. The harness recovered from five injected faults. It
kept the prompt for the two-minute retry hint after reload. The CSV trial had
one sum tool execution and returned 30.00 after a failure on the answer turn.
Ollama recovered and answered the arithmetic correctly, but used a word where
the prompt requested a digit. A declined reminder left no scheduled job.

## Evidence and limits

- Gateway fault tests cover two transient failures followed by success, HTTP 401
  termination, three exhausted transient attempts, tool receipt integrity, and
  restart without replaying completed work.
- Responses adapter tests verify bounded retries for transient terminal OpenAI
  stream errors before text is presented, and capture quota and incomplete
  response diagnostics without retaining provider error prose. See the
  [Responses streaming event reference](https://developers.openai.com/api/reference/resources/responses/streaming-events).
- Supervisor tests cover ordered alternatives, shared invocation budgets,
  unsupported or mutating alternatives, continuation rejection, and uncertain
  outcomes. These use scripted specialists, not real vendor CLI billing.
- MCP tests cover resource/prompt-only servers, reserved-name spoofing, invalid
  arguments, malformed results, protocol negotiation and transport failures.
  Streamable HTTP fixtures cover negotiated 2025-03-26 and 2025-06-18 revisions.
  Selected MCP tests and a runtime startup smoke check ran in Linux ARM64
  emulation. The MCP test binary cross-compiles for Windows AMD64 and macOS
  ARM64. Raspberry Pi hardware and native desktop integrations need separate
  runtime coverage.
- Linux sandbox integration tests exercise approved reads/writes, protected
  control masks, original control-file integrity, and live-grant revocation.
- Terminal tests retain final output after process exit. Output draining has a
  deadline for descendants that retain the PTY; incomplete draining is reported
  through the existing truncation flag.
- Context tests verify bounded compaction of oversized older turns and exact
  paging of retained UTF-8 source extractions. Work uses concise instructions
  and deferred tool schemas when the effective budget leaves too little room
  for the full startup prompt and an evidence page. Oversized current inputs
  and evidence that exceeds storage limits still require a narrower scope.
- Memory tests verify exact quotation matching, privacy-mode changes during
  inference, source corrections, and that unsupported drafts go to review.
  Semantic quality still depends on the model. See [background memory
  synthesis](MEMORY-SYNTHESIS.md).

The deterministic `scripts/memory-evolution` audit met 22 of 24 capability
checks. Direct store calls still allowed a previously unseen paraphrase to
restore a forgotten concept and a previously unseen alias to duplicate a
preference. These probes exercise the store without the foreground semantic
classifier.

One loaded full-suite run failed the `combined-verifier-failure` corpus case
because no candidate status was retained. The subsequent full serial run and
five repeated runs of both the depth corpus and the 50-case User Work corpus
passed. The original intermittent failure remains unexplained. Earlier runs
also lost Go and esbuild processes to resource pressure.

The live `qbr-pdf-to-memo` trial using `openai/gpt-5.6` stopped before tool
execution with an OpenAI `insufficient_quota` error. This leaves live model
quality unverified for the tested account. Broad live vendor and server/model
compatibility, distributed crash recovery, and semantic memory accuracy also
need separate runs. Select and budget live tasks using the
[Work evaluation](WORK_EVALUATION.md).
MCP sampling, elicitation, subscriptions and resumable streams remain outside the
implemented subset; they are not implicitly enabled by resource/prompt support.
