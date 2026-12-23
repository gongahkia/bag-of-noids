# Noids: how they look and move

A noid is an abstract shape with eyes. Yours floats at the top centre of the
conversation with its name under it, on the desktop page, a paired phone and the
extension's side panel. It acts out what the app is doing. Each task has a noid
of its own, worked out from the task's id, so it is the same on every screen.

## What can be changed

`web/public/noid-look.mjs` holds every choice: 13 shapes, 6 finishes, 8 pairs of
eyes, 6 ways of moving, two colours (11 pairs, or any `#rrggbb`) and a name.

Clicking the noid opens **Your noid**: a live preview, its name, **Surprise me**,
**Undo** once there is something to undo, and **Save as GIF**. Pressing the
preview shows its next mood; the GIF is one loop of the mood on show. Changes
save as they are made.

Everything else is asked for in the chat, in any words. The page matches no
wording. The model reads the look and the options through topic `look` of the
in-chat settings tool and saves what it chose with setting `look`
(`cmd/bag-of-noids/work_app_look.go`), without a review.

The look is in `<web user data>/avatar.json` (version 3), with the options the
model reads beside it in `look-options.json`. The server watches the file and
redraws the noid on every screen. A bread from before the rename becomes the
default noid and keeps the name it was given.

## How it is drawn

`web/public/noid.mjs` draws plain SVG; there is no model file and no library.
`pose()` works out one instant of a mood: the outline as 96 distances from the
middle, and where the body, eyes and small orbiting dots are. Everything in it
repeats exactly every four seconds, so any mood is also a seamless GIF
(`web/public/gif.mjs`). A live noid eases from each pose to the next, which is
why it melts from one shape or mood into another.

| Mood | When | What it does |
| --- | --- | --- |
| Here | Nothing is running | Moves in its own way, blinks, glances about |
| Thinking | A reply is being worked out | Melts through several shapes, eyes up |
| Working | A tool is running or a reply is being written | Ripples quickly, eyes down |
| Looking around the web | A browser or web tool is running | Leans from side to side, sending out rings |
| Waiting for you | An approval or question is waiting | Hops, with rings |
| Done | For four seconds after work ends | Turns into a burst and a star, smiling |
| Asleep | The laptop is not reachable | Flattens, eyes shut, colour fades |
| Something went wrong | The status reports a failure | Sags and shakes |

One dot circles your noid for each task working in the background. The eyes
follow the mouse, and it wobbles as you type. With **Reduce motion** it is drawn
still. It rests while the page is hidden.

The noid is also the Home Screen icon, tab icon, notification icon and toolbar
icon: the first page that can draw the current look sends PNGs to
`POST /api/avatar-icon`, and the bundled icons are used until then.

The side panel runs its own copy, `browser-extension/vendor/noid.js`, written by
`make build` from `web/noid-entry.mjs`.
