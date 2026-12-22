# Plugins: proposal

Status: proposed, 22 December 2026. Nothing here is built.

## Today

- Hot Cross Buns has extensions (`internal/extension`, [EXTENSIONS.md](EXTENSIONS.md)). One is a folder with a manifest. It can add guidance text and tools.
- Tools run in a sandboxed separate process, ask for approval, and are pinned by hash. The assistant can write, try, update and roll back its own.
- Extensions cannot add a scheduled check, a card, a settings page or an event trigger. Manifest `ui` entries are read but never shown.
- Our own features (reminders, briefs, clash warnings, follow-ups) are compiled in and use none of this.

## Proposal

Grow extensions into plugins. Keep the sandbox, hash pinning and approvals. Add three things to the manifest:

| Part | What a plugin declares | What the app keeps control of |
|---|---|---|
| Checks | A tool to run on a schedule | The scheduler, limits, and off until switched on |
| Cards | A tool result shown in the app's one card style | All drawing; plugins send data, never HTML or scripts |
| Settings | Typed fields | The form, and the Keychain for secrets |

Rules:

- The manifest can be read without running any code.
- A plugin that fails is switched off and reported. The app still starts.
- A plugin can never approve anything.
- Updates wait until the person applies them.

## Order

1. Cards and settings, plus a Plugins page to switch each one on or off.
2. Checks, using the existing scheduler.
3. Move one built-in feature onto it, to prove the interface is good enough. Clash warnings are the best candidate: small, useful and read-only.
4. Move others only where it makes the code simpler.

## Later: a basket of buns

People link their assistants so the assistants can talk. This comes after the single-person features.

- Pair with a one-time invite that both people accept, and either can end.
- Treat a friend's assistant as untrusted, even when it is proven to be theirs. Each conversation gets its own agent, without memory, files or tools.
- Sharing rules are per person, such as free/busy only. Anything else asks first, in the app.
- Cap messages per conversation so two assistants cannot loop.
- Agent2Agent (A2A) 1.0 could be the message format. It does not connect two home computers or handle pairing, so we would need an encrypted relay that also holds messages while a laptop is asleep.

The nearest example is Meta's [Muse Network](https://muse.ai/blog/how-we-built-muse-network), launched 21 December 2026. It runs in Meta's cloud; ours would run on people's own computers.
