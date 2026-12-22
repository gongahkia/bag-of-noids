# What the assistant looks after, and how you steer it

Notes on how Hot Cross Buns keeps track of what it watches for you and how
you tell it what to raise. Added 17 December 2026.

## "What are you looking after for me?"

The assistant answers from one read of its own state: the inspection topic
`looking_after` of `hot_cross_buns_app_inspect`
(`cmd/hot-cross-buns/work_app_looking_after.go`). It combines every saved
schedule and reminder, this chat's watches and follow-up checks, and what is
waiting on you, and adds how to pause or stop each kind. The assistant lists
each item with that, so stopping something is one more message. Nothing is
read from accounts for this answer.

Test: `TestLookingAfterListsEverythingInOneRead`.

## Calendar clashes

Spotting clashes is judgment, not a fixed check. Whenever the assistant reads
your calendar anyway (a brief, a scheduled check, an answer, a new invite) it
points out events that overlap or leave no time between them, unless your
saved preferences say otherwise. It does not run calendar checks only to hunt
for clashes. This is the built-in Calendar clashes plugin
(`internal/extension/builtin/calendar-clashes`), on in chats and scheduled
checks unless you switch it off in Settings → Plugins. Each clash also waits
as a card in the follow-ups until the earlier event starts.

## Steering by talking

Say what to raise more or less of in plain words: "less about newsletters",
"always tell me about invoices", "stop flagging my gym block". The assistant
saves it (`hot_cross_buns_app_update` setting `steering`, stored in
`steering.json` in the state folder by `internal/steering`), and every
scheduled check and brief reads the saved list. "What have I told you to
mute?" lists them (inspection topic `steering`) with how to undo each; undoing
is one message. Saving needs no review because it only changes what the
assistant chooses to mention. These are your own words; text from mail or
pages never becomes a preference.

## Learning from use

After a task that needed several different tool steps works, and no saved
skill covers that kind of task, the assistant may offer once to remember how
it did it. On yes (or "remember how you did that") it proposes a skill whose
body lists the steps it actually took in that task, the real tools in order
and which inputs become parameters, through `suggest_change`, so you review
it before it is saved. A no is saved as a steering preference and the offer
is not repeated.

## Suggesting routines from repeated requests

When a request looks like one you make regularly, the assistant checks your
chats (`chat_search`) for much the same request on at least three earlier
days. If it finds them and no schedule already does it, it offers once to do
it on a schedule at the days and time you usually ask, and creates the
schedule only if you agree. A no is saved as a steering preference.

Tests: `TestClashWarningsAreAPluginThatCanBeSwitchedOff` (cmd/hot-cross-buns),
`TestWorkGuidanceSavesSteeringAndLearnsFromUse`,
`TestWorkGuidanceSuggestsRoutinesFromRepeatedRequests` (internal/workrun),
`TestSteeringAddListRemove` (internal/steering) and
`TestSteeringIsSavedListedUndoneAndReadByChecks` (cmd/hot-cross-buns).

## Proving whole jobs get done

### Score from real use

The web app records what happens to every follow-up it raises, in
`scorecard.jsonl` in the state folder: raised, acted (asked about it or did
the setup step), corrected ("That's wrong…"), dismissed, or not now
(`followups.mjs`, `record`). Nothing else is recorded: titles and sections,
no message text. "How have you been doing this week?" reads the inspection
topic `scorecard` (`cmd/hot-cross-buns/work_app_scorecard.go`): scheduled
check runs by outcome (completed, unchanged, failed, limited, interrupted),
follow-ups by outcome, items left unanswered for two days (ignored), the
corrected and ignored titles, and "less of this" preferences saved that
week. The assistant is told to answer honestly and count corrections,
failed or limited checks and ignored items as misses.

### Catching misses

A scheduled brief (an attention digest, or a schedule named "brief") is
given what follow-ups raised in the last three days and asked: if you
replied to an email or accepted, moved or declined an event that nothing
raised and that looks like something you would have wanted raised, ask once
at the end, lightly ("I didn't mention X. Should I have?"), about at most
one item and never the same one twice. Your answer is saved as a steering
preference.

### One scripted day for every subscription

`node scripts/scripted-day.mjs [--brains codex-cli,pi,acp] [--out DIR]`
runs three jobs (a brief, a reply draft, "what am I waiting on?") over a
synthetic inbox and calendar (`scripts/scripted-day/day`) through each brain
with an isolated profile and the subscription's existing login, in inspect
mode with external actions forbidden, and prints a table of what each got
right and missed (checks in `scripts/scripted-day/jobs.json`). It spends
subscription usage and runs one brain at a time. Claude Code runs through
ACP (`acp`). `node --test scripts/scripted-day.test.mjs` checks the grading
without calling any brain.

Not yet run on 17 December 2026: the owner asked to keep memory free, so the
first table is still to be produced.

Tests: `TestScorecardCountsWhatHappenedToEachItem` (cmd/hot-cross-buns) and
"what happens to each follow-up is recorded for the scorecard"
(`web/tests/followups.test.mjs`).
