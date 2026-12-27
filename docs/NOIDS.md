# Noids: how they look and move

Every noid is one bold thing in one colour with two eyes. Yours floats at the
top centre of the conversation with its name under it, on the desktop page, a
paired phone and the extension's side panel, and acts out what the app is doing.

## Yours becomes what you call it

The noid over the chat is a tied bag until it has a name. Then it turns into
whatever the name brings to mind: call it Breadsworth and it becomes a loaf.
Clicking it opens a live preview with the name at the top, where it can be
changed. In the chat a person can also say outright what it is ("a red fox");
that wins until they rename it. It takes the shape of the thing: a loaf is
loaf-shaped, and only something round is round.

The chat model draws it and picks the colour, the one of the app's eleven people
most connect with the thing, which takes up to a minute. Meanwhile the noid rolls
itself into a ball and runs through the colours; when the new shape is ready it
unfolds into it, body first, as its colour turns. If no model answers it goes
back to the old drawing; it is tried again when the app starts or the words
change. `web/avatar-settings.mjs` keeps the words and the drawing, and
`bag-of-noids noid-line` makes it.

## What is fixed

The bold shape, the single colour, the two eyes and how they move are part of
the app, not settings. There are no pickers for them, no plugin changes them,
and when someone asks for more in the chat, the chat says it cannot be done
(`ownLook` and `lookFixed` in `cmd/bag-of-noids/work_noid_line.go`). The noids a
person makes are drawn from their purpose; name, purpose and instructions can
be changed.

## Which shape a noid gets

A drawing is a short text: up to six filled outlines or ovals that melt into one
silhouette, up to four darker marks on top, and where the eyes are.
`web/public/noid-shapes.mjs` explains the form and holds 42 of them: nine that
stand for nothing in particular, and 33 things.

| Noid | Its shape |
| --- | --- |
| The one over the chat | A bag until it is named, then what it is called |
| Research, Audit, Schedule | A magnifying glass, a badge with a tick, an alarm clock |
| One a person makes | Whatever stands for its job, decided by their chat model |
| A plugin | Its own drawing (`work_plugin_looks.go`); one a person adds is drawn from what it does when it is installed |
| A task without a noid | One of the nine plain shapes, worked out from its id |
| A settings page, or a kind of row on one | Its own drawing (`web/public/page-noids.mjs`), the same wherever that page is named: the menu, Settings, the page's title. Asleep on an empty page, worried where something is deleted |
| An approval | What the step is about, from a set of its own that repeats none of the others (`web/public/card-noids.mjs`) |
| A question to tap | A question mark, with a small noid drawn for each answer, dozing until it is picked (`web/public/choices.mjs`) |

For a noid someone makes, the model is given its name and purpose, the listed
drawings and what the other noids have. It names a listed one or draws a new
one, and gives the reason, which is shown on the noid's page. The backend checks
that the drawing can be made before keeping it: enough body, nothing off the
page, both eyes on the shape. The same happens again when the purpose changes,
or with **Draw again**. On its page a person can also describe another thing for
it to be; the colour stays. If no model answers, the noid keeps the shape it has; a
new one starts with a plain shape, so it is never lost. The colour comes from
eleven that read well on the page and avoids those already in use.

Noids were drawn as one continuous line before. The first start after the change
draws those again (`bag-of-noids noid-line old`); until then each shows a plain
shape. Saved files and the code still say `line` and `points` for a drawing.

## How it is drawn

`web/public/noid.mjs` draws plain SVG; there is no model file and no library.
`trace()` turns every outline into 56 evenly spaced places, starting at the top,
so any shape can melt into any other. `pose()` works out one instant of a mood.
Everything in it repeats exactly every four seconds, so any mood loops without a
seam. A live noid eases from each pose to the next.

| Mood | When | What it does |
| --- | --- | --- |
| Here | Nothing is running | Floats, sways, breathes, bobs or peeks about, and blinks |
| Thinking | A reply is being worked out | Tilts its head and looks up, with thought bubbles puffing up beside it |
| Working | A tool is running or a reply is being written | Bounces quickly, eyes darting over its work |
| Looking around the web | A browser or web tool is running | Leans and looks from side to side |
| Waiting for you | An approval or question is waiting | Hops, wide eyed, with an exclamation mark |
| Done | For four seconds after work ends | Smiles and spins |
| Asleep | The laptop is not reachable | Slumps with its eyes shut, colour fades |
| Something went wrong | The status reports a failure | Shakes, then droops and looks down |

How it idles, when it blinks and which way it leans come from the drawing
itself. Its eyes follow the mouse, and it wobbles as you type. Clicked, it
smiles and hops, spins or wobbles, a different one each time. One dot circles
your noid for each task working in the background. Beside text it is drawn with
bigger eyes. With **Reduce motion** it is drawn still.

The noid is also the Home Screen icon, tab icon, notification icon and toolbar
icon, in white on a tile of its colour: the first page that can draw it sends
PNGs to `POST /api/avatar-icon`, and the bundled icons are used until then. The
name and drawing are in `<web user data>/avatar.json`; the shapes and colours are
written beside it for the backend in `look-options.json`.

The side panel runs its own copy, `browser-extension/vendor/noid.js`, written by
`make build` from `web/noid-entry.mjs`.
