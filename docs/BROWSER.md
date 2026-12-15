# Local controlled browser sessions

Hot Cross Buns can work in a separate managed Chromium window, attach to a
dedicated debugging session, or use selected tabs in your own browser through
an unpacked extension. Each option needs a local controller, a specific
selection and a one-task grant. Browser access is independent of HTTP
research, desktop control and extension tools. See the
[development instructions](DEVELOPMENT.md) for source-checkout commands.

## Talk to HCB beside a page

1. Start the local web app and open the chat you want to share. Choose
   **Browser sharing** in the menu, or enter `/browser` and choose **Share
   tabs with the browser extension**. The phone interface has no pairing
   controls.
2. In a Chromium browser with the side panel API (Chrome 116 or later),
   open `chrome://extensions`, turn on Developer mode and load the
   `browser-extension` directory from this checkout with **Load unpacked**.
   On Windows, macOS and Linux, use the directory that contains
   `manifest.json`. Reload the extension there after updates.
3. Click the HCB toolbar icon or use Alt+Shift+H (Option+Shift+H on Mac),
   then **Connect to Hot Cross Buns**. HCB asks at the end of the open chat
   whether the browser panel may join. Check that its extension ID ending
   matches the one in the panel, then choose **Allow**. The request
   expires after two minutes. The panel finds HCB on port 4317 or the port
   it last paired with, and remembers only that port. Without a code the
   panel cannot prove the app it reached is HCB, so use one-click pairing
   on a computer you control. While one panel waits, another extension
   cannot ask. For HCB on another port, open **Use a pairing code
   instead** in the panel and in HCB's Browser sharing, choose **Get pairing
   code** in HCB, and paste the one-use code
   within two minutes. Treat the code like a password. The panel talks
   directly to this app on IPv4 loopback. Keep the local app open.
4. Read earlier turns or send a message. The panel follows the same saved
   conversation as the app, including delivered updates and public reply
   text. It starts with 24 messages and can load up to 120. Read replies
   longer than 4,000 characters in full in the app. The panel shows simple
   headings, bullets, emphasis and code. Links and images stay inert.
   Enter sends, Shift+Enter adds a line. Scrolling up keeps your place.
   **Jump to latest** follows replies. Type `/` to see recent requests
   from this chat. Add a space and a search term to filter them. Use
   the arrows and Enter, or click a request, to edit it before sending.
   Shift+Tab moves focus to the list. Home and End move to the first and
   last choices. Enter returns the selected text to the message box.
   Only your own complete, unmasked messages are offered. Selecting a
   request clears **Use shared tabs**. No steps or permissions replay.
   Connecting a chat shares no tabs.

   To keep a procedure, ask HCB in chat to save a skill. Read the name and
   instructions in its question. Answer **Yes, save it** or **No thanks** in
   either chat. You can also type a clear answer such as “yes please”.
   HCB keeps accepted skills in **Memory → Skills and routines**. Edit or
   forget them there. Keep private details out of reusable instructions.

   To pick one by name using `/`, turn on **Share saved skills with this
   panel** in Browser sharing. This is optional for each pairing. HCB
   lists up to 64 enabled text skills. Selecting one fetches the exact
   revision into a draft and clears **Use shared tabs**. Review the
   draft and select any tabs before sending. Disabled, restricted or
   changed skills cannot be loaded this way. Old local shortcuts can
   appear as **Old draft** in their original chat with sharing enabled.
   Ask HCB to save one to use it elsewhere. See [skills and
   routines](ROUTINES.md) for details and parameterized workflows.
5. To use a page, click the toolbar icon on that page to grant temporary
   site access. After pairing, that tab is already on the list. **Add
   current tab** adds another tab you clicked the icon on. **Add all tabs in
   this window** asks Chrome once for access to https sites, then lists
   every unpinned, ungrouped tab in the window. Remove any tab HCB should
   not use. Up to twenty tabs in one window can be shared. Each tab shows its page title and
   site. Choose whether HCB may take screenshots of them, then **Share these
   tabs**. Look for 🍞 in the tab strip. The
   group starts paused in gray. Select **Resume sharing** to turn it cyan. The
   panel also says whether sharing is paused. Each tab stays on its
   original site, including the same scheme and port.
