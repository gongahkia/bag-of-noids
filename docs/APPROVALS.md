# Approvals

Every review card in the web app offers the same choices:

- **Decline**
- **Allow once**: this exact request only.
- **Always allow**: shown only where a lasting rule is safe. What it covers is
  in the card's details, behind the arrow at its left, and on the button itself
  when you point at it.
- **Never allow**: refused from now on without asking. It is offered for
  anything a rule can name, including kinds that can never be always allowed.

A browser review names the button or field and the page it is on, in the page's
own words.

## The second check

Before a review reaches you, the chat model looks at the step on its own
(`internal/workrun/second_check.go`): what you asked for, the exact step and,
in a browser, the page it is on. If the step is plainly part of what you asked
for, routine and easy to undo, it goes ahead. Otherwise you are asked, and the
card says why. The check also picks the card's noid from the set drawn in
`web/public/card-noids.mjs`; without a pick, the kind of request has its own.
Nothing is fetched from the site being asked about. A check that fails, takes over 20 seconds or answers anything
unexpected also asks you.

It may settle commands, reads from connected services, web research, plugin
tools, MCP calls the server declares read-only, reading a folder, harmless app
settings, and clicking, typing and moving around in a shared browser tab. It
never settles anything else, whatever the model says: sends and other changes
in an account, saved sign-ins, sensitive fields, uploads and downloads,
computer control, writing to a new folder, schedules, memory, and settings that
install, connect, remove or widen something.

It is on by default for chats. Settings → Permissions turns it off and lists
the last steps it allowed (20 are kept). Scheduled runs do not use it.

It lowers how often you are asked; it is not a guarantee. A page can label a
button misleadingly, and the model can misjudge a step, which is why the list
above is fixed in code.

Request details are folded away under the card title. When a review can be
corrected instead, a small "Request a correction instead" link sits under the
choices.

## Talking while something waits

A card or plan that waits for you never blocks the chat. The noid reads each
message and decides what it is about:

- Something else is answered as usual. If it needs tools it runs as its own
  task, so it does not queue behind the card.
- A change ("make it 8:30") withdraws the request and asks again with the new
  version. This works for sends, schedules and settings; for other kinds the
  noid asks you to decline and say what you want.
- "Forget it", or Stop, puts away the request or the plan.
- A plain "yes" is the same as **Allow once**, or **Approve and start** for a
  plan, for the exact version on screen when it was sent. A yes with a change is
  a change, and a yes sent before the card appeared does not count.

### What a typed yes can approve

`ApprovableInWords` in `internal/workrun/approval_rules.go` is a fixed list,
because the model reads the yes and can misread it. It covers reminders and
schedules, folder access for the task, web lookups, reading a connected account,
memory, follow-ups, routines, ordinary settings, and starting a plan that has no
open questions.

These keep their button: sends and other account changes, browser and computer
control, commands, plugin and MCP tools, and settings that install, connect,
remove or widen something. So does a card inside a separate task when you answer
from the main chat, which does not show it; inside that task a yes works.

## What "Always allow" covers

| Review | Rule scope | Store |
| --- | --- | --- |
| Folder access | this folder and access level | `fileaccess` |
| Schedule changes | all schedule management | `scheduleaccess` |
| MCP calls | this server in this project and trusted bundle | `mcpaccess` |
| Extension tools | this tool of this exact extension version | `extensionaccess` |
| Commands | this exact command line | `approvalgrant` |
| Connected-service reads | this connection and read operation | `approvalgrant` |
| Web research | this scope, origin list and search provider | `approvalgrant` |
| App settings changes | this setting and action | `approvalgrant` |
| Sends and account changes | this action, in this service, to this recipient or item | `approvalgrant`, only while the second check agrees |
| Browser steps | clicking, typing and moving around on this site | `approvalgrant`, only while the second check agrees |

On a form, **Allow for this page** covers the page's other fields until it
changes. A rule marked "only while the second check agrees" asks whenever the
check does not agree, is off or cannot answer.

`approvalgrant` keeps its rules in
`<state>/bag-of-noids/approval-grants/grants.json`
(`internal/approvalgrant`, scope rules in `internal/workrun/approval_rules.go`).

## Always asks

There is never an "Always allow" for:

- payments and passwords (the second check is told to ask, and saved sign-ins
  never have a rule);
- uploads, downloads and computer control;
- settings changes that remove, forget, delete, reset, disable or cancel;
- memory saves, which are reviewed because the host could not confirm the
  text is a lasting fact (a standing rule would let injected text from a page
  or email become permanent memory);
- settings that install code, connect accounts, move data or widen access
  (extension and MCP setup, connections, data actions, retention, memory sync,
  usage limits, folders, output actions, schedules, follow-ups, routines).

## Suggestions

Allowing the same rule-eligible request once three times
(`approvalgrant.SuggestAfter`) makes the next card say so and highlight
**Always allow**. Nothing is allowed automatically.

## Allowed list

Settings → Permissions starts with **Allowed**: every rule saved through
`approvalgrant`, each with "Ask again", plus "Ask again for everything in
Allowed". **Never allowed** lists refusals the same way. Folder, schedule and MCP rules keep their own sections on the same
page.

## Known limits

- The phone's remote approval path still handles command reviews only; the web
  app on the phone shows the full card.
- Command rules match the exact argument list, so a changed flag asks again.
