# Phone access

The web app can be used from a phone over a private network. Nothing is
reachable from the internet, and the separate `companion/` server is not
needed.

## How it works

- **Settings → Devices → Allow phone access** starts a
  second listener on `127.0.0.1:4318` (`web/phone.mjs`). It is off by default.
  The choice is saved in `<web user data>/phone-access.json` and restored on
  start.
- That listener serves the same app, but every request needs a paired-device
  cookie. Without one, pages redirect to `/pair`, and API calls answer 401.
- **Pair a phone** shows an 8-character one-time code. It:
  - expires after 10 minutes;
  - stops working after 5 wrong tries;
  - works only once.

  Pairing sets an `HttpOnly; SameSite=Strict` cookie (`Secure` over HTTPS) that
  lasts a year. Only a SHA-256 hash of the device token is stored.
- Each device remembers the origin it paired from. Later POSTs must come from
  that origin, so the design does not depend on how a proxy rewrites `Host`.
- The device list shows each name and when it was last used, with **Remove**.
  Turning phone access off blocks every paired device until it is turned back
  on.
- **Laptop only:** the phone cannot manage phone access, the background
  service, desktop notifications or a backend reconnect, and it never receives
  the signed `/events/*` hooks. Settings hides those controls on the phone.

## Set up with Tailscale

1. Install Tailscale on the laptop and the phone and sign in to both with the
   same account.
2. On the laptop:

   ```sh
   tailscale serve --bg 4318
   ```

   This gives the laptop a private HTTPS address such as
   `https://laptop.tailnet-name.ts.net` that only your tailnet can reach. Do
   not use `tailscale funnel`, which is public.
3. In Bag of Noids on the laptop, turn on **Allow phone access** and choose
   **Pair a phone**.
4. On the phone, open the `https://….ts.net` address, enter the code and a name.
5. Optional: on iOS use Share → Add to Home Screen, and on Android use Install
   app.

For the phone to reach Bag of Noids while the app window is closed, also turn
on **Run in the background** (see [BACKGROUND-SERVICE.md](BACKGROUND-SERVICE.md)).

Any other HTTPS reverse proxy that only your devices can reach works the same
way; point it at `http://127.0.0.1:4318`.

## Notifications on the phone

Once paired, the phone can turn on **Settings → This device → Notifications on
this phone**. It then gets a notification when a task finishes or an action
needs review. On iPhone this works only from the Home Screen app (iOS 16.4 or
later).

- **How it is sent:** standard Web Push (`web/push.mjs`). The laptop encrypts
  each message for the phone (RFC 8291) and signs it with its own VAPID key
  (RFC 8292). The key is kept in `<web user data>/phone-push-key.json`. The
  browser's push service (Apple, Google, Mozilla or Microsoft) only relays the
  ciphertext.
- **Endpoints:** only those push services' HTTPS endpoints are accepted, so a
  paired device cannot make the laptop post anywhere else. An expired
  subscription is dropped.
- **When it is quiet:** the service worker (`web/public/sw.js`) shows nothing
  while the app is open and focused on the phone.
- **Settings it follows:** the laptop's own Notifications setting. Turning
  phone access off stops all pushes.
- **Scheduled jobs:** when the background supervisor delivers a job update,
  it also writes it to `<state>/bag-of-noids/phone-outbox.json` (the latest
  50 updates). Only the web host listening for phones checks that file.
  It skips existing entries on first use and when phone access is turned
  back on. After each push attempt, it saves the sequence and update ID
  in `<web user data>/phone-outbox-cursor.json`. The ID lets
  it recognize a recreated outbox that reuses a sequence number. A clean
  shutdown finishes the current update and leaves later entries for restart.
  Delivery is best effort. A crash before saving can repeat a push, failed
  sends are not retried, and updates that leave the 50-entry window are lost
  to the phone. The supervisor checks Notifications, quiet hours and mute
  rules when the job finishes. Changing Notifications takes effect without
  restarting the supervisor unless it was started with an explicit
  `--notify` override. Desktop retries do not queue another phone update.

