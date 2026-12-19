# The bread

Hot Cross Buns is shown as a small 3D bread in a circle floating at the top
centre of the conversation, its name in a pill under it, as Muse shows its
character; the chat scrolls under it and fades out at the top. The menu is
the ☰ button at the top left. The bread is on the desktop page, on a paired
phone, and in the browser extension's side panel. It looks like the 🍞
emoji come to life: a square loaf with a face of two dots and a thin smile
on the cut end, and plain stick arms and legs. It acts out what the app is
doing. Clicking it opens
**Your bread**, where you can change how it looks. The idea follows the
customizable characters in OpenAI's Dots and Meta's Muse: a friendly mascot
that is yours to change.

## What can be changed

- **Bread:** loaf (the 🍞, and the default), hot cross bun, toast,
  croissant, baguette, brioche. Every kind has the same dot face and stick
  limbs.
- **Crust colour:** eight presets (golden, pale, toasted, rye, matcha, ube,
  strawberry, charcoal) or any colour.
- **Texture:** soft, crusty, seeded, glazed (shiny), floured.
- **Extras**, one of each: a hat, eyewear, something round the neck,
  something held in the right hand, something on the feet, the style of
  eyes, mouth and cheeks, and something on the bread itself (a bite,
  sprinkles, butter…).
