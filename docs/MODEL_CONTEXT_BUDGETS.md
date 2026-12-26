# Model-aware context budgets

Noids treats a model's input window separately from the task's aggregate request,
time and usage limits. A context-window selection grants no tool or account
permission. CLI specialists retain their own harnesses and context management.

## Capacity resolution

Native Noids-managed models carry a `ContextPolicy` through usage, budget and
streaming wrappers. It contains the deployment window, an optional input-only
maximum, output reserve, text estimator and metadata source.

Capacity comes from these sources:

1. Exact, documented model identities in `internal/model/context.go`.
2. Optional `context_windows` entries keyed by the existing `provider:model`
   identity in local configuration. A configured value can lower a documented
   ceiling. Unrecognized deployments require their own declared capacity.
An unrecognized cloud/custom deployment outside the Codex sign-in uses a labeled 32,768-token fallback.
This is a conservative fallback policy, **not a verified capacity**. A custom
deployment with a smaller window must declare it. A larger configured number
does not increase the server's allocation. (Managed local models and their
`/api/ps` allocation read were removed on 17 December 2026.)

For example, the existing configuration document can contain:

```json
{
  "context_windows": {
    "my-provider:small-model": 8192
  }
}
```

Entries accept 1,024 through 4,194,304 tokens. This advanced configuration uses
existing model identities; no extra product page or composer toggle is added.
A changed explicit configuration participates in retained-work scope checks.

## Counting and admission

The input allowance subtracts the reserved output and a framing margin from the
window, and honors an input-only provider maximum when documented. Request
counting includes the system prompt, messages, tool schemas and arguments,
provider replay data, attachments and visual inputs. Adapters carry the output
reserve into their native generation parameters.

Supported OpenAI identities use the embedded `o200k_base` vocabulary from
`tiktoken-go/tokenizer` v0.7.0. The dependency supports the repository's Go version
and requires no runtime vocabulary download. This is a text-token estimate with
framing allowances, **not a provider billing count or a claim that every newer
model uses an identical tokenizer**. Other tokenizers use a conservative UTF-8
byte ceiling. An image counts as at most 16,384 tokens where the tokenizer is known. Image/PDF estimates are deliberately conservative and can reject
an input that a provider-specific media counter could admit.

The final guard checks the complete request before calling its transport.
Unsupported images still produce the text-only capability error. An oversized
current task or tool inventory produces a capacity error rather than silently
removing its instructions, changing permissions or claiming it ran.

## Conversation and task preparation

Ordinary conversation allocates recent detail, historical sections, personal
memory and recalled sources from the selected input allowance. The router
accounts for its actual system prompt and serialized request framing, including
selected task state. Derived context can be reduced further to fit that envelope.
Recent text is supplied once. Saved facts stay whole when an entry is omitted;
shortened historical excerpts are labeled. Exclusions, withdrawal screening and
source validity checks remain authoritative. Unprofiled internal test/adaptor
callers retain the earlier bounded compatibility policy.

Before estimating a Work turn, Noids shortens duplicate live filesystem reads
and replaces superseded file text with a small verified change when it can.
The model still sees the path, version hashes, write receipt, and latest full
text. Once a matching readback is present, replay also omits the duplicate
write payload from the prompt. Private revision history keeps the original
tool calls and results. A `context_trimmed` event in the local Work trace gives
the number of entries shortened and the estimated input before and after this
step. The Work manifest includes provider usage for the run, including summary
calls and retries when reported.

Live Work can use bounded `find`, `read_lines`, `read_cell`, and
`read_document` observations. A general `read` of a large file returns an
opening excerpt and the complete file's version hash. `edit`, `edit_cell`,
and `edit_document` apply an exact versioned change and verify its saved
bytes without sending the rest of the file to the worker. The retained file
reference can resolve a later “that file” edit within the same Work
conversation. Live access is checked again before reading or writing.

Task continuations and active tool loops use the same window policy. Compaction
chooses complete interactions instead of a fixed last-12-message tail. It keeps
the current task and latest complete interaction, preserves tool-call/result
pairing, and requests factual summaries in bounded batches. At most eight task
summary batches are attempted per compaction; asynchronous archive maintenance uses
a two-summary-call claim limit outside reply preparation. Calls also consume the existing aggregate budget.

Removed task text is retained in private revision replay archives; it is not
included in subsequent model requests. Actual knowledge-read dependencies
survive compaction so future continuations can recheck corrected or withdrawn
sources. The model-facing summary contains no tool or approval authority.
Canonical user-visible conversation history remains separate and retained.

