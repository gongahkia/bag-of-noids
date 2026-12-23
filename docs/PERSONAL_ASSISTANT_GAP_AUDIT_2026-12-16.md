# Personal-assistant gap audit — 16 December 2026

How Bag of Noids (Noids) compares with the personal assistants people can use
today, and which gaps matter most. This follows the
[24 November gaps register](PERSONAL_ASSISTANT_GAPS_2026-11-24.md) and the
work since then (including the six recommendations finished today, see
[NEXT-WORK-2026-12-16.md](NEXT-WORK-2026-12-16.md)).

**Sources and limits.** Competitor facts come from web searches on
16 December 2026, mostly launch coverage, help pages and third-party reviews,
not hands-on use. Some details (plan access, regions, exact scope) disagree
between sources and may change; none of it measures how reliable those
products are. Noids facts come from this repository and its docs. No accounts,
settings or schedules were changed for this audit.

## What the others offer now

| Product | Where it runs | Reach | Proactive behaviour | Doing things |
| --- | --- | --- | --- | --- |
| **ChatGPT dots** (OpenAI; launched 29 Sep, Plus from 2 Dec) | Its own cloud PC and browser, always on | ChatGPT apps on every platform | Reminders and recurring tasks; works on several tasks in parallel | Shares and forms its own memory, including from connected apps; you choose what it may do alone and review the rest |
| **Claude Duet** (Anthropic; research preview, US Pro/Max) | Cloud; keeps working after the app closes | Claude apps | Morning brief from Gmail and Calendar; checks every few hours and messages only when a decision is needed; chases quiet threads | Drafts replies, spots calendar conflicts and proposes times, uses a cloud browser; sends only with approval |
| **Gemini agent** (Google; launched 14 Dec, free, US/CA/AU/KR) | Cloud; web tasks in an isolated VM | Web, Android, iOS, macOS, Windows; Gemini Live runs tasks in the background and notifies when done | Daily briefing of priorities, clashes and inbox updates; urgent alerts later; "stays quiet unless worth the nudge"; mute topics by saying so | Drafts mail, fixes calendar conflicts, shopping and errands; asks before sending or changing shared things |
| **Muse** (Meta; launched 8 Sep) | Persistent cloud Linux VM with a browser you can step into; Chrome side panel in your logged-in tabs | Meta apps, Chrome | Messages you unprompted with a high bar; "more, less or zero" by telling it | Searches, fills forms, books and buys |
| **Grok Bot** (xAI) | Cloud, 24/7 | iOS app for messages and approvals; Slack bots; its own email address | Routines on a schedule or on events (Slack, GitHub, Linear, email, webhooks); pauses and says so when a routine reads nothing | Skills saved from a task you already did; many connected apps; email held as a draft until you send |
| **OpenClaw** and similar (open source, self-hosted) | Your own machine; can use local models | WhatsApp, Telegram, Signal, iMessage, Slack, Discord from one hub | Depends on setup | Depends on setup |

## What Noids has that matters

- Runs on your own laptop with your files, apps and browser, and can use a
  local model. Editable, source-linked memory; indexed history of every chat,
  now searchable by what was said.
- Careful review of every action, exact account and folder grants, budgets,
  and recovery after restarts. Event-triggered and scheduled tasks, goals with
  watches, and follow-ups raised in the main chat with one push per batch.
- Many connectors in code: Gmail (send, attachments), Google Calendar
  (optional), GitHub, GitLab, Slack, Microsoft 365, Notion, Linear, Todoist,
  Dropbox and more. Document editing (DOCX, XLSX, PPTX, PDF). Delegation to
  coding CLIs (Codex, Claude Code and others).
- A phone web app over Tailscale with notifications, offline reading, writing
  while the laptop sleeps, Android sharing and an iPhone Shortcut. Voice
  dictation and live conversation (live mode needs an ElevenLabs key).

## The biggest gaps, in order

### 1. It stops when the laptop sleeps

