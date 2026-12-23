# Background memory synthesis

Memory synthesis defaults to **Automatic**. Once the profile has at least
40 eligible saved memories/notes, or 32 KiB of eligible saved text, the existing
local supervisor can run a background pass. It checks once a minute while Noids
is running. This does not create another service or require Claude.

Settings → Memory & privacy offers three modes:

- **Automatic** makes supported summaries and clearly labeled inferred insights
  available as saved notes for future recall. A separate model pass checks each
  claim against its cited saved sources. The host matches the returned quotes
  against the original text. Conflicts and drafts without verified quotations go
  to Suggestions for review.
- **Review first** puts all generated notes in Suggestions. They become active
  only after acceptance through the existing review queue.
- **Off** stops future synthesis and interrupts in-flight inference. Previously
  generated notes and original records are retained. Correct or forget them
  through the normal memory controls.

The chat settings tools can inspect `memory_synthesis` and set
`{mode:off|review|auto, expected_mode}`. These controls are separate from chat
learning and earlier-chat retrieval. Source-chat excerpts are included only when
both of those existing privacy settings are enabled. With either off, synthesis
uses eligible saved records alone.

## Processing and limits

The worker uses the configured default chat model. Cloud models receive the
selected saved text and permitted source-chat excerpts and bill through their
normal provider. Requests use the existing shared usage ledger under
`memory_synthesis`; pausing usage or reaching its limits blocks model calls.

Each pass has a 90-second deadline, at most four batches of up to sixteen saved
sources each, eight model requests including privacy screening and verification, and a 200,000
estimated-token allowance. Requests also honor the selected model's context
window. Larger collections are processed incrementally across passes. A failed
or interrupted pass keeps the same 24-hour cooldown; a crash cannot start a
rapid retry loop. Unchanged batches are not regenerated. The last status and
eligible item counts are shown in Memory & privacy.

Eligible sources are recallable, unexpired memories and unsnoozed original
saved notes, including large notes within the existing 64 KiB note limit.
Batches shrink to fit the selected model’s context and remaining pass budget.
An oversized saved source stays available for a future pass with a larger model
window. Other sources can still be processed. Derived notes, disabled or invalid sources,
and executable skills are not fed back into synthesis. Goal scopes are batched
separately. Up to two known source chats contribute their latest two completed
conversational replies, subject to existing suppression and withdrawal screening.
Live file contents, credential stores, attachments, tool execution and external actions are
not exposed to the synthesis model.

## Publication and provenance

Original records are never overwritten or deleted by this process. Output is
marked as synthesized reference data; inferred insights are explicitly labeled.
Every generated note cites one to eight exact saved source IDs. The host rejects
unknown or duplicate IDs and invalid output before publishing a batch.

Saved source revisions and any included history page/privacy revisions are
pinned as dependencies. Corrections, forgetting, snoozing, new replies,
suppression or withdrawal changes make stale derived context unavailable for
recall. Inputs and relevant settings are checked again after generation and
before publication. Stable suggestion identities retain prior acceptance or
rejection through retries and restarts.

Exact matching establishes source identity and freshness. The separate pass
provides a model judgment about support, which can still be wrong. Users can inspect, correct, snooze
or forget generated notes, or choose Review first for manual acceptance.

## Daily upkeep

Separately from synthesis, the supervisor runs a lossless upkeep pass at most
once a day (`internal/memory/upkeep.go`, `runDueMemoryUpkeep`):

- exact duplicates (same kind, scope, subject and text, ignoring case, spacing
  and trailing punctuation) keep the most recently confirmed or updated copy;
- memories expired for more than 30 days leave the store.

Moved records go byte for byte to `memory-upkeep-archive/` beside the memory
store. Unlike forgetting, upkeep records no withdrawal and blocks no subject.
Memory & privacy shows the last run and archive size; the chat tool
`memory_archive` lists archived memories and restores one on request.