6. While sharing is on, **Use shared tabs** starts ticked, so a message
   can use the shared tabs. Untick it for messages that should not; it stays
   unticked until sharing stops or restarts. The chat's own message box in
   HCB shows the same **Use shared tabs** option while sharing is on.
   Review the site, proposed field or control and value in the panel or in
   the chat's approval. The page labels the highlighted field with the action
   and the value. Browser sharing in HCB holds the setup and sharing
   controls; it points to the chat or the panel for approvals.
   **Show tab** switches to a background target. If it is out of view,
   **Show target** scrolls to the proposed control and leaves the decision
   pending. Expand the tab list to switch to any shared tab. A change to
   the form while you review it can expire the action even if the button
   looks the same. A page highlight is a guide. Use the panel or
   the local HCB controls to approve. Each change needs a fresh decision,
   except that a field-fill or option review offers **Allow for this
   page**: further fills and option choices on that tab then run without
   asking, for this task only, until HCB clicks, presses a key, navigates,
   uploads or downloads there. Those always ask, so submitting a form does.
   Closing the side panel stops sharing tabs but keeps the pairing with the
   chat; reopening it needs no new Allow. The pairing is kept in the
   browser's memory-only session storage so a restarted extension worker
   resumes it, and a dropped connection is retried for a few seconds
   before the pairing ends.
   While a task runs, shared pages show a green edge glow and a status pill
   at the top: "Hot Cross Buns is working" or "needs your approval". Both
   ignore the pointer, stay out of page snapshots and are hidden from
   captures. They disappear when the task ends or you take over. A small
   pointer labelled HCB glides to each control before HCB acts on it. It
   also ignores the pointer, and it skips the motion when the system asks
   for reduced motion. With two
   or more shared tabs on Chrome 155 or later, **Side by side** shows the
   active shared tab and its neighbour in Chrome's split view, in the same
   window and group. **Separate tabs** undoes it. Layout never changes
   which tabs or sites HCB can use.
   Screenshots need both the scope checkbox and approval for each capture.
   Only the active shared tab is eligible. Chrome also requires a toolbar
   click on that page or **Add all tabs** access first. The app handles
   other kinds of approval.

   While tabs are shared, the end of the HCB chat shows a **Browser** card
   with the current step. Its summary, such as "Read page, captured page
   in 2 steps ›", expands into each step and tab. The card shows only the
   latest capture you approved, kept in memory until the panel disconnects
   and never saved to history. Without capture access it stays text only.
   **Show tab** brings that shared tab and its window to the front. When
   sharing ends the card stays as a record until the next share.
7. Escape, clicking, typing, wheeling or touching a shared page pauses
   access. Wait for confirmation before signing in privately. Resume only
   after leaving the sensitive page. A pending review expires on takeover.
   Decline it and let HCB inspect again. **Stop sharing** ends the group
   and cancels any running task tied to it. The chat stays connected.
   Choose **Disconnect** to disconnect the chat and revoke access. Closing the
   panel, moving a shared tab out of the group or changing the app chat
   also ends the connection. The original tabs remain yours.

The toolbar icon shows **…** during work or an access change, **?** for
a review, **II** on pause and **!** for a problem. Its title describes
the state without naming the site or task. Check the actual result in
the chat or on the site. An idle badge does not confirm success.

The local service keeps one paired chat at a time. It checks the extension
origin and a random session credential on every request. The credential
stays in the extension worker's memory. Pairing expires after 12 hours or
30 seconds without contact. Only tab and rule cleanup metadata is kept
in session storage. New skills live in the HCB profile. The panel reads any
older browser drafts without migrating or updating them. Clear extension
data to remove these old copies. Activity lists contain action, site, time and outcome,
including declined actions. An observation records what HCB could see.
Check the receipt or other effect before relying on a transaction.
The paired transcript itself contains chat content. Only pair an intended
chat, and keep secrets out of chat even with the display filters.

