# Browser app UX audit, December 2026

10 December 2026. A walk through every screen of the browser app as a
personal-assistant user would use it, at desktop width and at a 375×812
phone viewport. It ran against an isolated profile on port 4397, with
synthetic workspace notes, an OpenCode ACP agent as the chat model, and no
real chats, files or accounts.

## Fixed in this pass

| Finding | Impact | Change |
| --- | --- | --- |
| Browser or phone Back left the app when a screen (Settings, Memory, Models…) was open over the chat | High on phone: the usual way to dismiss a screen lost the app | `web/public/client.mjs` gives an open screen one history entry. Back closes the screen; closing with ✕ removes the entry. `history` in that module is the prompt history, so this uses `window.history`. |
| On phone the composer controls wrapped to three rows | High: with the status strip, the composer took about a third of the screen | `style.css` keeps the controls on one row below 600px and truncates the model name. |
| A finished task left a "Ready 52s" strip above the composer | Medium: it covered the end of the reply and repeated what the transcript shows | `task-inspector.mjs` hides the strip once a task completes. Failures, stops, approvals and pending proposals still show. |
| Sending while scrolled up left the reply out of view | Medium | Sending jumps to the latest message. |
| Settings named the chat model by its internal id | Medium | Settings uses the picker label, such as "OpenCode · big-pickle". |
| Browser access showed a command-line error next to the Install button | Medium | `browserSetupDetail` turns runtime checks into app wording. A missing runtime needs only the button. |
| Always allow listed full origins (`https://www.…`) | Low | The label shows site names; the stored rule keeps exact origins. |
| A completion check showed a green check beside "Result needs more work" | Low | Reworded to "Checked the draft answer and kept working". |
| Memory upkeep did not say how to bring an archived memory back | Low | The line always ends with how to ask in chat. |

## Checked and left as they are

- One continuous main chat with no "New chat" button. This is by design for a personal assistant.
- The approval card at phone width. Decline, Allow once and Always allow fit on one row, and the reason and the rule text stay readable.
- The Scheduled tasks popover, and the Skills and Extensions empty states.
- Escape in the model picker. An earlier report came from timers throttled by a hidden pane.

## Second pass

| Finding | Change |
| --- | --- |
| Usage read "Today, UTC", so "Today" showed 0 until 08:00 in Singapore | Usage days stay in UTC so a time-zone change cannot reset the daily allowance. The screen now says when counts start again in your own time, for example "Counts start again at 8:00 each day, your time". |
| Reopening "Your details" read like first-time setup, with empty fields | Answers saved through the form are filled in, and the buttons read Save and Cancel. A detail remembered from chat in your own words, such as "Call me Sam.", shows as a "Remembered: …" hint instead, so saving does not reword it. |
| Memory & privacy used technical terms, put Device sync first and its controls last | The summary of what it knows comes first, then the switches, then plain-titled explanations ("Summarising memories", "Tidying up", "Learning from chats"). Device sync moved to the end. |
| Your own messages were grey and left-aligned, with large gaps between turns | Your messages sit on the right in a soft block. Turns are closer together. |
| Copy, reply and react icons showed under every message on phone | On touch screens only the latest message shows them. A tap on any other message reveals its icons. |
| Web search showed "Credential source: launch environment" | Now "Search key", with values such as "None yet" or "Saved on this computer". |
| Recovery opened a screen titled "Task details" | Titled "Recovery". |
| Models and Voice models overlapped in Settings | Models is for the chat model and providers; the voice entry is now "Voice". |

## Still open

- "Your details" still opens in the chat area rather than as a screen like the other settings.

## Third pass: the assistant and the browser panel

15 December 2026. A review of the main chat at 1280×800 and 375×812, light
and dark system themes, and the browser side panel, using screenshots from
the extension suite (`NOIDS_BROWSER_EVAL_SHOTS`). It ran on a throwaway
fixture profile with the `fixture` model and synthetic pages.

### Working well

- The app and the panel read as one product: the same type, warm neutrals,
  pill buttons and quiet text links.
- Approvals in the panel are specific: the tab, the action and any value to
  be typed, then Decline or Allow once.
- Sharing is safe by default. It starts with chosen tabs only and screenshots
  off, and Pause and Stop are always visible.
- The chat card links the two surfaces: steps, the latest capture and
  Show tab.
- Settings now scans as grouped lists, and the phone layout holds up.
- Animations respect reduced motion.

### Findings

