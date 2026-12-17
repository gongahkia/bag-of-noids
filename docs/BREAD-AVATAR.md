# The bread

Hot Cross Buns is shown as a small 3D bread in a circle at the top left of
the app: on the desktop page, on a paired phone, and in the browser
extension's side panel. It acts out what the app is doing. Clicking it opens
**Your bread**, where you can change how it looks. The idea follows the
customizable characters in OpenAI's Dots and Meta's Muse: a friendly mascot
that is yours to change.

## What can be changed

- **Bread:** hot cross bun, tin loaf, toast, croissant, baguette, brioche.
- **Crust colour:** eight presets (golden, pale, toasted, rye, matcha, ube,
  strawberry, charcoal) or any colour.
- **Texture:** soft, crusty, seeded, glazed (shiny), floured.
- **Accessory:** none, glasses, beret, chef's hat, bow tie.

**Try a mood** in the same window plays each animation without saving
anything. **Save** keeps the look; **Cancel** or Escape discards it.

The look is kept on the laptop in `<web user data>/avatar.json`, so every
screen shows the same bread. Pages get it with the app state (`avatar` in
each frame). The side panel gets it in its view from the browser link and
saves a new look with the paired-only `avatar` operation. Anything that is not
a known kind, texture or accessory, or not a `#rrggbb` colour, falls back to
the default (`web/public/bread-look.mjs`).

## The bread as the app's icon

The bread is also the Home Screen icon, the browser tab icon, the phone
notification icon and the extension's toolbar icon.

- The laptop keeps icons for one look. Each state frame says which look
  they were drawn for (`avatarIcon`). When that is not the current look, the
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
| Thinking | A reply is being worked out | Tilts its head, eyes up, three pulsing dots |
| Working on the laptop | A tool is running or a reply is being written | Types at a small laptop whose screen flickers |
| Looking around the web | A browser or web tool is running, or the extension acts on a shared tab | Turns side to side with a magnifying glass |
| Waiting for you | An approval or question is waiting | Hops, with a "!" above, and the circle gets an orange ring |
| Done | For four seconds after work ends | Spins and bounces among sparkles |
| Asleep | The laptop is not reachable (the phone while it sleeps, or the side panel before pairing) | Eyes closed, slow breathing, rising "z" |
| Something went wrong | The status reports a failure | Droops and shakes, with a drop of sweat |

`moodFor()` in `web/public/bread-look.mjs` decides the mood for both the page
and the side panel. The avatar's label reads the mood out, for example
"Hot Cross Buns: Thinking. Change your bread".

## How it is drawn

`web/bread/bread-3d.mjs` builds everything in code with three.js 0.187.0, so
there are no model files. Each kind is made from simple shapes: a flattened
sphere with a piped cross for the bun, a rounded and domed box for the loaf,
an extruded slice with crumb faces for toast, five lobes on a crescent for the
croissant, a capsule with score marks for the baguette, and two spheres for
the brioche. Textures are painted on a small canvas (crust mottling, cracks,
sesame seeds, glaze, flour). The face and accessories are placed on the
bread's surface by casting rays at it. Each bread is fitted to the circle
whatever its shape.

`web/bread/customizer.mjs` is the **Your bread** window. It brings its own
styles and becomes a bottom sheet on narrow screens. Both modules are bundled:

- for the page, `.build/bread-entry.mjs`, served at `/vendor/bread-entry.mjs`
  and loaded once the page is idle (`web/public/bread-avatar.mjs`);
- for the extension, `browser-extension/vendor/bread.js`
  (`browser-extension/bread.mjs`), because extension pages may run only the
  extension's own files. It is not kept in git: `make build` writes it, or
  `node web/build.mjs extension`. CI's extension job builds it too.

Until the bundle loads, or without WebGL, the circle shows 🍞.

## Looking at you

On screen the bread is framed around its face: the face sits at the middle
of the circle and of the **Your bread** preview, for every kind, and the
bread is fitted around it. (Icons still centre the whole bread.)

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

- `web/tests/bread-avatar.test.mjs`: look validation, mood rules, and saving
  across a restart.
- `web/tests/browser-link.test.mjs` ("the side panel shows the saved bread…"):
  the look in the extension's view, saving only once paired, and changes
  from the app reaching the panel.
- With `HCB_BROWSER_EVAL_RUNTIME` set: `bread-avatar-page.test.mjs` (draws,
  customizes, cancels, saves, reloads; turns toward the pointer and back;
  faces forward with reduced motion), and in `browser-extension.test.mjs`
  "the side panel shows the same bread as the app and can change it".