On a long page, HCB can ask to scroll using the arrow, page, Home and
End keys. In the extension the focused control's nearest scrolling region
takes precedence over the surrounding page. The extension can wait for
newly visible text after a scroll.

HCB can enter plain text in a named editable region, including an inline
editor. A fill replaces the existing contents. Check them on the site
before approving. The public observation uses the field label and omits
the editor body. Use private takeover to preserve formatting, edit part
of a rich document or handle a sensitive field. A link or form targeting
another window needs manual handling. Share the intended tab separately.

For a dropdown, either browser mode requires one enabled option with an
unambiguous label or value. Handle multiple selections manually while
paused. HCB checks for a prompt reversal after filling or selecting a
value. If a change is uncertain, inspect the page before taking another
action. A value that remains in a field does not prove the site saved it.

Use **Choose file for upload** under the tab list before sending a task.
Registration changes the policy. The model receives an identifier and
name. It must separately request an upload to a file input. Downloads use
same-origin download links and stay in the local session artifacts. Each
transfer is bounded to 2 MiB. Check the site and resulting local state
after an interruption. The broker treats a lost acknowledgement as
uncertain and does not automatically repeat the command.

The extension uses Chromium's temporary active-tab grant and session
network rules on the selected tab IDs. It has no all-sites, debugger,
history or cookie permission. Worker-owned traffic, existing connections,
cross-origin frames, sites requiring third-party resources and browser
dialogs have different constraints from managed Chromium. A blocked site
may need manual completion. A JavaScript alert or native file chooser
requires the person using the browser. An HTML dialog with visible controls
can be handled in the normal review flow. A blocking native confirmation
can time out as uncertain. Check the site yourself before continuing.
Keep authentication redirects outside the shared session if they require
a different origin. HCB reads the main document and open shadow roots.
Controls inside a closed shadow root, a child frame or a canvas may need
manual input. Captures require a fresh observation and are refused on
forms and embedded content. Both browser modes also refuse pages with
recognized visible credential labels, including values in separate text
nodes. Paired chat screens common credential fields and private-key blocks.
Treat chat and page text as private even when sensitive fields are hidden.
A filter cannot recognize every secret and may block an ordinary page
that discusses authentication.

## Managed or attached browser in the app

Open `/browser` from the command palette. The shared panel provides:

1. **Install browser**: review the download before installing the pinned runtime.
2. **Open private browser**: a separate headed window starts paused, with
   screenshots off. Add allowed site origins, including required sign-in redirects.
3. **Private sign-in**: use that window yourself while access is paused. Hot Cross Buns
   does not ask for passwords or one-time codes in chat.
4. **Resume agent access**: review the selected tabs, sites and screenshot setting.
   Choose a different shared tab if needed.
5. **Use for next task**: review a separate task grant, then submit your request.
   The grant is consumed by one submitted or queued task in that chat. It does
   not carry into later prompts, new chats, or the Code specialist.
6. **Pause for private takeover**: available while work is running. Wait for the
   acknowledgement before entering private information. Resume explicitly.
7. **Stop browser**: revoke access and close a managed window, or disconnect an
   attached browser. If a controller cannot be reached, the panel offers explicit
   revocation and refresh. It does not claim an uncertain browser action failed.

Every request using the reviewed task grant checks the browser policy at the
controller. A change to selected tabs, allowed sites, upload registrations or
capture permission fails closed until access matches the reviewed policy. Queue
recovery preserves the grant and does not automatically replay interrupted work.
A live task's element references are invalidated across private takeover.

The browser panel shows the next-task selection; clearing it affects future
submission only. Pause or stop the session to block already submitted tasks.
Managed windows have temporary sign-in state; a new window starts fresh. Existing
attached sessions are manageable here, but attaching a CDP browser and registering
uploads still use private source-checkout commands. This is not proof of a real account sign-in.

