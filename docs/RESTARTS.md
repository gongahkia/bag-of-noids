# Restarts

What happens to a running task when Hot Cross Buns closes, crashes or restarts.

1. Before each model request and each tool call, the runner saves a checkpoint (`internal/agent/checkpoint.go`): the conversation so far, the budget used, the deadline, and the call about to run.
2. Closing the app cancels tasks with the cause `agent.ErrSuspended`. The task's record stays open. Pressing Stop is a different cause and ends the task for good.
3. On the next start, the task continues by itself if its checkpoint, files, accounts, permissions and settings still match. Otherwise it waits in the queue as interrupted.
4. A tool call that was cut off is never run again by the app. The model gets a result saying what is known, and decides:

| Call | What the model is told |
|---|---|
| Reads, sums, drafts in the task's own output | Interrupted, safe to call again |
| File, settings, memory and extension calls | May or may not have taken effect: check first |
| Sending through a connected account | What the receipt journal proves: not approved yet, gone through, or unknown. Never repeated |
| Browser and desktop actions | May or may not have happened: look at the page or screen before anything else |
| Edits in the private coding checkout | May or may not have been made: check the files or the diff |
| Delegated agents | Finished ones kept their results. An interrupted coding agent can be continued; others start again |
| Later calls of the same turn | Did not run |

Finished changes stay in the conversation, so they are not made again. The to-do list, connected-account reads, sent actions and the used web allowance come back too. Web access granted for one task does not: the app asks again.

**Attached files** are never stored in the checkpoint. It keeps their digest, the app loads them again from the upload folder, and a changed or missing file stops the resume.

**The time limit** counts working time. A task with 20 minutes left when the app closed has 20 minutes left when it opens. After a day the task waits for the person instead of continuing by itself.

**Memory, notes and goal text** may change while the app is closed. The task continues with the current ones. Accounts, permissions, providers and extensions must still match.

## Browser and computer tasks

Shared tabs end with the app, so these tasks wait in the queue instead of continuing by themselves. The person shares the tabs (or allows the computer) again and presses Resume; the fresh review replaces the old one. A task can't gain a kind of access it didn't have. Tab IDs are new, so the model is told to list the tabs again, and the next action needs a fresh look first.

Screenshots are never stored in a checkpoint. A note takes their place, and the model looks again.

## Coding tasks

The app's own coding tools continue in a new checkout that holds everything the old one did, staged or not. If the old checkout is gone, the model is told so once and starts again.

A delegated coding agent (Codex, Claude Code and others) continues its own session in its own checkout, but only when the app can prove the old process has stopped: its process group was recorded and no longer exists (`openSession` in `internal/cliagent/session_store.go`). Two agents in one checkout would overwrite each other. The agent is told to inspect its files before editing.

**Changes accepted for after the reply** are lost in a restart. The model is told which ones and can ask again.

## Scheduled checks

A check that was cut off runs once more from the start when the app opens, up to a day later (`Store.CutOff` in `internal/jobs`). Only checks that read or draft do this. A newer run replaces it, and a check cut off twice is reported instead.

## Closing

Closing takes a few seconds, and the system signals the chat and scheduler processes at the same moment. From the first moment the app starts nothing again (`closing()` in `app-host/src`), or the old copy would hold the chat against the new one. A new copy that still finds a chat held tries again by itself.

## What does not resume

- Tasks with a reviewed plan or a team.
- Tasks in the middle of the model provider's own computer-use tool, whose screen state the provider holds.
- Coding agents whose old process is still running, or was never recorded. On Windows this can't be proved, so they never continue.
- Specialists other than coding agents: they start again.
- Scheduled checks that run code or change something outside the app.

The rules are in `internal/workrun/resume.go` (`resumeEligible` and `workResumeBoundary.effect`).
