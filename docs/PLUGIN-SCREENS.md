# Plugin screens

A plugin can add pages and buttons to Hot Cross Buns. Its author writes only
the logic. The app draws the result with its own components, so every plugin
looks like the rest of the app.

## Compared with Pi

A Pi extension is TypeScript that runs inside Pi with the person's full
permissions. It can replace the input editor, the header and the footer, draw
its own components, and listen to or block most events. Pi Roam's articles
describe plugins the agent writes mid-chat, and HTML widgets shown in a
sandboxed frame; they don't say how far plugins can change its own screens.

Ours is narrower on purpose:

| | Pi | Hot Cross Buns |
|---|---|---|
| Runs | in the app's process, full access | in the plugin sandbox, declared access only |
| Screens | any component | the fixed set below |
| Message box | can be replaced | a button can read and rewrite the draft |
| Replies | custom drawing | a button under each reply |
| Events | about 40, some can block | the person's own presses, and scheduled checks |
| Install | load the file | review of the exact code, pinned by hash |

## Where a plugin can appear

- **Page:** listed in the ☰ menu and the command palette. At most 3.
- **Composer button:** in the message box. It gets the draft and may send back
  a new one, with Undo. It never sends a message. Two plugin buttons show in
  the box; the rest stay in the command palette.
- **Reply button:** under each of the app's replies. It gets that reply's text.

At most 4 buttons per plugin.

## Manifest

```json
{
  "pages": [{"name": "list", "title": "Packing list", "icon": "list-checks", "tool": "screen"}],
  "buttons": [{"name": "tidy", "label": "Tidy my message", "icon": "pencil", "place": "composer", "tool": "screen"}],
  "tools": [{"name": "screen", "description": "Draws the list.", "command": ["tools/screen.py"], "screen": true}]
}
```

A tool with `screen: true` takes no parameters of its own. The app sends:

| Field | Meaning |
|---|---|
| `event` | `open` (draw the page), `change` (a switch, choice or field) or `press` (a button) |
| `name` | the page or button |
| `item`, `value` | the control's id and what it now says |
| `draft` or `reply` | only for a composer or reply button |

`settings` and `data_dir` arrive as for any other tool. The assistant is not
offered screen tools.

## The answer

`{"message"?, "page"?: {"note"?, "sections": [{"title"?, "note"?, "items": []}]}, "draft"?, "cards"?}`

| Item | Needs | Also takes |
|---|---|---|
| `text` | `body` (Markdown) | |
| `row` | `title` | `detail`, `icon`, `value`, `status` (`on`, `off`, `warn`), `tone` (`done`, `danger`) |
| `button` | `id`, `title` | `detail`, `icon`, `tone` (`danger`), `confirm` |
| `switch` | `id`, `title`, `on` | `detail`, `icon` |
| `choice` | `id`, `title`, `choices`, `value` | `detail`, `icon` |
| `field` | `id`, `title` | `detail`, `value`, `hint` |
| `card` | `title` | `detail`, `body` (Markdown) |
| `progress` | `title`, `amount` (0 to 1) | `detail` |
| `table` | `columns`, `rows` | |

Controls save by themselves. After a change the tool returns the whole page
again. An unknown item, field or icon is refused with a message saying what to
change. A page has at most 12 sections and 60 items.

## Safety

- Opening a page or pressing a control is the person's go-ahead, so nothing
  asks again. The install review says this, and says which text a button gets.
- Each press names the exact version it was shown for. A changed plugin must be
  opened again.
- Failures go to Settings → Plugins without the draft or reply text, so the
  assistant can repair the plugin.
- Presses run one at a time per plugin, so two can't overwrite each other's
  saved data.

## Not included

Replacing the message box, changing how replies are drawn, themes, and code
that runs by itself on every message. The last would hand a plugin the whole
conversation without a press, so it needs its own switch first.
