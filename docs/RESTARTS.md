# Restarts

What happens to a running task when Hot Cross Buns closes, crashes or restarts.

1. Before each model request and each tool call, the runner saves a checkpoint (`internal/agent/checkpoint.go`): the conversation so far, the budget used, the deadline, and the call about to run.
2. Closing the app cancels tasks with the cause `agent.ErrSuspended`. The task's record stays open. Pressing Stop is a different cause and ends the task for good.
3. On the next start, the task continues by itself if its checkpoint, files, accounts, permissions and settings still match. Otherwise it waits in the queue as interrupted.
4. A tool call that was cut off is never run again by the app. The model gets a result saying what is known, and decides:

| Call | What the model is told |
|---|---|
| Reads, sums, drafts in the task's own output | Interrupted, safe to call again |
| File, settings and memory changes | May or may not have taken effect: check first |
| Later calls of the same turn | Did not run |

The to-do list, connected-account reads and the used web allowance come back too. Web access granted for one task does not: the app asks again.

## What does not resume

- Tasks with attached images or files, a reviewed plan, a goal, a schedule, a browser or desktop session, or permission to send.
- Tasks that already changed files, settings or memory, or used a browser, a coding agent, a specialist or an extension.
- Tasks past their original time limit (30 minutes by default).

The rules are in `internal/workrun/resume.go` (`resumeEligible` and `workResumeBoundary.effect`).
