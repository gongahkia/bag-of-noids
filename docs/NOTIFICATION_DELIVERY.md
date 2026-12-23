# Desktop notification delivery

Implemented as a slice of competitive items 8 and 14, November 2026.

An Inbox update, OS notification handoff, display, reading, and resolution are
different events. A successful OS command confirms handoff only. Inbox details
show the current delivery state; opening those details does not retry delivery
or mark an update delivered, read or resolved.

## Durable handoff and retry

The sender persists `pending` before contacting the OS and records `handed_off`
only when the bounded OS command succeeds. Errors leave `failed`; a process
interruption can leave `pending`. The legacy `desktop_notified_at` timestamp is
written only on confirmed handoff for newly tracked deliveries. Existing legacy
timestamps remain respected without retroactively asserting display success.

Already admitted, unread and unresolved notifications may retry through the
existing job supervisor. Retries use delays of one minute, five minutes, fifteen
minutes and one hour, with a maximum of five attempts total. At most four due
deliveries are attempted in a supervisor pass. Current per-goal mute, urgent-only
and quiet-hour policies apply to retries. Disabling supervisor notifications
also disables its retry pass. Old unread entries without a delivery record are
not newly admitted on upgrade. Reading or resolving an entry stops future retries.

Per-entry process-held leases prevent concurrent handoff. The global inbox lock
is released while the OS sender runs, so receipts remain usable. Each production
OS call has a five-second context limit and a one-second process wait bound.
Outcome settlement reloads the record and preserves concurrent receipt changes.
Raw OS errors are not persisted because they can contain private content.

Retries concern notifications only: no model request, job, email, connector
mutation or approval is replayed. A crash after actual OS handoff but before its
durable settlement can produce a duplicate notification. This is bounded retry,
not exactly-once display. After the fifth unconfirmed attempt, the update stays
available in Inbox with an explicit unconfirmed status.

Delivery metadata participates in existing backup/deletion with its Inbox entry.
Process lock files are excluded from portable backups. The optional JSON field
does not replace or reinterpret the independent chat delivery/read/resolution
receipts. Older binaries ignore the new metadata; rolling back may lose retry
tracking if an older binary rewrites an entry, so back up before a downgrade.

## Native command boundary

On macOS 13 and later, `make run` builds and registers the Bag of Noids
notification app for this local profile. Enable desktop notifications in the
profile and allow Bag of Noids in macOS Notifications. Select a notification
to open the retained update in its originating chat. A watch update can also
open the original run and sources. **Reply about this update** binds a text or
voice follow-up to that exact entry.

Live action notifications open the exact pending review. The normal review
controls still handle approval or decline. If the action was already decided
or its owning process ended, the old notification cannot open a new review.
Saved update notifications can start the browser app from the source checkout
when its server is stopped. Noids checks the profile before opening a destination.
The notification helper launches the browser app with its registered local
paths. Set any required provider credentials in the app’s normal local
`.env` for a cold start.

macOS installations without a registered helper use the fixed AppleScript
notification with content passed as arguments. Linux uses `notify-send` with
an option terminator before text arguments. The OS handoff can fail on either
platform. [Apple’s notification action lifecycle](https://developer.apple.com/documentation/usernotifications/handling-notifications-and-notification-related-actions)

## Evidence and remaining acceptance

Tests cover failed/successful handoff, backoff across store reopening,
concurrent delivery, writable receipts during a held sender, interrupted pending
state, retry exhaustion, reading/resolution, retained backups without leases,
and truthful Inbox projection. The command adapter also tests hostile-looking
text against the real macOS AppleScript argument parser using a return-only
program; it displays no notification and executes no supplied program text.

Passing commands: full race suites for `internal/inbox`, `internal/lifecycle`
and `internal/workapp`; focused command/race checks matching desktop delivery,
notification, Inbox projection, read/resolution and goal-review behavior. The
multi-package focused race run also includes the added backup/projection tests.

The local browser acceptance tests exercise the exact update and review
destinations, opening retained source work, following up by voice, and
approving or declining separately. The signed helper built successfully in
the local macOS smoke test. macOS denied notification authorization for that
test, leaving the saved update in Inbox. Physical banner display, clicking a banner
from Notification Center, Focus behavior, and Linux desktop-session delivery
require a graphical acceptance run.
