# Bag of Noids as a personal agent you message

## Proactive assistant direction · 2 December 2026

Bag of Noids is a proactive personal assistant. Give it one-off work or an
ongoing responsibility in ordinary language. It keeps the relevant context,
continues authorized work in the background, and brings you results, reminders,
and decisions that need your attention. The local browser app is the main home.
Text, browser voice, and the macOS voice popup address the same
assistant. Model selection follows the [orchestration roadmap](ORCHESTRATION.md#provider-direction).

The selected orchestrator handles reasoning-only chat and chooses a worker
model for Work based on complexity and configured availability. The worker
handles filesystem operations, web search, connected tools, and MCP. Noids itself
owns scheduling, permissions, reviews, execution state, and verification.

### Product capabilities

| Capability | What the user should be able to do |
| --- | --- |
| Talk to one assistant | Ask by voice or text, interrupt or redirect work, and continue a task from the main conversation with its existing context. |
| Hand off ongoing responsibilities | Describe an outcome, sources, when to check again, and what deserves a notification. See what Noids saved, pick it up later, or change or end it. |
| Search and synthesize | Search the public web, read source pages, and combine findings with selected files or app data. See where material claims came from and which sources were unavailable. |
| Use a browser | Navigate and inspect approved sites, complete scoped multi-step flows, and hand control back for private sign-in or exact action review. |
| Work across files and connected apps | Read approved sources, reconcile information across them, and produce reviewable drafts, documents, or data outputs. |
| Set reminders and automate routines | Create one-time or recurring reminders and scheduled workflows conversationally. Reuse a reviewed procedure and trigger it by time, a scoped change check, or a supported event. Inspect timing, sources, effects, and the next run. |
| Get useful proactive updates | Receive a reminder when due and an update when there is a material change, a useful result, a blocker, or a decision. Set notification preferences and return from an update to the originating work. |
| Build and correct shared context | Keep decisions, preferences, and unfinished work across sessions. Inspect, correct, or forget what Noids remembers. |
| Stay in control | See what is running, what was done, and why it stopped. Steer or stop a run, pause future checks, revoke access, and review a proposed action before it changes an external system. |

Dots is a reference for ongoing responsibilities, event and time triggers, and
inspectable work. Claude Duet is a reference for conversational handoffs,
proactive briefs, and asking for important decisions. Muse is a reference for
goal follow-through and a permission boundary outside the working agent.
[Dots tasks and memory](https://learn.chatgpt.com/docs/dots/tasks-and-memory) · [Claude Duet](https://claude.com/resources/articles/claude-duet) · [Muse](https://about.fb.com/news/2026/09/introducing-muse-personal-ai-agent/)

Noids' background work requires an online local host and a running supervisor.
Show when a check is due, delayed, or blocked, and apply the saved missed-run
policy when the service returns. [Scheduling and downtime](SCHEDULING_AND_INTRODUCTION.md#returning-after-downtime)

### Permissions for proactive work

For the initial release, Noids can run scoped checks, prepare staged drafts, and
deliver the user's configured reminders and private updates while unattended.
Sending or publishing, submitting a form, uploading information, deleting, or
changing external state requires a fresh foreground review. A review shows the
actual action, account, destination, recipients, and content or effect as
applicable. The host enforces the exact decision at execution.

The host checks source access, task scope, and action approval independently.
An app connection, signed-in browser session, saved routine, or schedule only
supplies its own scope. A proposed external effect follows the same review
boundary through a connector, browser, or delegated CLI. When a route cannot
enforce the boundary, hand the step back to the user. Keep credentials outside
the model and treat instructions found in source material as untrusted data.
[Current scheduled authority](JOBS.md#authority-boundary) · [Browser takeover](BROWSER.md#private-sign-in-and-takeover)

Dots documents per-action review rules, including permission to proceed within
a standing instruction, permission tied to a direct request, a fresh approval,
or user takeover. Those rules operate within separate app access and required
confirmation controls. Use that separation and the activity controls as design
references. Standing authorization for external changes is a later decision.
[Control your dot](https://learn.chatgpt.com/docs/dots/controls) · [Dot permission boundaries and route checks](https://learn.chatgpt.com/docs/enterprise/dots-security)

### Global voice popup

A configurable global shortcut opens a compact local popup over the active app
and starts a voice conversation once voice is set up. Show listening, working,
speaking, and any review needed. Provide an obvious stop control, release the
microphone when the session ends, and open the owning conversation for detailed
work or approvals. Use the existing conversation, speech settings, and host
permission checks. Handy's shortcut and compact recording overlay are the
visual and interaction reference. [Handy](https://github.com/cjpais/Handy#how-it-works) · [Current browser voice](BROWSER-VOICE.md)

### End-to-end acceptance

Qualify the capabilities across different sources and outcomes. Each journey
exercises a part of the same assistant.

- Research a question with open-ended web search and produce a cited comparison
  using a selected local file. Resume it after a correction in a later chat turn.
- Watch a public site for an opening or material change. Verify the meaningful
  result, one quiet check, and a single actionable notification.
- Set a one-time reminder and repeat a routine on a schedule. Verify time zone,
  editing, pausing, due and delayed status, and delivery after a restart.
- Assemble a brief from approved connected sources or a supported event. Prepare
  a draft response, then exercise approved and declined external action paths.
- Navigate a permitted browser flow through private takeover and resume. Verify
  that the same external action remains subject to review through every enabled
  execution route.
- From another app, use the global shortcut, speak a follow-up about existing
  work, receive a spoken response, and see the same turn in Noids. Verify stop and
  microphone release and an action that pauses for review.

## Work routing and inspection · 27 November 2026

Ordinary questions, quick tool-assisted lookups, memory changes and small actions
stay in the main conversation. Substantial research, larger deliverables, ongoing
projects and explicitly independent work receive a task conversation. Clear
follow-ups continue the same completed task; ambiguous references are clarified.
The model chooses intent, while the host validates capacity, the exact target and
captured scope. A task thread and a delegated worker are different concepts.

Inline work uses the main owner's journal, lease, queue and permission controls.
Task continuations retain the original task's access and processing settings.
Restoring the app or retrying a message does not replay interrupted execution.

Task breadcrumbs open the conversation directly. Main chat is available in the
wordmark menu and command palette. The robot popup contains task search, active
work and a collapsed Past tasks section with muted, clickable retained tasks.
The wordmark menu focuses on the assistant and settings. New task threads receive a persisted standard Unicode bakery emoji;
older threads retain the original five-bread assignment. Emojis can repeat.

The terminal icon opens captured worker output and live local app servers.
These are headless CLI logs, not interactive terminal sessions or private model
reasoning. Listener discovery reads bounded process names, PIDs, parent PIDs and
start times for the current OS user. Only descendants of Noids' runtimes or
scheduled workers qualify; unrelated development servers and Noids' own control
surfaces are omitted. Observed process start times retain attribution after a
child is reparented and discard it when its PID is reused. Ownership that was
never observed is not guessed, including daemons detached before discovery.
The frontend checks bounded, credential-free HTTP HEAD requests to loopback
addresses before showing app servers; redirects remain constrained to loopback
by browser policy. Failed or disconnected observations are cleared. App previews
use the existing loopback-only split view. Opening or reloading an app checks
its current Noids ownership and embedding headers with a bounded, credential-free
HEAD request. Redirects and embedding restrictions offer an external-browser
fallback; stopped apps show an actionable message. Security headers are preserved.

Answer footers use a compact Sources pill with source marks, or a Lucide mark
for saved context such as memory. Its source view groups retained web excerpts,
memories and files before collapsed technical diagnostics. Legacy HTML and JSON
captures are presented as readable text; original captures remain inspectable.
Footer descriptors load on visibility without reading source preview bodies;
opening the view loads the retained evidence with its original ownership checks.

## Current web direction · 22 November 2026

The primary interaction should be one persistent conversation with Hot Cross
Buns. Retained chats remain available in the app-name menu for search, naming,
and returning to earlier work, but organizing multiple chats is secondary.
Cold launches now return to the profile's designated main chat, with a Main chat
menu entry for returning after visiting another chat. Its identity exists before
the first message. Existing histories remain separate; starting the app never
sends a recovered draft or retries interrupted work. See [development](DEVELOPMENT.md)
for designation, retention, and deletion behavior.

The continuing context layer now connects recent conversation, durable rolling
summaries, current editable memory, scoped older-history recall, and explicit
unfinished responsibilities. See [conversation continuity](CONVERSATION-CONTINUITY.md).
This establishes context mechanics; longitudinal model quality still requires
evaluation against real use.

Local web development is the primary surface. Keep the interface calm and
minimal, with orchestration, scheduled tasks, and delegated work available on
demand. The global voice popup in the December direction adds a focused local
window to this browser-first experience. Menu-bar/notch access and the desktop
mascot remain outside the browser direction. Earlier desktop-primary and
alligator references below are historical. Work mode and Plan first selectors
also remain excluded.

Research and implementation constraint: 22 October 2026.

The [current competitive gap audit](COMPETITIVE_GAP_AUDIT_2026-10-22.md) checks
this direction against the implemented desktop application and seven competitor
references, with priorities and acceptance scenarios for the remaining work.

Bag of Noids' intended audience wants an ongoing relationship with a useful personal
agent. Messaging is the main product surface. Goals, files, connections and
activity explain or support that conversation. This refines the
[personal agent direction](PERSONAL_AGENT_DIRECTION.md) and retains the
[desktop-primary decision](DESKTOP-PRIMARY.md).

## References and what they establish

These are observations from first-party documentation, not a hands-on review of
every installed app. Desktop availability, cloud execution and messaging-channel
support are separate claims. Product recommendations below are our synthesis.

| Reference | Documented behavior | Application to Bag of Noids |
| --- | --- | --- |
| [Dots](https://learn.chatgpt.com/docs/dots) | A continuing personal agent; users can keep talking while tasks run and receive results or requests for decisions. Activity is inspectable separately. | Keep a familiar conversation easy to return to; show background results and requests with enough context to respond. |
| [Muse](https://ai.meta.com/muse/), [announcement](https://about.fb.com/news/2026/09/introducing-muse-personal-ai-agent/) and [design essay](https://introducing.muse.ai/) | A continuing main chat, optional side chats, bounded message bubbles and inspectable activity/goals. Hosted work can continue separately from the conversation. | Favor a familiar messaging contact, readable thought boundaries and secondary details. Bag of Noids must explain its local availability accurately. |
| [Poke](https://poke.com/docs) | Email, calendar, reminders and search requested through existing messaging apps. | Minimize setup before the first useful exchange; introduce connections when a request needs them. |
| [Lindy](https://www.lindy.ai/product) | Conversational requests, editable memory, routines, drafts and follow-up nudges across communication channels. | Let users correct preferences and revisit commitments; make approval and follow-through legible in conversation. |
| [T3 Code threads](https://github.com/pingdotgg/t3code/blob/main/docs/user/thread-sidebar.md) | Separate threads, reversible archive/snooze actions, retained drafts and stable sidebar scroll positions. | Borrow predictable conversation navigation and reversible organization. Repository/worktree controls are relevant to coding tasks only. |
| [OpenHands Agent Canvas](https://github.com/OpenHands/docs/blob/main/openhands/usage/agent-canvas/overview.mdx) | Conversations with inspectable files, tools and execution environments; native desktop is documented as a preview. | Clearly distinguish where work runs and let users inspect its evidence. Environment management belongs in secondary details. |

Poke and Lindy are useful additional references for the interaction model even
though their messaging surfaces are not equivalent to a standalone Electron app.

## Product rules

1. **Make talking the obvious action.** A fresh user should see a composer and
   enough guidance to begin. Returning users should easily resume a familiar
   conversation. Choosing a repository is unnecessary for everyday assistance.
2. **Keep continuity visible.** A result should say what request it belongs to,
   what changed and what needs the user's attention. Changing screens must
   preserve unsent messages and reading position.
3. **Use progressive disclosure.** Files and concrete requests belong beside the
   conversation; logs, token accounting, environment configuration and technical
   provenance are available on demand. Keep the details rail closed by default.
4. **Ask naturally and precisely.** Connection requests and approvals explain the
   actual next action. A conversational presentation retains the existing
   authority, recipient, scope and approval checks.
5. **Make the agent approachable.** Use the alligator identity, readable prose,
   considerate empty states and restrained motion. Personality must not invent
   progress, memory, availability or human-like feelings.
6. **Respect attention.** Return for useful results, genuine blockers and
   decisions. Read/unread, dismiss and notification controls need durable state
   before the UI promises them. Avoid decorative dashboard counters.
7. **Keep the local promise honest.** Foreground work stops when Bag of Noids closes;
   configured background checks require an online host and running supervisor.
   Do not imply cloud availability, phone access or device synchronization.

## Earlier web priorities · November 2026

The current implementation already has recent conversations, saved drafts,
ongoing goals, an Inbox, reviewed actions, follow-up checks and compact work
details. This list identifies what to connect or validate, rather than claiming
those underlying capabilities are missing.

| Priority | Experience | Existing foundation | Work needed before promising it |
| --- | --- | --- | --- |
| 1 | Return to my conversation with Bag of Noids | Durable conversations, recent list, drafts | Decide and test resume-on-launch behavior and privacy expectations; do not silently send recovered text. |
| 1 | See what Bag of Noids needs from me, reply in place | Inbox, approval records, goal-linked work | Link each result/request to its originating conversation; retain read and resolved state, avoid duplicate delivery. |
| 1 | Give Bag of Noids a continuing responsibility in plain language | Goals, plan suggestions, bounded follow-up checks | Review scope, timing and source access conversationally; confirm what was actually saved and when checks can run. |
| 2 | “What do you remember about this?” and “Forget that” | Saved knowledge and retrieval provenance | A clear review/correction flow with explicit scope and truthful deletion semantics. |
| 2 | Share a file or screenshot as naturally as a message | Selected sources and verified output metadata | Attachment intake, permissions, previews and supported-format feedback; clipboard/drag-and-drop must use host-owned file access. |
| 2 | Preview a draft and ask for a revision in the same exchange | Retained artifacts and verified delivery states | Connect artifact preview/revision to the right conversation and preserve the draft-versus-delivered distinction. |
| 3 | Talk or send voice notes | Text conversation and guidance queue | Capture permissions, transcription, cancellation and cost behavior; no inert microphone button. |
| 3 | Reach the same agent from my phone | Durable local state | Authentication, transport, device access and availability design. A desktop wrapper alone does not provide this. |

Success measures: first useful exchange without help, successful return to an
ongoing responsibility, time to answer a request for input, corrected facts,
missed/irrelevant follow-ups, and user-reported comfort. Test with at least three
new users before expanding navigation or adopting competitors' full feature sets.

## Effect of the October 2026 research

- Keep update controls quiet and discoverable in an application dialog/menu.
  Check and download only when requested; install only after review and when
  active work and unsaved forms are protected.
- Keep the desktop host and shared application model independent of obsolete
  terminal product names. Preserve saved profiles and application behavior.
- Refresh current setup/evaluation instructions after CLI retirement; distinguish
  historical audit records from executable developer instructions.
- This research does not change the agent loop, merge independent conversations,
  enable messaging services, add voice, or claim new background availability.
  Those experiences need their own implementation and acceptance checks.

### Task topic titles

New task and plan routes include a concise topic title (usually 3–8 words, at
most 80 characters), generated by the existing tool-free routing call. The host
publishes it with the child conversation before starting work, so pending
approvals, the robot popup, breadcrumbs, the inner heading and task search share
one canonical label. First results and continuations retain it; user renames take
precedence. Older retained decisions without a title remain readable.

Titles also label current tasks and retained results supplied to conversational
routing. Catalog search can match the title. Evidence retrieval still searches
original requests and answers; a generated title is neither evidence nor an
instruction, permission, replacement objective or claim that work completed.
