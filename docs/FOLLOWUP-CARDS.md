# Follow-up cards

The "N things to follow up on while you're here" message draws every
follow-up kind (setup steps, things that need you, due and blocked items,
late checks) with one card, `web/public/card.mjs`. Kinds differ only by data;
`followupView` in `web/public/followup-card.mjs` maps an item to it.

| Piece | Source | Notes |
| --- | --- | --- |
| Eyebrow | item `section` | Uppercase, muted (`--muted`) |
| Title | item `title` | Plain text |
| Body | item `body`, else `detail` | Markdown through `prose` (marked + DOMPurify) without previews; Markdown pictures become their alt text. Bodies over 160 characters, or with lists or paragraphs, fold to two lines behind More/Less. `detail` stays one line of at most 240 characters (Go `concise`) because terminal views print it inline; `body` (`OverviewItem.Body`, at most 1200 characters, line breaks kept) is the update's summary plus its next step, set when there is more to show than `detail`. |
| Image | item `image` | Optional 40 px same-origin picture; removed on load error |
| Actions | up to three | First is the primary (`secondary` button), the rest `quiet` |
| Extra | optional node | The "That's wrong…" correction form |

The card reuses the page tokens (`--line`, `--wash`, `--paper`, `--muted`)
and button classes; its styles are the `.info-card*` rules in `style.css`.

## Pictures

A follow-up's picture is a reference, never an address the page loads:

- `brand:<id>`: a logo from `internal/branding/catalog.json`, served from
  `/brands/`.
- an `https` address of a PNG, JPEG, GIF or WebP picture. The web server
  (`web/followup-images.mjs`) fetches it once without cookies, referrer or
  redirects, only from public addresses (checked at connect time), keeps it
  only if its bytes are one of those types and at most 512 KB, and serves the
  kept copy at `/api/followup-image/<sha256>`. A failed address is retried
  after six hours. Otherwise the card has no picture.

References come from:

- a scheduled check's result: `FollowupImageGuidance`
  (`internal/workrun/followup_image.go`) asks for an `Image: <reference>`
  line when a well-known company, product or place is the subject. Noids takes
  the line out of the result (`inbox.TakeImage`) and keeps the reference on
  the update (`inbox.Entry.Image`, `jobs.Attempt.Image`).
- a chat that proposes a goal or check: `FollowupNamingGuidance` asks it to
  spell a company or product the usual way in the title, so the logo below
  applies. A chat never adds a picture itself.
- the overview (`OverviewItem.Image`): an update's own reference, or the
  catalog logo of a brand the title plainly names (`branding.Mentioned`,
  whole words with exact capitals and only distinctive names such as NVIDIA
  or GitHub).
- setup steps that concern Google (`web/setup-checklist.mjs`).
