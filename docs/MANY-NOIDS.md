# More than one noid

The noid above the main chat is still the assistant, and that chat is still the
one place to talk. A person can also make noids of their own: a name, what it is
for and optional standing instructions (`internal/noids`, saved in
`noids.json` in the private data folder, at most 24).

**Making one.** Settings → Noids lists them, with Research, Audit and Schedule
as ideas to add with one press. **Create a noid** starts a message in the chat. Everything on a noid's page saves as it is
changed. In chat, "make me a noid that…" uses topic `noids` and setting `noid`;
words the model wrote are shown for review first. It is drawn from what it is
for (`docs/NOIDS.md`).

**Giving it work.** When there are noids, the model that routes each message is
told their names and purposes and may answer with one of their ids for new work.
Nothing matches wording. A noid it invents, or one on a plain reply, is ignored
and the request goes ahead without one. The choice is kept in the message's
saved decision, so the task, its follow-ups and a task resumed after a restart
stay with the same noid. Removing a noid leaves its past tasks in place.

**Noid teamwork.** A task can start helpers (`start_agent`, `delegate_agents`), and
the person's other noids are among them. As a helper a noid only reads and
reports back. A task can also make a helper for one job with `create_agent`.
Helpers do not start helpers of their own, and a task's limits (eight in all,
three at once) and token budget cover them together. Each has a noid of its own.

**Seeing who does what.** While a task runs, the box above the composer has one
row for each noid at work: its drawing, name, job, the step it is on now and
how long it has taken. Opening a row shows its steps, and its answer once it is
done. Other tasks this chat started are listed there too, each followed by its
helpers. The Tasks and Terminals lists use the same rows. A helper reports only
which tools it used and how they ended, never its words, searches or results
(`internal/workapp/bridge_specialists.go`, `web/public/task-inspector.mjs`).

**What a noid cannot do.** Its words are guidance added to the task's prompt.
They never add tools, accounts, permission or approvals.