Every product above runs on an always-on computer of its own (a cloud PC or
VM, or a self-hosted server). Noids runs on the laptop: when the lid closes,
schedules, watches, follow-ups and replies stop, and a phone can only queue
messages for later. The separate `companion/` server is older and
experimental. This is the gap that most limits "it handles things for me".
**Direction:** an always-on host that keeps schedules, watches and the phone
connection alive (a small home server, a Mac mini, or a hosted runner), with
the laptop as the place for local files and apps, and a clear rule for which
work needs the laptop awake.

#### Can it be always on and stay local?

The owner requires Noids to stay local, so this looks at how self-hosted
agents do it rather than at cloud hosting.

**How the self-hosted agents do it.** Hermes Agent (Nous Research) and
OpenClaw both run a long-lived "gateway" process as a user service
(`hermes gateway install`; on macOS OpenClaw writes the LaunchAgent
`ai.openclaw.gateway`). The gateway holds the messaging channels and runs the
scheduler (Hermes checks for due jobs every 60 seconds and skips them, with a
logged reason, while the gateway is down). For always-on, their guides put
the gateway on a machine that never sleeps: usually a Mac mini, otherwise a
home server or a rented server. That machine has sleep turned off, automatic
login so the LaunchAgent starts after a reboot, restart after power loss, and
often a watchdog. A laptop can then pair as a "node" that lends its own tools
while it is awake. Both guides call a laptop a poor always-on host. Hermes
also sells a hosted option, which would not meet the local requirement.

**What a Mac laptop alone can do.** Not enough to match them.
- With the lid open and on power, it can be kept awake (the same thing
  `caffeinate` does). Noids does not do this today, so even a plugged-in laptop
  can fall asleep in the middle of a due job.
- With the lid closed, it sleeps unless sleep is turned off system-wide
  (`pmset disablesleep`, which drains the battery and is easy to forget) or
  an external display and power are attached.
- Scheduled wakes (`pmset repeat`/`schedule`) are not dependable with the
  lid closed: reports describe a "dark wake" of about 16 seconds and jobs
  that wait until the lid opens. Apple documents neither case for
  third-party jobs.
- Noids already catches up on missed schedules when it wakes; it just can't
  run them on time while asleep.

**What would match them and stay local.** A computer the person owns
that stays on (a Mac mini, an old Mac, or a small Linux box) as Noids' home
base, holding schedules, watches, memory, the main chat and the phone
connection. The laptop pairs with it and lends its files, apps and browser
while awake. Nothing leaves the person's own machines except what the
connected accounts already send. Noids today can only run a *separate*
installation there (BACKGROUND-SERVICE.md). The missing work is:
- making the two act as one assistant: one main chat, memory and schedule
  list, and one place that owns each task;
- sending work that needs the laptop's files or apps to the laptop when it
  wakes, and saying so plainly when it is asleep;
- simple setup on the home machine: a service, automatic login guidance,
  restart after power loss, and a health check.

With a local model, the home machine also has to run the model, which needs
far more memory than a gateway that calls a cloud model.

**Messaging channels and the local rule.** Telegram bots can poll without
a public address, but every message goes through Telegram's servers, and
bot chats are not end-to-end encrypted. iMessage handled on the home Mac,
or Signal, keep end-to-end encryption. The current phone web app over
Tailscale already keeps traffic between the person's own devices.

**Owner's decision (16 December 2026):** ideally the person should not have
to keep their laptop on, but if that is a limit of the technology while
staying local, it is acceptable for now. The home-machine work and the
steps below are left off the to-do list.

**Smaller steps that help on the laptop alone:**
- keep the Mac awake while a task or due job is running on power, with a
  setting to turn it off;
- tell the phone when the laptop is asleep and when it will next check;
- run what was missed as soon as it wakes (already done), and say so.

### 2. No ready-made daily brief across mail and calendar

