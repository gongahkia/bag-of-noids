# Auto and the suggested message

**Auto** (model picker, sparkle icon) picks a level for each message: Low, Standard or High. Each level has a model and the matching step limit.

- The Low model reads every message, so choosing costs no extra call. It answers quick questions itself. For anything else it returns `level` with its routing decision, and that level's model does the work.
- Routes that skip the model, such as opening a named web page, count as Standard. A continued task keeps the model it began with.
- Recommended models always come from the chat model's own provider, so Auto never sends a chat to a new company by itself. A person can choose any ready model for a level.
- Picking a model or an effort turns Auto off.
- Code: `internal/config/auto_model.go`, `internal/workapp/composer_auto.go`, `cmd/bag-of-noids/work_auto.go`, `web/public/model-picker.mjs`.

**Suggested next message**: after a reply arrives in an open chat, the page asks for one suggestion and shows it in grey in the empty message box. The right arrow key takes it (on a phone, a tap on the words), Escape clears it, and typing hides it until the box is empty again.

- It is one small model call per reply, using the Low model while Auto is on. Opening an old chat never asks. The switch is Settings → Conversation → Suggest my next message.
- It is only text in the box: nothing is sent until the person sends it.
- Code: `cmd/bag-of-noids/suggest_reply.go`, `web/public/next-message.mjs`, `lastExchange` in `web/public/transcript.mjs`.