I/O, per-source excerpt, archive scan and privacy-comparison ceilings remain
bounded. Each cached archive node and the legacy continuity view retain a 12 KiB
storage ceiling; the model-facing aggregate of nodes scales with its token budget. They protect resource use and complete privacy checks; they are not
presented as model context-window sizes. Summaries remain derived, lossy evidence.

## Verified metadata sources

Checked 2026-11-26. Registry entries use exact IDs rather than family-name guesses.

- OpenAI GPT-5.6/Sol, Terra and Luna: 1,050,000-token windows. [Sol](https://developers.openai.com/api/docs/models/gpt-5.6-sol), [Terra](https://developers.openai.com/api/docs/models/gpt-5.6-terra), [Luna](https://developers.openai.com/api/docs/models/gpt-5.6-luna).
- OpenAI GPT-5 mini: 400,000-token window. [Model reference](https://developers.openai.com/api/docs/models/gpt-5-mini).
- OpenAI GPT-6.2 Sol: 1,050,000-token window and 922,000 maximum input. [Model reference](https://developers.openai.com/api/docs/models/gpt-6.2-sol).
- Claude exact identities and their 200K/1M windows: [Anthropic model reference](https://platform.claude.com/docs/en/models/overview).
- Gemini 3.5 Flash: 1,048,576 input tokens; its documented alias now redirects to 3.6 Flash. Noids does not change a user's model selection during this work. [Google model reference](https://aistudio.google.com/docs/models/gemini-3.5-flash).
- Codex CLI route (`codex-cli`): the default `context_window` the signed-in Codex CLI (0.174.0) reports for each listed model, checked 2026-12-27. That is 500,000 tokens for `gpt-6.2-sol`, `gpt-6.1-terra` and `gpt-6.1-sol`, and 272,000 for `gpt-6.3-astra`, `gpt-6.2-astra`, `gpt-6-astra`, `gpt-6-sol`, `gpt-6-luna` and `gpt-5.6-luna`. Their 872,000-token maximum is opt-in and not used. No model it lists reports less, so a Codex model released later uses 272,000 until added. See [RECURRING_FEEDBACK_REPLAY.md](RECURRING_FEEDBACK_REPLAY.md).
- Pi route (`pi`): each model uses the `contextWindow` and `maxTokens` that the installed Pi's catalogue reports. The output reserve is the smaller of 32,768 tokens, one eighth of the window, and the model's maximum output. A model without a reported window uses the 32,768-token fallback. See [ORCHESTRATION.md](ORCHESTRATION.md#use-any-model-pi-is-signed-in-to).
- Embedded encodings and tokenizer API: [upstream tokenizer](https://github.com/tiktoken-go/tokenizer).

## Verification

Tests exercise full-request counting, UTF-8 excerpts, output reserves in provider
payloads, exact model IDs, configured limits,
small/large window behavior, atomic tool interactions, failures without source
mutation, in-run archive/dependency retention, and canonical browser continuity.
Live recall quality is evaluated separately with the synthetic daily-memory
corpus. Passing boundary tests establishes mechanisms, not long-term recall
quality.

## Composer context indicator

A small ring beside the selected model appears during active work or when the
last prepared input uses at least 75% of its input allowance. Hover, focus or
click opens model capacity, reserved output and estimated prepared input. The
ring measures input allowance, with the full model window shown separately.

Native admission publishes numeric metadata after its full-request guard, for
tool-free conversation and each orchestrator tool turn. It excludes background
summary/privacy calls and specialist-owned contexts. The existing session
projection carries updates; the UI makes no inference request to measure usage.
A private `context-meter.json` stores numbers, model identity and whether prior
context was summarized; no prompts, tool contents or credentials are retained.

Model capacity shares the inference resolver, including explicit deployment
limits. Changing models clears the old
percentage until a request for the new model has been prepared. Changed capacity
also invalidates older incompatible measurements. Unknown deployments label
their conservative fallback.

During delegated work, the ring can show the latest active task whose model
matches the selected orchestrator. It labels that scope and does not add the
windows of multiple agents. The estimate describes the last prepared request;
unsent draft text is counted when sent. It is separate from saved memory size
and provider billing usage.

Regression checks cover complete-input accounting, rejected-request exclusion,
private-file safety, model/capacity changes, persistence across reopening, and
hover/click/keyboard interaction. Real-browser verification exercised model
selection and task telemetry at desktop and 390-pixel widths.

The first full indicator check exposed an extended SQLite BUSY code in an
existing asynchronous-summary test poll. Its retry now matches SQLite's primary
BUSY/LOCKED codes, including extended variants; other database errors still fail
the test. The final full check passed after that correction. UI verification also
covered native Escape/Tab focus behavior and truncation of long model labels
while retaining a single composer control row on narrow screens.