## Setup and lifecycle

Install the pinned Playwright package and Chromium explicitly. Hot Cross Buns never
downloads a browser while starting a run or opening the app:

```sh
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns browser install
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns browser start --visual-capture
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns browser origins SESSION_ID add http://127.0.0.1:3000
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns work --browser-session SESSION_ID --artifact review.md 'Test the approved local UI flow'
```

`browser start` creates a headed Chromium window by default with a new,
temporary profile. It selects its one fresh tab automatically. `--headed=false`
is useful for local CI or a container that already has Chromium dependencies.

To use an existing Chromium-family browser, start it yourself with a literal
loopback remote-debugging address, then attach and select tabs deliberately:

```sh
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns browser attach --cdp http://127.0.0.1:9222
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns browser tabs SESSION_ID
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns browser select SESSION_ID TAB_ID [TAB_ID...]
```

Attached sessions never expose candidate tabs to the model. The CLI lists them
only for the developer; agent tools can see only selected tabs. `hot-cross-buns browser
stop SESSION_ID` closes a managed browser, disconnects an attached browser, and
revokes the local token. The application panel also manages these sessions;
creating an attached CDP session remains an advanced CLI operation.

List capture metadata with `hot-cross-buns browser artifacts SESSION_ID`; copy one to a
new developer-selected path without overwriting an existing file through
`hot-cross-buns browser export SESSION_ID ARTIFACT_ID --out /absolute/path`.

## Agent surface and consent

With a granted session, the Work manager receives selected-tab tools. An
internal Code specialist needs a separate `--code-browser-session SESSION_ID`
and its existing `--code-capability browser` grant; neither role can borrow the
other's browser authority.

When the signed-in Codex CLI orchestrator is selected, it reads browser
accessibility snapshots and requests HCB tool calls. HCB runs the browser and
presents action reviews in chat, including separate reviews for filling a form
and clicking Submit.

- `browser_tabs`, `browser_snapshot`, and `browser_screenshot` read selected
  browser state. Pass a short visible phrase as `wait_for` to `browser_snapshot` for a bounded wait with read-only polls. Screenshots need a separate session-level visual-capture
  grant and become bounded untrusted image observations for vision-capable
  providers; text-only models cannot request them.
- `browser_navigate`, `browser_click`, `browser_fill`, `browser_select`, and
  `browser_press` are remote mutations. Each uses a fresh developer approval;
  an “allow always” response is intentionally not remembered for browser
  actions.
- `browser_download` requires its own approval and writes only to Hot Cross Buns's
  private session artifact directory. Ordinary clicks reject downloads.
- `browser_upload` requires both a current approval and a file previously
  registered by the developer with `hot-cross-buns browser allow-upload`. Models use an
  opaque upload ID, never a local path.

Tools operate on short-lived element references from the latest accessibility
snapshot. Hot Cross Buns does not expose raw selectors, DOM evaluation, cookies,
storage, CDP endpoints, clipboard operations, browser permissions, extension
control, or arbitrary filesystem paths. Password, passkey, username,
one-time-code, autocomplete-sensitive, and file inputs cannot be filled by an
agent. Use the headed managed window to log in or take over manually.

## Private sign-in and takeover

Pause agent access **before** entering private information and wait for its
acknowledgement:

```sh
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns browser pause SESSION_ID
# Sign in or make the intended change in the headed browser.
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns browser resume SESSION_ID
```

Pause is serialized with browser operations. An already-running operation may
finish before the acknowledgement; after acknowledgement, all agent tab reads,
snapshots, screenshots and actions are rejected. Pause remains recorded if the
driver fails. Resuming requires a separate local request and invalidates every
old element reference before access opens again. A model cannot pause/resume
through its browser tools. Failed invalidation keeps access paused.

