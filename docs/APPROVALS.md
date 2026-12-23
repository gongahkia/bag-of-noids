# Approvals

Every review card in the web app offers the same choices:

- **Decline**
- **Allow once**: this exact request only.
- **Always allow**: shown only where a lasting rule is safe. The card states
  what the rule covers before you choose it.

Request details are folded away under the card title. When a review can be
corrected instead, a small "Request a correction instead" link sits under the
choices.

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

`approvalgrant` keeps its rules in
`<state>/bag-of-noids/approval-grants/grants.json`
(`internal/approvalgrant`, scope rules in `internal/workrun/approval_rules.go`).

## Always asks

There is never an "Always allow" for:

- sends, publishing, payments and any other change to a connected account
  (`action` reviews; `connected_mutate` and `publish` capabilities are already
  marked as requiring fresh approval);
- browser and desktop control;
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
Allowed". Folder, schedule and MCP rules keep their own sections on the same
page.

## Known limits

- The phone's remote approval path still handles command reviews only; the web
  app on the phone shows the full card.
- Command rules match the exact argument list, so a changed flag asks again.
