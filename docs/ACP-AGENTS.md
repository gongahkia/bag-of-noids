# ACP agents as the main assistant

Bag of Noids can use installed agent CLIs that speak the
[Agent Client Protocol](https://agentclientprotocol.com) (ACP) as its main
assistant, alongside Codex and Pi. They appear in the model picker under the
`acp` provider: `<agent>` for the agent's own default model, or
`<agent>/<model>` for a model the agent offers.

Claude Code stays a helper only, per its subscription terms; it is not listed
here.

## How it works

`internal/cliagent/acp_model.go` makes Noids an ACP client while Noids' own loop,
approvals and permissions stay in charge.

- **Agent process:** Noids starts the agent (for example `opencode acp`) in an
  empty scratch folder and advertises no file-system or terminal capability.
- **Noids' tools:** Noids offers its tools to the agent as an MCP server named
  `bag-of-noids`. The agent reaches it through a stdio relay, the internal
  command `acp-mcp-relay`, which connects to a per-session loopback port with
  a random token. Tools are listed as `noids_<tool>`, so they cannot collide with
  built-in tools and permission requests for them can be recognised.
- **Tool calls:** when the agent calls a Noids tool, the ACP turn is suspended
  and the call goes back to Noids' runner as an ordinary tool call, with the
  usual approvals. The next turn delivers the result to the waiting MCP call
  and the agent carries on.
- **The agent's own tools:** any permission request for a built-in tool is
  answered "reject once", and the refusal shows in the activity view. Agents
  may still run tools they never ask about (for example a web search). They
  only see the empty scratch folder.
- **Sessions:** one ACP session serves a conversation while it is in use.
  Follow-up messages are sent to it, matched by a fingerprint of the user and
  tool messages it has already seen. A changed history (for example after
  compaction) starts a new session with the transcript as its first prompt.
  Idle sessions close after 30 minutes.
- **Visible reasoning:** `agent_thought_chunk` updates, plans and the agent's
  own tool activity become `reasoning_delta` events
  (`agent.ReportReasoning`). The activity view shows them as a collapsible
  "Thinking" row.
- **Model choice:** the picker lists each agent's models from a prompt-free
  `session/new`, fetched in the background and cached for 10 minutes. Models
  are switched with `session/set_config_option`, or `session/set_model` for
  older agents.
- **Off switch:** `BAG_OF_NOIDS_ACP=off` hides all agents. Unit tests set it.

## Live check (2026-12-10)

Installed with npm (Gemini CLI, Qwen Code, Copilot CLI, already OpenCode), uv
(Mistral Vibe) and Homebrew (Goose). Each was probed with `initialize` and
`session/new`. Signed-in agents also ran
`TestLiveACPAgentsUseNoidsToolsAndShowReasoning`: one Noids tool round trip, then
an answer that uses its result.

| Agent | Command | ACP | Signed in | Noids tool round trip | Reasoning |
| --- | --- | --- | --- | --- | --- |
| OpenCode 1.19.6 | `opencode acp` | yes | yes (free models) | passed | **Shown for reasoning models** (`opencode/deepseek-v4.1-flash-free` streamed thoughts); none from the default `opencode/big-pickle` |
| GitHub Copilot CLI | `copilot --acp` | yes | yes | passed | **Hidden**: no thought chunks; flagged in the picker |
| Gemini CLI | `gemini --experimental-acp` | yes | no (needs Google login or API key) | not run | unverified |
| Qwen Code | `qwen --experimental-acp` | yes | no (needs `/auth`) | not run | unverified |
| Mistral Vibe | `vibe-acp` | waits silently until set up | no (`vibe-acp --setup`) | not run | unverified |
| Goose | `goose acp` | not installed | — | not run | unverified: its Homebrew formula built `llvm` and `rust` from source on this Intel Mac (hours), so the install was stopped |
| Kimi | — | — | — | — | `kimi-cli` is deprecated; its successor installs only through a `curl \| bash` script, so it was not installed |

The picker's processing note shows each agent's status: "Reasoning hidden",
"shown when the chosen model reasons", or "not yet checked".

To check another agent after signing in to it:

```sh
BAG_OF_NOIDS_LIVE_ACP=gemini,qwen go test -run TestLiveACP -v ./internal/cliagent
```

Set `BAG_OF_NOIDS_LIVE_ACP_MODEL_<AGENT>` to pick a model. Then update
`Reasoning` in `ACPAgents` and this table.

## In the app

Agents appear in the model picker under **Agents**, labelled by agent and
model ("OpenCode · big-pickle"). Each agent's model list is fetched in the
background the first time the picker lists it and cached in
`<state>/bag-of-noids/acp-models.json` for ten minutes, so the first open
shows only the agent's default model.

Local Only was removed with local models on 17 December 2026. Codex and every
signed-in agent appear in the picker from the start; a saved Local Only flag
from an older profile is ignored.

Live app check (2026-12-10, isolated profile, synthetic notes): with
`OpenCode · deepseek-v4.1-flash-free`, "when does my Lisbon flight leave?"
listed and read `notes/trip.md` through Noids' own tools, showed a live
**Thinking** row, raised one memory-save review, and answered correctly. A web
question raised web-access reviews with all three buttons; **Always allow**
added the exact sites to Settings → Permissions → Allowed, a new site asked
again, and **Ask again** removed the rule.

## Known limits

- Images are not sent to ACP agents.
- Structured output is requested in the prompt; the agent is not forced to
  follow a schema.
- Context limits are the agent's own; Noids assumes 128k when budgeting.
