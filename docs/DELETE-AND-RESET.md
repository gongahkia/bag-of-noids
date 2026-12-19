# Deleting chats and memory, and factory reset

Two permanent deletions sit under Settings → Data. Neither can be undone.

## Delete chats and memory

Opens the Data page's own deletion review (`/data plan chats`) for the new
`chats` scope: every directory of the `history` and `knowledge` scopes
together (`internal/lifecycle/store.go`). The review lists the file count and
examples, expires after an hour, and is rejected if the selected data changes
before you confirm. Nothing is removed until you press its Delete button.

- Deleted: every chat and its attachments, Work results and receipts, saved
  memory, learnings, retrieval indexes and observations.
- Kept: scheduled tasks (their conversation links are cleared, so the next run
  starts a fresh chat), source snapshots, connections, settings, usage counters
  and Secure Store passwords.

Deleting both together matters: deleting memory alone leaves earlier copies of
a remembered fact in old transcripts.

The same scope is available as `hot-cross-buns data preview chats` followed by
`hot-cross-buns data apply REVIEW_ID --yes`, and to the in-chat data tool.

## Factory reset

Laptop only (a paired phone can't start it). The page lists what goes and what
stays, and its button works only once `RESET` is typed.

1. The server answers, then `main.mjs` closes it, which stops the runtime and
   the background checker it started.
2. `hot-cross-buns factory-reset --yes` takes the profile's exclusive data
   guard and checks that no background checker is alive, the same checks an
   update makes. If either fails it deletes nothing. Otherwise it deletes the
   whole profile folder except its held lock, the settings file, and the
   connection keys in the Keychain (`hot-cross-buns-connector`).
3. Only after that succeeds, `web/factory-reset.mjs` clears the web app's own
   Keychain services (`hot-cross-buns` and `hot-cross-buns-passwords`) and
   empties its folder (`~/Library/Application Support/Hot Cross Buns`): the
   bread, drafts, follow-ups, phone pairing, logs and the default workspace. It
   refuses a folder that is the disk, the home folder or a folder holding it.
4. A fresh server starts on the same port. The page waits for it, clears this
   browser's `hcb…` saved state and reloads into a first run. If the reset
   stopped partway, the reloaded page says why.

Not touched: sign-ins of Codex, Claude Code, Pi and other agent tools (their
own folders), a workspace set outside the app folder, original project files
and exported backups.

Tests run only on temporary folders, with `HCB_TEST_SECRETS_DIR` in place of
the Keychain: `cmd/hot-cross-buns/command_factory_reset_test.go`,
`internal/lifecycle/chats_scope_test.go`, `web/tests/factory-reset.test.mjs`
and `web/tests/reset-view.test.mjs`.
