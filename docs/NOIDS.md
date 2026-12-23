# Noids: how they look and move

Every noid is one line: a single stroke in one colour that never leaves the
paper. Yours floats at the top centre of the conversation with its name under
it, on the desktop page, a paired phone and the extension's side panel, and acts
out what the app is doing.

## What is fixed

How noids are drawn is part of the app, not a setting. There are no pickers for
it, no plugin or setting changes it, and when someone asks for another look in
the chat, the chat says it cannot be changed (`lookFixed` in
`cmd/bag-of-noids/work_noid_line.go`). A person can change a noid's name,
purpose and instructions. Clicking the noid over the chat opens **Your noid**: a
live preview, why its line looks as it does, its name and **Save as GIF**.
Pressing the preview shows its next mood.

## Which line a noid gets

A line is a short list of points the pen passes through, with `!` for a sharp
corner. `web/public/noid-lines.mjs` explains the form and holds 33 of them: nine
that stand for nothing in particular, and 24 objects.

| Noid | Its line |
| --- | --- |
| The one over the chat | A looping knot: many threads, one helper |
| Research, Audit, Schedule | A magnifier, a checked circle, a clock |
| One a person makes | Whatever stands for its job, decided by their chat model |
| A task without a noid | One of the nine plain lines, worked out from its id |

For a noid someone makes, the model is given its name and purpose, the listed
lines and what the other noids have. It names a listed line or draws a new one,
and gives the reason, which is shown on the noid's page. The backend checks that
the points can be drawn before keeping them. The same happens again when the
purpose changes, or with **Draw again**. If no model answers, the noid keeps the
line it has; a new one starts with a plain line, so it is never lost. The colour
comes from ten that read well on the page and avoids those already in use.

## How it is drawn

`web/public/noid.mjs` draws plain SVG; there is no model file and no library.
`trace()` turns the points into 140 evenly spaced places along the stroke, and
`pose()` works out where they are at one instant of a mood. Everything in it
repeats exactly every four seconds, so any mood is also a seamless GIF
(`web/public/gif.mjs`). A live noid eases from each pose to the next, so it
melts between moods.

| Mood | When | What the line does |
| --- | --- | --- |
| Here | Nothing is running | Floats, sways, pulses, ripples or draws itself |
| Thinking | A reply is being worked out | Comes undone into loops, turning over |
| Working | A tool is running or a reply is being written | Quick ripples run along it |
| Looking around the web | A browser or web tool is running | Leans from side to side |
| Waiting for you | An approval or question is waiting | Becomes a sign with an exclamation mark, hopping |
| Done | For four seconds after work ends | Opens into a flower |
| Asleep | The laptop is not reachable | Goes slack, colour fades |
| Something went wrong | The status reports a failure | Sags, jagged, and shakes |

How it idles, the shape of its sign, its petals and which way it turns come from
the line itself, so two noids differ in every mood. It leans towards the mouse,
and is plucked as you type. One dot circles your noid for each task working in
the background. With **Reduce motion** it is drawn still.

The noid is also the Home Screen icon, tab icon, notification icon and toolbar
icon, in white on a tile of its colour: the first page that can draw it sends
PNGs to `POST /api/avatar-icon`, and the bundled icons are used until then. The
name is in `<web user data>/avatar.json`; the lines and colours are written
beside it for the backend in `look-options.json`.

The side panel runs its own copy, `browser-extension/vendor/noid.js`, written by
`make build` from `web/noid-entry.mjs`.