| # | Where | Finding | Impact |
| --- | --- | --- | --- |
| 1 | App, Browser sharing | The dialog still describes the old flow ("Paste the code in the panel") and its main button is Get pairing code. With one-click Connect, the code is the fallback. Its green button also differs from the dark buttons elsewhere. | High: the first instructions a person reads are wrong |
| 2 | Panel, before connecting | The badge reads "Offline" while Noids is running. It means "not connected yet" but reads as a fault. | High |
| 3 | App, while working | "Thinking" in the transcript and "Working on it" above the composer show at the same time. | Medium |
| 4 | App, after a reply | The "Opened task" row repeats the whole message just sent, directly under it. | Medium |
| 5 | Panel, approval | Keys and tabs use internal names: "Press ArrowRight", "Tab 1 · 127.0.0.1:58819". | Medium |
| 6 | Panel, tab list | Shared tabs show as "1 · http://…" instead of page title and site. | Medium |
| 7 | Panel, wording | "Group and share", "1 tab · No capture", "Allow visible page captures", "observed" and "Unpair" are app-internal terms. | Medium |
| 8 | Panel, Activity | Rows are timestamp, verb, tab, host, "observed". The list is cut off under the composer. The chat card already words the same steps better. | Medium |
| 9 | App, empty chat | With the introduction skipped, a new profile is a blank page with a composer. Nothing says what Noids can do. | Medium |
| 10 | App and panel | No dark theme. Both stay light when the system is dark. | Medium |
| 11 | App, Tasks | The Tasks button appears only after the first task. Its popover says "No active tasks", with finished ones folded away. | Low |
| 12 | App, menu | Browser sharing is the only menu item without an icon. Connections is also in Settings › Connectors. | Low |
| 13 | Panel | Pause and Stop task and sharing are unequal text buttons, and Pause does not say what it pauses. | Low |
| 14 | Panel | Disclosures use native triangles ("▶ Activity · 3") where the app uses chevrons. | Low |
| 15 | Settings, Permissions | Each group starts with long explanations. The current setting reads well; the rest belongs under a "Learn more". | Low |

### Fixed after the third pass

- **1.** Browser sharing leads with **Connect to Bag of Noids** and the Allow in this chat. The code is under **Use a pairing code instead**, and Get pairing code is no longer the main button.
- **2.** Before pairing, the panel badge reads **Not connected**.
- **3.** The strip above the composer stays hidden until the first step or approval. Until then, the transcript's **Thinking** line is the only indicator.
- **4.** When a task is named after the message just above it, the row shows only "Opened task" and its status.
- **5.** Approvals name keys as people know them, such as "Press → Right arrow" and "Esc".
- **6 and 7.** The tab picker shows each tab's page title above its site. The labels are now **Share these tabs**, **Let Noids take screenshots of these tabs**, **Screenshots on/off** and **Disconnect**.
- **8.** Activity drops "observed". Only results worth reading remain, such as "result unclear" or "choice unavailable". The list still scrolls inside its shelf.

## Fourth pass: states and screens the third pass skipped

15 December 2026, same fixture profile. Covers the paused and approval
states, the on-page highlight, the chat card, Memory, Models, Workspace,
the composer menus, and contrast, focus and target-size checks.

### Working well

- Paused is unmistakable in the panel, the tab group and the page. Resume
  is the main button.
- On the page, the pill banner says where to look ("Check the side panel"),
  and the outline marks the exact field.
- Keyboard focus shows a 2px green outline on every control tried. No
  visible button in the main chat is smaller than 24px.
- Body text and hints meet WCAG AA contrast (hints 5.0:1, your messages 11.4:1).

### Findings

| # | Where | Finding | Impact |
| --- | --- | --- | --- |
| 16 | Chat card | The test capture shows Noids' own overlay: the "needs your approval" banner and the green glow. `page.js` hides the glow and pointer for 800 ms before a real capture, and the test's slower stand-in capture probably missed that window. Check once in real Chrome; if the banner shows, hide it until the capture returns rather than for a fixed time. | To check |
| 17 | App, approval | One browser step can be approved in three places at once: the chat's inline approval, the Browser sharing dialog and the panel. Their main buttons look different (black, dark green, dark grey). | High |
| 18 | App, Browser sharing | While sharing, the dialog has its own message box and Send, stacked over the chat's composer. | Medium |
| 19 | Chat card | The capture is drawn at full height, mostly blank, so **Show tab** sits below the fold under the composer. | Medium |
| 20 | Panel and page | The highlighted field carries two labels ("Fill in" and "Noids"). Neither shows the value that will be typed, which only the panel shows. | Medium |
| 21 | Task replies | Reply and React sit under your own message, labelled "Reply to this response". Noids' task answer below has none. | Medium |
| 22 | Models | Tabs and labels use internal terms: "Orchestrator", "Specialists", "CLI agents", "Current orchestrator". Providers show ids such as `azure-openai`, and two rows read "Microsoft Azure". | Medium |
| 23 | Composer, effort | Effort levels are described as "12 work steps · 8 code steps". The model picker's two left-rail icons have no visible labels. | Low |
| 24 | Memory | The search has its own Search button, unlike Settings' search-as-you-type. Empty sections say only "Nothing here yet." and do not say how to add. "Local Markdown file" means nothing to a new user. | Low |
| 25 | Workspace | The folder is a long temporary path cut off mid-word. "Work reads a snapshot of this folder" needs explaining. | Low |
| 26 | Panel, paused | "Resume to allow fresh observations" is internal wording. | Low |
| 27 | App, contrast | Activity durations and step statuses use #9b9a97 at 12px, which is 2.8:1 against white and fails WCAG AA. | Low |
| 28 | Wording | "Disconnect chat and revoke access" in the app, "Disconnect" in the panel. "Review browser" and "Browser" for the same top-bar button. | Low |