Duet and Gemini lead with a morning brief from inbox and calendar, then only
nudge when something needs a decision; both chase quiet threads and catch
calendar clashes. Noids has the parts (Gmail, Calendar, scheduled checks,
quiet/attention decisions, follow-ups) but nothing a person turns on in one
step, and the November snapshot had no accounts connected and no schedules.
Calendar support is optional and has not been checked against a real
account. **Direction:** one guided "morning brief" responsibility: connect
Gmail and Calendar, pick a time, get the brief in the main chat and on the
phone, with thread-chasing and clash detection, tuned by talking ("less about
newsletters").

### 3. Hard to reach away from the desk

Others are in native apps on every platform, or in WhatsApp, Telegram and
iMessage. Noids' phone access needs Tailscale set up on both devices and a
pairing code; there is no native app and no messaging channel. (The phone
web app itself works on iPhone, including the camera and photo picker. Only
sharing *from another app* needs more: iPhone Safari cannot receive shares
into a web app (checked 16 December 2026), so that one feature uses an
optional Shortcut. The owner does not count this as a real limitation and
keeps the Shortcut.) **Direction:** keep the web app, and add one
messaging channel (for example Telegram or iMessage) that reaches the same
main chat with the same approvals, before considering native apps. The live
draft sync already on the to-do list belongs here too.

### 4. Errands on the web are not its strength

*Update, 17 December 2026:* the owner has decided to drop local models, so
the narrow local-model browser access below stops mattering. What remains is
proving an errand with the subscription brains. (Local models could already
use the browser, through text snapshots of one shared tab on approved sites,
approving every step; this was never tried with a real local model.)


Muse, Gemini and dots do forms, bookings and purchases in a browser the
person can watch and take over, pausing at sensitive steps. Noids has the
browser extension, a controlled browser and macOS app control, but the local
model's browser and desktop access is deliberately narrow (G1 in November),
and no booking or purchase flow is proven end to end. **Direction:** prove
one errand (for example a restaurant booking or a form) with take-over and a
pause before anything is submitted or paid; payment stays with the person.

### 5. Setup takes an engineer

Competitors connect accounts with one sign-in. Noids can need a Google OAuth
client, Tailscale commands, environment variables for live voice, and
choices across Models, Connections and Settings. Many connectors exist in
code, but few are likely set up in practice. **Direction:** a first-run path
that ends with one useful responsibility working (the brief in gap 2), and
health checks that say plainly what is not connected.

#### Proposed fixes for each setup step (17 December 2026)

The owner agreed this gap should be fixed and asked for a solution to each
pain point, not only the problem.

**Google (Gmail and Calendar): borrow the subscription's own connectors.**
The hard part is that a shared Noids sign-in for everyone needs Google's
restricted-scope review for Gmail reading (about six weeks; the extra paid
security assessment applies only if mail reaches Noids' own servers, which it
would not). Until then each person needs their own Cloud project. Better
routes, in order:
1. *Use the plugged-in subscription's Google access.* Codex can install
   ChatGPT's first-party Gmail, Google Calendar and Contacts plugins
   (`/plugins`; several accounts each since August 2026), and Claude Code
   picks up claude.ai's Gmail and Calendar connectors automatically when
   signed in with a claude.ai account. The person signs in to Google once,
   inside a product they already use, and needs no Cloud project. This fits
   the new direction exactly. Noids would detect these tools in the brain's
   session, use them for the brief and follow-ups, and keep its own reviews
   for anything that sends or changes something. To check: how each CLI
   exposes these tools in non-interactive runs (scheduled checks), and that
   Noids still sees and approves their write actions. One May 2026 report says
   claude.ai connectors sometimes vanished from Claude Code.
2. *Read the Mac's own Calendar (EventKit).* macOS Calendar already syncs
   Google, iCloud and Exchange calendars. One system permission prompt gives
   Noids read access to all of them, with no Google setup at all. This also
   works for any subscription. Contacts can follow the same way.
3. *Keep the current own-client path* as the advanced option, and make it a
   guided step: links that open the exact Cloud Console pages, then Noids
   picks up the downloaded client file by itself.
4. *Ship a verified shared client* later, if Noids is ever distributed: apply
   for Google's restricted-scope review (no paid assessment needed while
   mail stays on the device).

Gmail app passwords over IMAP still work in 2026, but they are a
not-recommended exception, can be blocked by Workspace admins and are no
simpler for the person, so they are not proposed.

*Owner's choice (17 December 2026):* route 1 is the approach. Noids should
also test the connectors itself: send the plugged-in agent a small,
read-only request in plain language and confirm the answer came from a real
connector call, at setup, on demand and before a scheduled brief.

