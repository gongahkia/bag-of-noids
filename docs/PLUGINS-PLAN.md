# Plugins

A plugin is an extension that can also show cards, have settings and run checks. It uses the same folder, manifest, sandbox, hash pinning and approvals as before ([EXTENSIONS.md](EXTENSIONS.md)). Built 22 December 2026.

## What a plugin can add

| Part | What the manifest declares | What the app keeps control of |
|---|---|---|
| Guidance | Prompt files | Labelled as reviewed text that cannot widen permissions |
| Tools | A program, or none for a card-only tool | Sandbox, and a review of each call |
| Cards | `"cards": true` on a tool | All drawing. Plugins send text, never HTML or scripts |
| Settings | Up to 16 typed fields: text, number, switch or choice | The form and the saved values. Keys go in the Keychain through `permissions.secrets` |
| Checks | Up to 8: a card tool, fixed arguments and a five-field cron time | Off until the person switches one on. At least five minutes apart |

Rules:

- The manifest can be read without running any code.
- A damaged plugin is left out and listed under "Needs attention". The others still load.
- A plugin can never approve anything.
- A check is switched on for one exact version. A changed plugin does not run by itself until someone switches its check on again.
- A check that fails three times in a row is switched off, and a card says so.
- Switching a plugin off removes its cards, its checks and its always-allowed tools. Its files and settings stay.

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
- Cards, chosen settings, checks: `internal/plugins`, saved in `<state>/hot-cross-buns/plugin-cards` and `<state>/hot-cross-buns/plugins`
- Chat tools and the check runner: `cmd/hot-cross-buns/work_plugins.go`
- Settings → Plugins: `cmd/hot-cross-buns/work_extension_controls.go`, `web/public/settings-pages.mjs`

Deleting chat history also deletes plugin cards, since cards can quote chats.

## Built-in plugins

These ship inside the program and are on unless switched off. They may use guidance and card-only tools, never a program.

- **Calendar clashes** was compiled in before. It is now a manifest and one prompt file, with a setting for the shortest gap between events. The separate clash store, the `clash` app setting and the pattern that read "Clash:" lines out of scheduled checks are gone. Clashes saved earlier carry over.

Move other features over only where it makes the code simpler.

## Limits

- Checks run while Hot Cross Buns (or its background service) is running. Time spent closed is caught up with one run. A check cut off by closing the app waits for its next time.
- Plugins cannot react to events such as new mail, only to the clock.
- Checks need the strict sandbox, so they do not run on the Windows preview.

## Later: a basket of buns

People link their assistants so the assistants can talk. This comes after the single-person features.

- Pair with a one-time invite that both people accept, and either can end.
- Treat a friend's assistant as untrusted, even when it is proven to be theirs. Each conversation gets its own agent, without memory, files or tools.
- Sharing rules are per person, such as free/busy only. Anything else asks first, in the app.
- Cap messages per conversation so two assistants cannot loop.
- Agent2Agent (A2A) 1.0 could be the message format. It does not connect two home computers or handle pairing, so we would need an encrypted relay that also holds messages while a laptop is asleep.

The nearest example is Meta's [Muse Network](https://muse.ai/blog/how-we-built-muse-network), launched 21 December 2026. It runs in Meta's cloud; ours would run on people's own computers.
