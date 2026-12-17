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
for clashes. The guidance is `workrun.ClashGuidance`, in every Work run and
every scheduled check.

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

Tests: `TestWorkGuidanceRaisesCalendarClashes`,
`TestWorkGuidanceSavesSteeringAndLearnsFromUse`,
`TestWorkGuidanceSuggestsRoutinesFromRepeatedRequests` (internal/workrun),
`TestSteeringAddListRemove` (internal/steering) and
`TestSteeringIsSavedListedUndoneAndReadByChecks` (cmd/hot-cross-buns).