The app also has a web manifest and icons, so it can be added to the Home
Screen and opens without browser chrome.

**Tapping a notification** opens what it is about: a finished task opens
its chat (even one that has left the open-chat list), a review opens its
chat with the review in view, and a scheduled update opens that update.
Each push carries the same `#noids-notice=` address that laptop notifications
use, with the laptop's profile ID. The page refuses an address from another
profile. When the app is already open, the service worker brings it forward
and passes the address on. Android also shows **Review** or **Open chat**
buttons on the notification.

## Sharing into the app and photos

**From another app (Android).** Once Bag of Noids is on the Home Screen,
it appears in the Share sheet. The manifest's `share_target` posts the
shared title, text, link and files (up to 12 files and 24 MB) to `/share`.
The service worker answers that post itself: it keeps the share in the
phone's own browser storage (`hcb-share` in IndexedDB) and opens the app.
The page then puts the text at the end of the current chat's draft and
attaches the files (`web/public/share-inbox.mjs`). If the laptop is not
reachable, the share waits until it is. A share is taken once and then
deleted. iPhone Safari does not offer web apps in the Share sheet.

**From another app (iPhone), with a Shortcut.** Since iPhone web apps are not
in the Share sheet, an Apple Shortcut posts to the phone listener instead.

1. On the laptop, open **Settings › Devices**, open the paired iPhone's row
   and choose **Make a share key**. The key (it starts `hcbs_`) is shown once; copy
   it. Only its hash is kept in `phone-access.json`, and nothing logs it.
2. On the iPhone, make a Shortcut and turn on **Show in Share Sheet**,
   receiving Text, URLs and Images.
3. Add **Get Contents of URL**: URL `https://<your Tailscale name>.ts.net/api/share`,
   method POST, header `Authorization` = `Bearer <the key>`.
   - For text and links, set Request Body to JSON with a `text` field (the
     Shortcut Input) and, if wanted, a `url` field.
   - For a photo, set Request Body to File (the Shortcut Input). Its own
     content type is used; add `?name=Photo.jpg` to the URL to name it.
4. Optionally add **Show Notification** with the result; the reply is
   `{"added":"text"|"file","chat":"<chat title>"}`.

The shared text goes at the end of the draft of the chat open on the laptop
(after a blank line), or the file is attached to it, with the usual limits
(12 files, 16 MiB; 128 KiB of draft text). Nothing is sent: the draft waits
for you. An open page adds the text to whatever is typed there, even if not
yet saved. **Keep unsent drafts** must be on, as for other captures. Only web
links (`http`, `https`) are accepted in `url`.

The key works for `POST /api/share` on the phone listener and nothing else:
it does not open the app, the event stream or any action, and the laptop's
own listener has no share endpoint. The phone's sign-in cookie does not work
for sharing either. **New share key** replaces the old key; **Stop sharing**
turns it off, as do removing the device and switching phone access off.
Settings shows when the key was last used.

**Camera and photos.** On a touch screen the composer has a camera button,
which opens the camera. The attach button's picker already offers the photo
library. Before upload, a photo over the 4 MiB image limit, or in a format
uploads do not take (such as HEIC), is redrawn as a JPEG of at most 2,560
pixels on its long side (`web/public/photo-resize.mjs`). Smaller PNG, JPEG
and WebP images are sent unchanged.

## Follow-ups in the main chat

When a page connects, the host reads the local overview
(`bag-of-noids overview --json`, at most every ten minutes) and raises up to
four items as a Bag of Noids message at the end of the main chat: what
needs you, steps that are due, blocked work and late checks
(`web/followups.mjs`, `web/public/followup-card.mjs`). No model is called.
**Ask about this** starts a message about the item in the composer.
**Dismiss** drops an item while it stays the same. Those are the only two
buttons. The rest is said in the chat: the cards on screen go to the model with
each main-chat message, so "nah" dismisses the card it answers and "not now" puts
it off for 20 hours (`web/card-answers.mjs`, `cmd/bag-of-noids/followup_cards.go`).
The model decides which card is meant; only a card still on screen can go, and an
answer never approves anything. This is saved in `<web user data>/followups.json`.
Task chats never show follow-ups.