### Fixed after the fourth pass

- **16.** A capture hides Noids' glow and pointer until the worker reports the capture taken, with a 5-second fallback, instead of for a fixed 800 ms.
- **17 and 18.** Browser sharing in Noids holds setup and sharing controls only. Approvals happen in the chat's approval card or the panel; the dialog says so. The dialog's own message box is gone. While sharing is on, the chat's message box offers **Use shared tabs**, ticked by default as in the panel, and sends through the shared tabs. A browser approval in the chat names the action, such as "Fill in a field on a shared tab", and shows the full value as text; the exact request data stays folded. Main buttons in the chat, the dialog and the panel all use the colour of the chat's Send button.
- **19.** The capture is a 200px preview strip that expands on click. **Show tab** sits in the card's header.
- **20.** The highlighted field has one label with the action and value, such as "Fill in · Cedar". The pointer's Noids tag hides while it shows.
- **21.** Your own messages offer "Reply to this message" and "React to this message". Noids' task answers get Reply and React.
- **22 and 23.** Models tabs read Chat model, Helpers and Coding agents, with plain explanations. Provider rows drop raw ids, which move to a tooltip, and two connections to one company read "Microsoft Azure" and "Microsoft Azure · Responses API". Effort levels read "Quick questions", "Most tasks" and "Long, careful tasks" with their step limits. The model search names the provider chosen in the icon rail.
- **24.** Memory searches as you type. Empty sections say how to add, and the file disclosure reads "Saved as a file on this computer".
- **25.** Workspace describes the folder plainly, shows the end of a long path and keeps the full path in a tooltip.
- **26.** Paused reads "Noids can't see or act on your tabs now. Sign in or type private details, then resume."
- **27.** Step times and statuses use the muted text colour, which passes WCAG AA.
- **28.** The app and panel both say **Disconnect**, with "Disconnect chat and revoke access" as its accessible name. The top-bar button always reads **Browser**, with a dot when it needs you or is paused.
- **11.** With nothing running, past tasks open by themselves, and the empty line reads "Nothing running now".
- **12.** Browser sharing has a globe icon in the menu. Connections stays as a shortcut to Settings › Connectors on purpose.
- **13.** Pause reads **Pause sharing**.
- **14.** Panel and dialog disclosures use a chevron.
- **15.** In settings groups, the current setting leads and longer explanations fold under **How this works**.

Still open: an empty first-run chat (9) and a dark theme (10).

## Connector logos

Asana, ClickUp, Trello, Zoom, Calendly, Zendesk, HubSpot, Airtable, Box, Figma and Miro now show their logos in Connections. See [Connector logo assets](CONNECTOR-LOGOS.md) for the source, processing and checksums.

## Verification

- Back closes the open screen and stays on the app; ✕ followed by Back also stays on the app. Checked in the browser pane at phone size.
- At 375px all composer controls share one row.
- `go test` passed for `./internal/workrun`, `./internal/workactivity`, and the browser setup and activity tests in `./cmd/bag-of-noids`. The new tests are `TestWebAccessRuleLabelShowsSiteNames` and `TestBrowserSetupSpeaksToAppUsers`.
- The web rendering and permission rendering tests passed (103 of 103).
- Second pass: `go test` passed for `./internal/workapp`, `./internal/personalization`, `./internal/usage` and `./internal/websearch`, and for the introduction, search and memory tests in `./cmd/bag-of-noids`. The new test is `TestReopenedIntroductionReturnsSavedAnswers`. The full web suite had 331 passes and 4 failures. The memory wording test was updated, and the 4 failures were already failing before this work (team routing, the CSP check, the `/private/var` path and the exports context size).
- Checked in the app: the phone layout with your messages on the right and tap-to-reveal icons; the order of the Memory screen; Your details with Save and Cancel and a remembered-name hint; the Usage turnover line; the Recovery title; and the Search key wording.
