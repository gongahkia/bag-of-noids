# Plugins

A plugin is an extension that can also show cards, have settings and run checks. It uses the same folder, manifest, sandbox, hash pinning and approvals as before ([EXTENSIONS.md](EXTENSIONS.md)). Built 22 December 2026.

## What a plugin can add

| Part | What the manifest declares | What the app keeps control of |
|---|---|---|
| Guidance | Prompt files | Labelled as reviewed text that cannot widen permissions |
| Tools | A program, or none for a card-only tool | Sandbox, and a review of each call |
| Cards | `"cards": true` on a tool | All drawing. Plugins send text, never HTML or scripts |
| Settings | Up to 16 typed fields: text, number, switch or choice | The form and the saved values. Keys go in the Keychain through `permissions.secrets` |
| Checks | Up to 8: a tool with a program, fixed arguments, and either a five-field cron time or an event | On once the plugin is added; each has its own switch. Timed ones run at least five minutes apart |

Rules:

- The manifest can be read without running any code.
- A damaged plugin is left out and listed under "Needs attention". The others still load.
- A plugin can never approve anything.
- Adding a plugin, updating it or switching it on is one OK that covers all its tools and checks. A tool can be set to ask each time and a check can be switched off; both stay that way across updates.
- A tool or check is allowed for one exact version. Files changed outside the app do not run.
- A check that fails three times in a row is switched off, and a card says so.
- Switching a plugin off removes its cards, its checks and its allowed tools. Its files and settings stay.

## Events

A check can name `"on"` instead of a time:

| `on` | When | What the plugin gets |
|---|---|---|
| `new_mail` | A new Gmail message | Sender, subject and the whole message |
| `before_meeting` | `minutes` before a meeting starts (5 to 1440, 15 if left out) | The calendar event |
| `reply` | After each reply in a chat | What was asked and the reply |
| `task_done` | A task finishes | Its name and result |

The review says in words what each event hands over. Mail and meetings are looked at every five minutes, and only through an account that is connected and allowed; otherwise the check waits and says why. Long texts are shortened to fit 32 KiB. At most 50 events wait, for a day. An event can arrive twice if the app closes while the plugin runs.

## What a plugin can reach

`permissions.network` takes named sites or `["*"]` for any website. `permissions.files` takes `"read"` or `"write"` for the home folder. The review warns when a plugin has both files and the internet. A plugin that can write files can change anything there that is not listed next, including shell start-up files.

Always out of reach: this app's own data, other plugins, the Keychain, SSH, GPG and AWS keys, the sign-ins of Codex, Claude Code and GitHub, start-up items, and this computer's own network addresses. The list is `pluginOffLimits` in `cmd/bag-of-noids/work_plugins.go`.

## Sending one to a friend

Settings → Friends’ bags → a friend → Send a plugin, or ask in the chat. Its code and words travel, sealed like any other message; settings, saved data and keys do not. It has to pack into 9 KiB, about 30 KB of code. It waits on the other side until the person has seen what it reaches and its files, and one OK adds it.

## Pages and buttons

A plugin can add pages to the menu and buttons to the message box and replies, drawn only from the app's own components. See [PLUGIN-SCREENS.md](PLUGIN-SCREENS.md).

## Cards

A card has a title, and optionally a detail line, a Markdown body and a time when it goes away (one week if not given, 90 days at most). Cards appear among the follow-ups in the app's one card style.

- **A tool with a program** returns its cards as JSON in `content`. Each run replaces that tool's earlier cards:

  ```json
  {"text": "for the assistant", "cards": [{"title": "Low tide at 14:10", "detail": "0.4 m", "until": "2026-12-22T14:10:00+08:00"}]}
  ```

- **A tool without a program** has no `command` and no `parameters`. The assistant fills the card in itself, so nothing runs and nothing needs a review. It works in chats and scheduled tasks.

Tools receive the current settings as `settings` in their input.

## Where things live

- Manifest rules, built-in plugins: `internal/extension/plugin.go`, `internal/extension/builtin/`
- Cards, chosen settings, checks: `internal/plugins`, saved in `<state>/bag-of-noids/plugin-cards` and `<state>/bag-of-noids/plugins`
- Chat tools and the check runner: `cmd/bag-of-noids/work_plugins.go`
- Settings → Plugins: `cmd/bag-of-noids/work_extension_controls.go`, `web/public/settings-pages.mjs`

Deleting chat history also deletes plugin cards, since cards can quote chats.

## The app's own features are plugins too

Everything the assistant does ships as a built-in plugin in `internal/extension/builtin/`: reply style, visuals, the to-do list, what it brings up, skills, memory, earlier chats, web research, documents, calculations, goals and plans, helpers, coding, browser control, computer control, files, the app window and calendar clashes. Settings → Plugins lists them all.

Each manifest has `words` (what the feature tells the assistant, in plain files) and `covers` (the app's tools that belong to it). Only built-in plugins may use these two fields.

While the app runs, a person can:

- **Switch a feature off.** Its words and tools leave the next request.
- **Rewrite its words**, leave some out, or add instructions of their own.
- **Change its settings**, such as the accent colour in App window.
- **Undo**, one change at a time (the last 20 are kept), or go back to the original. Going back can be undone too.

The assistant can do the same when asked, with setting `feature` (topic `extensions` shows the current words). A noid's task can too. Helpers inside a task cannot change settings themselves; they report back and the task proposes the change. New words from the assistant are always reviewed first, because they steer every later request; "always allow" is not offered.

To replace what a feature does rather than what it says, make a plugin with its own tools and switch the built-in one off.

**Not plugins, on purpose:** how noids are drawn (`docs/NOIDS.md`), approvals, permissions, saved passwords, the undo history, and the rules that treat pages and files as untrusted. No plugin or changed word can reach them, and the app checks them itself whatever the assistant was told. The tools for changing settings always stay, so anything switched off can be switched back on.

Code: `internal/extension/features.go` (words, tools), `internal/plugins/tweaks.go` (saved changes, undo), `internal/workrun/features.go` (applied to a request), `cmd/bag-of-noids/work_features.go` (page and chat), `web/public/window-look.mjs` (the App window choices).

A change made while a task is interrupted means that task starts again instead of resuming, since it would otherwise continue under different instructions.

## Limits

- Checks run while Bag of Noids (or its background service) is running. Time spent closed is caught up with one run. A check cut off by closing the app waits for its next time.
- Checks need the strict sandbox, so they do not run on the Windows preview.

## Later: a friends’ bags

People link their assistants so the assistants can talk. This comes after the single-person features.

- Pair with a one-time invite that both people accept, and either can end.
- Treat a friend's assistant as untrusted, even when it is proven to be theirs. Each conversation gets its own agent, without memory, files or tools.
- Sharing rules are per person, such as free/busy only. Anything else asks first, in the app.
- Cap messages per conversation so two assistants cannot loop.
- Agent2Agent (A2A) 1.0 could be the message format. It does not connect two home computers or handle pairing, so we would need an encrypted relay that also holds messages while a laptop is asleep.

The nearest example is Meta's [Muse Network](https://muse.ai/blog/how-we-built-muse-network), launched 21 December 2026. It runs in Meta's cloud; ours would run on people's own computers.
