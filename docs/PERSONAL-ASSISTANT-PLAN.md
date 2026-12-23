# Personal assistant plan (December 2026)

Goal: an open-source, Clawdbot-style personal assistant that runs locally and is
powered by whichever subscription or model the user already has. The laptop is
the home base; the phone reaches it privately. The coding engine stays.

Decisions from the 9 December 2026 gap review (with the owner, over voice).

## Decided

| # | Gap | Decision |
| --- | --- | --- |
| 1 | Messaging-app channels (Telegram, WhatsApp, …) | **No.** Reach Noids through its own app instead. |
| 2 | Always-on assistant | **Yes.** One per-user background service that owns chat, scheduled work and triggers, so the app or phone can connect at any time. It reacts to connected services (for example new Gmail), by polling first and webhooks where reachable, and periodically prunes and compacts memory. |
| 3 | More coding-agent CLIs as the main assistant | **Yes, through an Agent Client Protocol (ACP) client.** Noids launches an ACP agent, offers its own tools as an MCP server and turns the agent's permission requests into Noids approvals. Candidates: OpenCode, Gemini CLI, GitHub Copilot CLI, Qwen Code, Kimi CLI, Mistral Vibe; Goose if it speaks ACP. **Requirement:** reasoning stays visible. Show ACP thought, plan and tool-call updates in the activity view; check each agent live and mark in the model picker any that hide reasoning. Claude Code stays a helper (subscription policy). |
| 4 | Proactive results | **Yes.** Results reach the phone, and on the laptop they use native notifications on macOS, Windows and Linux. |
| 5 | Approvals | **Yes, simplified everywhere.** Every approval has three buttons: Decline, Allow once, Always allow (scoped to that kind of action), with details folded away and the same card on the phone. One Allowed list in Settings for revoking. After repeated identical approvals Noids *offers* to always allow; it never starts allowing on its own. Payments, permanent deletion and messaging new recipients keep asking. |
| 6 | Overlapping interfaces | **Yes.** Make the web app phone-friendly and reachable from the phone over a private network such as Tailscale, move the companion's remote features into it, then retire `companion/`, but only once the web app covers everything it does. The terminal UI was already retired. |

## Order of work

1. Always-on service: run the web host and runtime as the per-user service
   (LaunchAgent / systemd / Windows equivalent), alongside the job supervisor.
2. Native laptop notifications for results, approvals and failures.
3. Approval simplification and the Allowed list.
4. Phone-friendly web app plus private remote access (Tailscale guidance,
   authenticated pairing), phone notifications, then fold in companion features.
5. Connector triggers (Gmail first, polling) and scheduled memory pruning and
   compaction.
6. ACP client and per-agent qualification, including visible reasoning.
7. Live evaluations on real tasks with isolated fixture profiles.
8. **Final:** a thorough UI/UX audit of the whole front end, judging whether it
   is truly useful for real users, with fixes for the gaps it finds.

Each step lands as its own local commits with tests; nothing is pushed without
an explicit request.
