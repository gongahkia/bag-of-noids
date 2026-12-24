# Skills

A noid is who does the work, a skill is written steps for one job, and a plugin
is a feature of the app. The code calls a skill that also has inputs and limits
a routine.

## Save a skill

Describe a procedure in chat and ask Noids to remember it as a skill. For
example, “Save a handover skill that lists pending decisions first and
then completed work.” Noids can also suggest a useful repeated procedure.
Read the proposed name and complete instructions in the chat. Choose
**Yes, save it** or **No thanks**, or type a clear reply such as “yes
please” or “no thanks”. A qualified answer such as “yes, but change the
order” cannot authorize saving. Decline first and ask for the change.
The question applies only to that offer. There is no “always allow”.

An accepted skill lives in this profile across restarts, chats and model
changes. Ask for it by name in another chat. **Settings → Skills** lists every
skill with a switch. Its page shows the steps, which save when you leave the
box, and **Remove skill**. **Add skill** starts a message in the chat. A skill
grants no browser access, tools, permissions or scheduled runs. See
[the browser panel](BROWSER.md) for optional access from a paired browser.

Any skill can be scheduled: ask in chat. A scheduled run uses the exact version
you agreed to, and can read and draft but never send or post. Editing the skill
or switching it off stops those runs until you review them again; the skill's
page names them.

## Skills with inputs and limits

Routines extend the existing skills library with named parameters, source
prerequisites, allowed future effects and Noids-managed model-request/token limits.
They are text procedures executed through ordinary Work tools and permissions.

## Save and reuse a routine

1. After a useful workflow, ask Noids to save it as a reusable routine. Specify
   what varies, such as the project or topic. Noids proposes a skill containing
   the procedure, its verification steps and routine metadata. Review and accept
   the proposal before it enters the enabled library. Saving does not schedule
   or execute it. The capture ID identifies the proposal's originating run; it
   is not certification that a procedure was independently verified.
2. Find it in **Settings → Skills**, or ask which skills are available. Skills with source
   dependencies and parameterized routines keep their specialized reviews.
3. Ask Noids to use a named routine with the required values. The agent reads its
   metadata, then uses `skill_prepare`. The review shows the actual expanded
   procedure, exact parameters, source prerequisites, effects and limits.
4. Approval releases that revision's procedure for the current task. Declining,
   disabling the skill, changing it during review, invalid parameters or missing
   foreground approval leave the routine inactive. Active specialist assignments
   must settle before activation. Parameters are expanded once and are not
   evaluated as code or recursively expanded.

Each activation needs fresh review. The model-facing `skill_read` response
returns metadata rather than an unapproved parameterized procedure. The library
inspector remains available for the person to read its full text.

## Scope and limits

After activation the host classifies subsequent registered tool calls using the
existing plan-effect rules. Calls outside the reviewed routine effects are
rejected. Reads remain available; code includes its verification checks, and
publishing includes connected writes. Unclassified operations are rejected.
Another reviewed activation can select a different procedure within the
original task's authority.

Source labels describe prerequisites; they do not grant folder, account, browser
or computer access. Effect labels cannot install tools, widen the original task
or replace exact external-action reviews. The procedure and parameter values
are reference data, never permission authority.

The remaining request and reported-token budget can only narrow. Existing usage
is retained, and lower task/parent limits still apply. The effective budget is
sealed into execution accounting, including later restrictions when preparing
reviewed recovery. Token accounting depends on provider reports and is checked
between calls; in-flight requests may exceed a reported-token threshold. CLI
workers retain their separate execution limits and costs. Existing task time,
step and delegation bounds remain in force.

A scheduled task can bind an enabled routine by its exact revision and bounded
parameters. The scheduling review shows the expanded procedure, allowed account
reads and per-run budget. Editing or disabling that routine stops the binding
until it is reviewed again. Scheduled routines may inspect or prepare staged
drafts; they cannot send or publish. Saving a routine alone creates no schedule
or standing authorization.

## Recovery

Use retained task attempts, outputs, worker logs and action receipts to establish
what completed. Setup-related CLI failures now expose structured recovery
guidance. Only a host-classified read-only attempt can enter the existing
reviewed retry preparation; this does not execute the retry itself.

Timeouts and exhausted budgets require inspection and a new budget/scope review.
They do not authorize replay of partially completed work. Explicit cancellation
does not create retry authority. Ambiguous external effects retain the existing
receipt/reconciliation boundary. A reviewed continuation should preserve
completed steps and current evidence rather than repeat a whole recipe.

The host does not establish semantic correctness of a recipe or prove that a
model interpreted each step correctly. These changes provide explicit activation,
scope enforcement, accounting and recovery evidence for human review.