The laptop also checks every ten minutes on its own, so a new item appears in
an open page without a reload. A paired phone with notifications on gets
**one** notification per check that finds new items (for one item: its
section and title; for several: "N new follow-ups" and their titles).
Tapping it opens the main chat (returning from a task chat if needed) and
scrolls to the card (`/#noids-followups`). It stays quiet otherwise:

- the first check after setting up only learns what is already pending;
- an item is announced once, and that is remembered across restarts (the IDs
  are kept in `followups.json` next to what was put off);
- items put off are not announced;
- an item that goes away and later returns counts as new.

`web/tests/followups.test.mjs` covers these rules,
`web/tests/followups-push.test.mjs` checks the push from a running laptop with
no page open, and `web/tests/followups-page.test.mjs` checks that a new item
appears without a reload and that the notification's address opens the main
chat at the card.

## The same draft on the laptop and the phone

When the laptop page and the phone page are open on the same chat, what is
typed in either box appears in the other within moments (measured 17
December 2026 in the two-device test: about 150 ms after the last
keystroke), together with attachments, a quoted response and a reply to a
task. Both can type at once: each page sends its typing in short batches
with the version of the draft it started from, and the laptop merges a save
made from an older version with what arrived meanwhile, so neither side's
typing is lost (edits at the same place keep both, the sender's first). The
caret and selection stay where they were when the other device changes text
before them. A phone that lost the laptop keeps typing; when it is back, it
catches up and the two drafts are merged. Sending from one device clears the
other's box, keeping only what was typed there after the sent text.
Corrections to a proposal stay on the page that started them.

The merge is in `web/public/draft-merge.mjs` (shared by the server and the
pages); `tests/draft-merge.test.mjs` covers it and
`tests/draft-sync-page.test.mjs` runs a laptop page and a phone page as two
contexts of one Chromium.

## Voice on the phone

Checked 17 December 2026: the phone page already has the same microphone
button as the laptop. A recording made on the phone is sent through the
phone listener to the laptop's own transcription (local Whisper, the same
model and settings as on the laptop; nothing extra is downloaded to the
phone), and the text lands in the draft. Replies are read aloud with the
phone browser's own voice (speech synthesis), so no key is needed;
ElevenLabs live conversation, when set up in Settings › Voice on the
laptop, works the same way. The microphone needs the private HTTPS address
(`tailscale serve`), which phone access already requires. Turn
transcription on in Settings › Voice first. `tests/phone-voice.test.mjs`
checks that a paired phone's recording reaches the laptop's transcription
and that an unpaired one is refused.

## While the laptop sleeps

A paired phone keeps two things in its own browser storage: the last app
state it received (IndexedDB, written at most every three seconds, capped at
4 MB) and a copy of the page's own files (the service worker's cache, never
`/api/` data). If the laptop does not answer within a few seconds, the phone
opens from that copy and shows the saved chats read-only, with the time they
were saved. When the laptop answers that the phone is no longer paired, the
phone deletes both. The laptop's own page, on the loopback address, keeps
neither.

### Writing while the laptop sleeps

The message box stays open on a phone while the laptop is unreachable (or the
saved copy is showing); the send button reads **Send when your laptop
wakes**. Messages written then wait in the phone's own browser storage
(IndexedDB `noids-send-later`, at most 20, text only) and appear above the box
as **Waiting to send**. Nothing reaches the laptop until it answers.

- **When they go out.** Once the page is connected again, waiting messages
  for the chat on screen are sent one by one, in the order written, through
  the ordinary send path. This needs the page to be open: iPhone browsers
  have no background sending, so opening (or reopening) Bag of Noids after
  the laptop wakes is what sends them.