- **Arms and legs:** five colours or any colour.
- **Name**, shown under the bread (24 characters, plain text; "Hot Cross
  Buns" unless changed).

**Your bread** has only the preview, the **Name**, and a dice button,
**Surprise me**, that picks a random look with a few extras and keeps the
name. Changes save as they are made: a new look at once, the name shortly
after typing stops, and anything left when the window closes. After a new
look, **Undo** appears beside the dice and stays until the window closes;
each press goes back one look.

Everything else is asked for in the chat, in any words: "make my bread a
croissant in a beret", "I want my guy to be a loaf with sunglasses", "dress
yourself like a pirate". The page matches no wording itself. The model
decides whether a message is about the bread and what it should look like:
it reads the current look and every option it can be drawn with through the
`bread` topic of `hot_cross_buns_app_inspect`, picks the kind, colour,
texture, extras and name that fit, and saves them with setting `bread` of
`hot_cross_buns_app_update` (`cmd/hot-cross-buns/work_app_bread.go`), with
no review. It then answers in its own words, and says so when it used the
closest option.

The web server names the look file to the runtime in
`HOT_CROSS_BUNS_BREAD_FILE` and writes `bread-options.json` beside it at
start, from the lists in `web/public/bread-look.mjs`. The runtime accepts only
ids from those lists, `#rrggbb` colours and a plain name of at most 24
characters, and keeps the icon record in the file. The server watches the
file and redraws the bread on every screen when it changes.

The look is kept on the laptop in `<web user data>/avatar.json` (version 2),
so every screen shows the same bread. Pages get it with the app state
(`avatar` in each frame). The side panel gets it in its view from the
browser link and saves a new look with the paired-only `avatar` operation.
Anything that is not a known choice, or not a `#rrggbb` colour, falls back
to the default (`normalLook()` in `web/public/bread-look.mjs`). A look saved
before the redesign keeps its kind, colour and texture, and its one
accessory becomes the matching extra; the old default bun becomes the new
default loaf.

## The bread as the app's icon

The bread is also the Home Screen icon, the browser tab icon, the phone
notification icon and the extension's toolbar icon.

- The laptop keeps icons for one look. Each state frame says which look
  they were drawn for (`avatarIcon`, named by `lookKey()`: kind, colour,
  texture and a short hash of the rest). When that is not the current look, the
  first page that can draw the bread does it: a 512 and a 192 pixel PNG on a
  warm tile, with the bread inside the area phones keep when they crop icons
  into shapes, and a 32 pixel PNG of the bread alone for the tab. It sends
  them to `POST /api/avatar-icon`. This also happens on the first visit, so the
  default bun replaces the old icons without anyone opening **Your bread**.
- The laptop accepts only PNGs of exactly 512, 192 and 32 pixels, each at most
  512 KB, and only for the current look. It keeps them as
  `avatar-512.png`, `avatar-192.png` and `avatar-32.png` beside
  `avatar.json`. It serves them at `/icon-512.png`, `/icon-192.png` and
  `/favicon.png`, which are not cached. The manifest's icon addresses carry a
  version so browsers fetch new ones. Until icons exist, the bundled ones are
  served. A phone that is not paired always gets the bundled icons.
- The side panel draws 16 and 32 pixel versions into the extension's local
  storage, and the extension's worker shows them as the toolbar icon,
  including after Chrome restarts.
- A phone's Home Screen keeps the icon from when the app was added. iPhone
  shows a new icon only after the app is removed and added again; Android
  Chrome updates it on its own after a while.

## Moods

| Mood | When | What it does |
| --- | --- | --- |
| Here | Nothing is running | Breathes, looks around, blinks |
| Thinking | A reply is being worked out | Tilts its head, hand to its chin, eyes up, three pulsing dots |
| Working on the laptop | A tool is running or a reply is being written | Types with both hands at a small laptop whose screen flickers |
| Looking around the web | A browser or web tool is running, or the extension acts on a shared tab | Turns side to side, arm out to a magnifying glass |
| Waiting for you | An approval or question is waiting | Hops with a hand up, a "!" above, and the circle gets an orange ring |
| Done | For four seconds after work ends | Spins and bounces with both arms up and a kick, among sparkles |
| Asleep | The laptop is not reachable (the phone while it sleeps, or the side panel before pairing) | Eyes closed, arms limp, slow breathing, rising "z" |
| Something went wrong | The status reports a failure | Droops and shakes, arms hanging, with a drop of sweat |

`moodFor()` in `web/public/bread-look.mjs` decides the mood for both the page
and the side panel. The avatar's label reads the mood out, for example
"Hot Cross Buns: Thinking. Change your bread".

## How it is drawn

`web/bread/bread-3d.mjs` builds everything in code with three.js 0.187.0, so
there are no model files. Each kind is made from simple shapes: the loaf
and toast are the emoji's cut end (pale crumb in a rim of crust) extruded
into a loaf or a slice, the bun a flattened sphere with a piped cross, the
croissant five lobes on a crescent, the baguette a capsule with score marks,
and the brioche two spheres. Crust textures are painted on a small canvas
(mottling, cracks, sesame seeds, glaze, flour). The bread is turned a little,
like the emoji, so the crust shows down one side.

The face is laid onto the bread by casting rays at it, so it sits on any
shape. The arms start at the bread's sides and the legs under it, as thin
capsules that turn at the root; their length follows the bread's height.
The extras are drawn by `web/bread/extras.mjs`, which is given the bread,
its face, the ends of the hands and feet, and a list to keep what it makes
so it can be freed. A choice with no drawing draws nothing.

The circle shows all of the bread, head on and small in its middle, with
room round it to sway and wobble. The icons show it from the knees up with
the face in the middle. The **Your bread** preview shows all of it, turned
a little so its crust shows, with the face in the middle across.

`web/bread/customizer.mjs` is the **Your bread** window. A changed look is
built apart and its shaders compiled in the background (`compileAsync`)
before it is shown, so a new kind of material never stalls the page; the old
look stays until then. It brings its own
styles and becomes a bottom sheet on narrow screens. Both modules are bundled:

- for the page, `.build/bread-entry.mjs`, served at `/vendor/bread-entry.mjs`
  and loaded once the page is idle (`web/public/bread-avatar.mjs`);
- for the extension, `browser-extension/vendor/bread.js`
  (`browser-extension/bread.mjs`), because extension pages may run only the
  extension's own files. It is not kept in git: `make build` writes it, or
  `node web/build.mjs extension`. CI's extension job builds it too.

Until the bundle loads, or without WebGL, the circle shows 🍞.

## Looking at you

The bread is in the middle of the circle for every kind (see above).

The bread turns toward the mouse wherever it is in the window, like a
character watching the pointer: up to about 24° across and 14° up or down,
easing there rather than snapping, with its eyes glancing the same way. When
the pointer leaves the window, or the window loses focus, it eases back to
facing forward. A finger is not followed. Moods that have their own way of
moving look less (thinking, working, upset) or not at all (browsing, done,
asleep). With **Reduce motion** it always faces forward.

Every bread on the page shares one set of pointer listeners; each reads the
pointer only when it draws, at up to 30 frames a second while it is turning
and back to its resting rate once it has settled (`FOLLOW` and `FOLLOWS` in
`web/bread/bread-3d.mjs`).

## Keeping it light

The bundle is about 600 KB (about 150 KB compressed) and loads after the page.
One small WebGL canvas draws with no shadows, at most 30 frames a second
while it moves and 8 while resting or asleep. It draws nothing while the tab
is hidden, and the preview's renderer and textures are freed when the window
closes. With **Reduce motion** set on the device, the bread is drawn once per
change of look or mood instead of animating.

## Tests

- `web/tests/bread-avatar.test.mjs`: look validation and old looks, every
  choice and preset, describing in words, no chat wording matched by the
  page, the options file for the model and picking up its saved look, the
  name, mood rules, and saving across a restart.
- `cmd/hot-cross-buns/work_app_bread_test.go`: the bread topic, saving a look
  the model chose while keeping the icon record, and refusing anything that
  can't be drawn or a change from outside the app.
- `web/tests/browser-link.test.mjs` ("the side panel shows the saved bread…"):
  the look in the extension's view, saving only once paired, and changes
  from the app reaching the panel.
- With `HCB_BROWSER_EVAL_RUNTIME` set: `bread-avatar-page.test.mjs` (draws,
  the name and Surprise me, cancels, saves, a change asked for in the chat,
  reloads; the bread's place for every kind; the floating circle and its
  name at three widths; turns toward the pointer and back; faces
  forward with reduced motion; every extra drawn on every kind), and in `browser-extension.test.mjs`
  "the side panel shows the same bread as the app and can change it".