**Phone (Tailscale and pairing).** Keep Tailscale (it gives the phone a
private HTTPS address, which the web app needs for its service worker and
notifications) but do the steps for the person:
- detect whether Tailscale is installed and signed in, and show the App
  Store and Mac download links if not;
- one button that runs `tailscale serve` for Noids' phone port (after the
  person agrees), instead of a copied command;
- show a QR code on the laptop holding the private address and a one-time
  pairing code; scanning it with the phone's camera opens and pairs in one
  step, with no typing.

**Live voice (ElevenLabs key).** Make voice conversation work with no key:
local Whisper (kept) for listening and the Mac's built-in voices for
speaking, which the standard mode already uses. ElevenLabs becomes an
optional upgrade with a key field in Settings (kept in the Keychain), not an
environment variable.

**The coding subscription.** Detect installed CLIs (Codex, Claude Code, Pi,
ACP agents) and whether each is already signed in; pick a working one
automatically; offer a Sign in button that starts that CLI's own login.

**Settings spread across pages.** A first-run path in the main chat that
ends with one useful thing working: subscription found → Google through the
subscription or the Mac calendar → offer the daily brief → optional phone
QR. Plus one **Setup health** view listing what is connected, what is
missing and the one-click fix for each.

### 6. Too little proof that whole jobs get done

November's register (G2, G6, G13) still stands: individual mechanisms pass
their tests, but there is little measured evidence that a full responsibility
(say, keeping on top of an inbox for a week) is done well, with how often the
person had to step in. Competitors publish no reliability numbers either, but
their single always-on loop is easier to trust. **Direction:** run the
November acceptance scenarios on the morning-brief responsibility and record
completion, corrections and missed items.

### 7. Learning from use, and steering by talking

Grok Bot saves a skill from a task you already did; Muse and Gemini change
how often they speak up when told to. Noids has skills, routines and a **Not
now** on follow-ups, but does not yet suggest routines from repeated
requests, and nudges cannot be tuned in plain words. (Suggesting routines and
correcting follow-ups from their cards are already on the to-do list.)

## Proposed fixes for gaps 6 and 7 and the smaller gaps (17 December 2026)