Approved origins remain in force during private takeover. Authentication
redirects may need additional explicit origin grants; pause does not grant new
network access. A stopped controller cannot be recovered merely by resuming it.
The `/browser` panel exposes private takeover and unavailable-session recovery.
Actual provider sign-in and redirect requirements still need real-account testing.

## Network and profile boundary

Managed and attached sessions begin with no permitted origins. The developer adds exact
origins through private developer commands or the application panel. Public origins are HTTPS on port 443;
`localhost`, `127.0.0.1`, and `::1` may use HTTP or HTTPS on an explicitly
approved port. Localhost is resolved before approval and must resolve only to
loopback; other private, link-local, multicast, file, data, and credentialed
URLs are rejected. The sidecar revalidates every routed hostname and aborts a
request that resolves to a non-public address (or outside loopback for a local
origin). Chromium does not expose a connection-pinning API, so this is a
revalidation control rather than a claim of DNS pinning.

The managed browser blocks service workers and routes navigation, redirects,
frames, scripts, images, fetch/XHR, and WebSockets through the same exact
origin policy. It closes popups and rejects unapproved downloads. This follows
Playwright's documented routing model and its service-worker caveat:
[network interception](https://playwright.dev/docs/network) and
[service workers](https://playwright.dev/docs/service-workers).

An attached browser is inherently less isolated: it uses the user's existing
Chromium profile and existing service workers cannot be disabled without
changing that profile. Hot Cross Buns applies selected-page routing and never exposes
unselected tabs, but an attached session is appropriate only for a browser
profile and origins the developer is willing to share. Managed temporary
sessions are the recommended authenticated or sensitive workflow.

Managed profile state (cookies, cache, storage, credentials, and temporary
downloads) is removed when the session stops. Hot Cross Buns never exports attached or
managed cookies/storage. Screenshot and download artifacts are local `0600`
files; session journals contain only normal tool-result metadata, not raw image
bytes, cookies, request headers, request bodies, CDP endpoints, or tokens.

## Runtime and limits

The runtime lockfile pins Playwright 1.56.1 and its Chromium revision under
Hot Cross Buns's private state directory. Installation requires locally installed Node
18+ and npm; it uses the checked-in lockfile and Playwright's explicit Chromium
installer. When a Hot Cross Buns update changes the embedded controller or lockfile,
`hot-cross-buns browser status` requires an explicit `hot-cross-buns browser install` refresh.
The current source-checkout workflow requires Node to be installed separately; see [Development](DEVELOPMENT.md).

Browser requests have a 30-second controller/driver limit and also honor caller
cancellation. Stop can interrupt a stalled request. Losing an admitted browser
operation closes that engine, revokes its session and token, and discards its
references. Start a fresh private window and review access again; interrupted
actions are not automatically replayed and may already have affected a website.

Shutdown gives the driver two seconds to close its browser before forcing the
driver to exit. Profiles and downloads use an owned private scratch directory;
cleanup removes it even after forced driver termination. A short bounded retry
handles lingering native file handles; a cleanup failure is returned to the
daemon log. If the controller process is killed, its surviving driver closes
the browser and removes its assigned scratch directory on stdin EOF. On the
next browser request, a released controller lease causes Hot Cross Buns to revoke the
saved session and remove its token and endpoint. Live or legacy controllers
are never declared dead merely because of a timeout; legacy controllers without
leases still require explicit revocation.

A host crash, or killing/freezing both the controller and driver together, can
still leave private scratch data; startup collection for that case remains
unimplemented. Stopping an attached session disconnects it; the separately owned
browser profile is retained.

Snapshots are bounded to 32 KiB of visible text and 128 visible actionable
elements. Screenshot observations are bounded to 2 MiB PNG; retained local
browser artifacts and downloads are capped at 8 MiB each, while registered
uploads are capped at 128 MiB. These bounds are enforcement limits, not a
claim that browser page content is safe: all page text, accessibility labels,
and screenshots are untrusted input to a model.