- **Never twice.** Each message keeps the ID it was given when written. While
  it runs, the laptop takes a repeat of a recent ID (the last 64) as the same
  message and does not send it again, and a message is removed from the phone
  as soon as the laptop confirms it. If the
  page closed while a message was being sent, it shows **Not sent** with a
  note that it may already be in the chat and waits for **Send again** or
  **Remove**; it is never resent on its own.
- **Not stepping on other work.** A message waits (**Sending soon**) while
  another message is unconfirmed, and is not sent into a draft that holds
  attachments, a quote, a correction or a task reply. If the box already has
  text, it is marked **Not sent** and asks you to send or clear that text
  first.
- **Another chat.** A message written in a chat that is not the one open on
  the laptop shows **Waiting for <chat>** and an **Open that chat** button;
  the laptop's open chat is not switched by itself.
- **Noticing the laptop has gone.** A laptop that sleeps mid-connection often
  leaves the stream open and silent. The laptop sends something at least
  every 25 seconds, so a stream silent for 45 seconds counts as lost
  (`web/public/live-events.mjs`). Losing the phone's network drops the stream
  at once, and getting it back reconnects at once.

Unpairing deletes waiting messages along with the saved state.

`web/tests/phone-offline.test.mjs` checks the saved state and page copy in
Chromium when `NOIDS_BROWSER_EVAL_RUNTIME` is set.
`web/tests/send-later-page.test.mjs` pairs Chromium as a phone (at
`phone.localhost`, which browsers resolve to loopback; pairing accepts
`http://*.localhost` for that reason) and checks that two messages written
while the laptop's API is refused go out once each, in order, after it
answers, and survive a reload; and that a message caught mid-send is not
resent. `web/tests/send-later.test.mjs` and `web/tests/live-events.test.mjs`
cover the rules and the stream's reconnects.

## Relation to `companion/`

`companion/` is the older, separately started server with bearer tokens and
per-device enrollment from the command line. The web app now covers its
day-to-day use: conversations, live task progress, stopping work and
approvals.

The companion's optional host-terminal (tmux) access has no web equivalent.
The companion code is left in place, so its README stays unchanged; it can be
removed once nobody needs the tmux path.

## Testing

`web/tests/push.test.mjs` decrypts a pushed message the way a browser would
and verifies the VAPID signature. The work-journeys test "a paired phone that
turned on notifications hears when a task finishes" covers subscription and
delivery; "a paired phone hears scheduled-job updates the supervisor
delivered" covers the outbox. `web/tests/phone-access.test.mjs` covers code expiry, lockout and single use,
cookie checks, cross-site rejection, the laptop-only actions, removal and
switching off. It runs against the fixture profile with `phonePort: 0`.
In Chromium, with `NOIDS_BROWSER_EVAL_RUNTIME` set, `notification-open.test.mjs`
covers opening from a notification, `phone-capture-page.test.mjs` covers a
share and a 14 MB camera photo, and `followups-page.test.mjs` covers the
follow-up card. `phone-share.test.mjs` covers share keys (hash-only storage,
replacement, stopping, removal, phone access off) and the share endpoint
(text, plain text, links, a photo, refused cookie, refused other paths);
`phone-share-page.test.mjs` covers making a key in Settings › Devices and shared text
joining unsaved typing in Chromium. A real Shortcut on an iPhone was not part
of automated testing. A real
Tailscale run needs Tailscale installed and was not part of automated testing.

Live check (2026-12-10, isolated profile): turning on phone access started the
listener on port 4318; **Pair a phone** showed a code; opening
`http://localhost:4318/` at phone size redirected to the pair page, the code
(typed in lower case) paired the device and opened the running conversation,
and Settings on the phone hid the laptop-only switches. Push could not be
checked there: the in-app browser used for the check does not support service
workers at all (a minimal test worker failed the same way), so the panel now
says what to do instead of showing the browser's error. Push delivery still
needs a check on a real phone over Tailscale.