**Gap 6, proof that whole jobs get done.**
- *Keep score from real use.* For each responsibility (the daily brief,
  follow-ups, conflict flags) record every run: what it raised, and what the
  person did with each item (acted, corrected, dismissed, said "less of
  this", ignored). The person can ask in the chat "how have you been doing
  this week?" and get a plain answer: runs, items raised, corrections,
  things they had to chase themselves.
- *Catch misses.* When the person replies to an email or handles an event
  the brief never mentioned, count it as a possible miss and ask once, lightly,
  whether it should have been raised.
- *One scripted day for every subscription.* Since any coding subscription
  can be plugged in, keep a synthetic inbox and calendar (no real accounts)
  and run the same day through each supported brain (Codex, Claude Code,
  Pi, ACP agents). Record what each got right and missed, and keep a
  compatibility table, so "plug and play" is backed by evidence.

**Gap 7, learning from use and steering by talking.** Both start from the
chat, in line with removing the menu shortcut.
- *Save how it was done.* After a multi-step task succeeds, the person can
  say "remember how you did that"; Noids drafts a skill from the steps it
  actually took (not a retelling) for review. Noids may offer this itself
  once for a new kind of task, and not again if declined.
- *Steer by saying so.* "Less about newsletters", "always tell me about
  invoices", "stop flagging clashes with my gym block" become saved
  preferences that the brief, follow-ups and conflict flags read. The person
  can ask "what have I told you to mute?" and undo any of them.

**Smaller gaps.**
- *Voice on the go:* with key-free voice, the phone page's microphone sends
  the recording to the laptop's Whisper and reads replies aloud with the
  phone's own voice; long tasks already notify the phone when done.
- *One view of what it looks after:* the chat agent answers "what are you
  looking after for me?" with every schedule, watch, follow-up and running
  task, each with a way to pause or stop it.
- *An address to forward things to:* no server is needed. Noids watches a
  Gmail alias such as `you+noids@gmail.com` (or a label) through the
  connector; anything forwarded there becomes a request in the main chat.

## Smaller gaps

- **Voice on the go.** Gemini Live runs tasks in the background and notifies
  when done; Noids voice is laptop-first and live mode needs an ElevenLabs key.
- **Parallel responsibilities.** dots handles several tasks at once; Noids has
  delegation and task chats, but juggling several ongoing responsibilities is
  not shown as one view.
- **Its own email address.** Grok Bot can be emailed to start work; Noids has
  signed event endpoints but no simple address to forward things to.

## Suggested order

1. Always-on host (gap 1), since gaps 2–4 depend on something being awake.
2. The morning brief as the first complete responsibility (gaps 2, 5 and 6).
3. One messaging channel and live draft sync (gap 3).
4. One proven web errand with take-over (gap 4).
5. Learning and steering (gap 7), building on the items already listed.

This is a proposal for the owner to choose from; nothing here is scheduled
or implemented.

## Sources

- [Getting started with your dot (OpenAI help)](https://help.openai.com/en/articles/20001530-getting-started-with-your-dot)
- [OpenAI introduces dots (LATENT)](https://latent.tokyo/en/articles/2026-09-30-openai-dots-personal-assistant)
- [Claude Duet: Anthropic's agent that messages you first (DataCamp)](https://www.datacamp.com/blog/claude-duet)
- [Use Claude Duet (Claude Academy)](https://academy.claude.com/tutorials/use-claude-duet)
- [Gemini agent in the Gemini app (9to5Google, 14 Dec 2026)](https://9to5google.com/2026/12/14/gemini-app-agent/)
- [Gemini Live becomes a proactive personal agent (Google)](https://blog.google/innovation-and-ai/products/gemini-app/new-gemini-live-agent/)
- [Muse (Meta AI)](https://ai.meta.com/muse/) and [How we designed Muse](https://muse.ai/blog/how-we-designed-muse)
- [Muse in Chrome's side panel (Android Headlines)](https://www.androidheadlines.com/2026/11/meta-muse-ai-chrome-extension.html)
- [Grok Bot changelog](https://grok.com/product/bot/changelog)
- [OpenClaw (Wikipedia)](https://en.wikipedia.org/wiki/OpenClaw)
- [Hermes Agent cron docs (GitHub)](https://github.com/NousResearch/hermes-agent/blob/main/website/docs/user-guide/features/cron.md)
- [Hermes Agent on a server (Poligon Tech)](https://poligontech.com/insights/hermes-agent-guide)
- [OpenClaw on a MacBook with the lid closed](https://keepmacawake.com/blog/openclaw-macbook-lid-closed)
- [macOS sleep settings for 24/7 OpenClaw](https://blog.juchunko.com/en/openclaw-always-on-macos/)
- [Why scheduled jobs don't run with the lid closed (DEV)](https://dev.to/pradeep_kumar_bc4e7e9f7ec/why-your-macs-scheduled-jobs-dont-run-when-the-lid-is-closed-2ol)
- [launchd StartCalendarInterval and sleep (Apple Developer Forums)](https://developer.apple.com/forums/thread/815034)
- [Telegram long polling vs webhooks (grammY)](https://grammy.dev/guide/deployment-types)
- [Gmail API scopes and verification (Unipile)](https://www.unipile.com/gmail-api-scopes-guide/)
- [Google CASA assessment 2026 (Stingrai)](https://www.stingrai.io/blog/google-casa-assessment-2026)
- [Gmail app passwords in 2026 (GitHub issue)](https://github.com/dyle71/flock/issues/21)
- [Multiple Gmail and Calendar accounts in Codex and ChatGPT (Gabriel Chua)](https://x.com/gabrielchua/status/2093228185823687134)
- [Connect Codex to Gmail (usecarly)](https://www.usecarly.com/blog/codex-gmail-integration/)
- [Google Calendar connector in Claude Code (Classmethod)](https://dev.classmethod.jp/en/articles/claude-code-google-calendar-connector/)
- [claude.ai connectors missing in Claude Code (issue)](https://github.com/anthropics/claude-code/issues/56794)
- [Best AI personal assistant, December 2026 (Upsy)](https://upsy.ai/guides/best-ai-personal-assistant)
