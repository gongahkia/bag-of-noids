# Prompt for the next session

Written 29 December 2026. Paste everything below the line into a new Claude Code
session opened in this folder.

---

You're taking over work on Bag of Noids, in this folder. It's a personal assistant that runs on my laptop: a Go backend plus a local browser interface (plain .mjs files in web/). I chat with one "noid", which can remember things, run schedules, work with files and browse.

READ FIRST
1. CLAUDE.md: product, interface, testing and shipping rules. Follow them exactly.
2. docs/HANDOFF.md, the "Work on next" section: what's untried and what changed recently. Sections below it are from 17 December and partly out of date.
3. docs/DEVELOPMENT.md for test setup, docs/APPROVALS.md for how cards and typed yeses work, docs/NOIDS.md for how noids are drawn.
4. git log -15 for recent work.

WHERE THINGS STAND (29 December 2026)
- Everything is on main and pushed. The last code commit is e8a8955b7, and all seven CI jobs passed on it. After it comes only the commit adding this prompt.
- Check that main matches origin/main and that CI on the newest commit is green: gh run list --limit 3.
- There's no unfinished task.

LATEST CHANGES (28 December)
- A waiting card or plan no longer blocks the chat. You can ask something else, change the request in words, or put a plan away with Stop or "forget it".
- A typed yes approves small, undoable requests and plans. Sending, browser and computer control, commands, plugin tools, and settings that install, connect or remove something still need the button. A card inside a separate task can only be approved in that task. The fixed list is in internal/workrun/approval_rules.go.
- The noid can rename and move files (internal/fileaccess/move.go). It never replaces a file and can't move to another drive.
- Plan replies are in plainer words, and a plan left from before a restart no longer keeps a Plan button.
- web/tests/secure-store.test.mjs waits for files that Windows has locked. A brief lock was the likely cause of one CI failure, not a proven one. If it fails again, the error names the file.

WHAT A TRIAL FOUND, STILL NOT FIXED
I had the app tried as two made-up people who text casually. It handled messy phrasing, money totals and deadlines well. These gaps are left, roughly worst first:
1. The introduction loses details. If someone says yes and adds something, both can be ignored. It dropped a nut allergy this way, and for the other person never saved the name, work or trip. Seen with both people.
2. Answers go missing. A second request sent mid-task replaced the first answer, and one reply said "the same plan" without ever showing a plan. Each seen once.
3. The weekday check-in would be empty. It only reports items on its own list, so it misses deadlines it knows about from files or chat.
4. It's slow: about 10 to 35 seconds for simple requests, 2 to 6 minutes for bigger ones.
5. Some replies sound like software, such as "I passed that correction to the running task" and "Markdown checks passed".
6. "nvm stop" didn't stop a task, though plain "stop" did.
I haven't chosen which of these to do.

NOT TESTED
- A real phone, Claude as the model, real Gmail and Calendar, voice, and photos.
- In the live app: a typed yes for memory, web lookups or connected accounts, and moving files between two separate folders. Automated tests cover these.
- The background service starting at sign-in, and a schedule or a Codex reply running from it.
- The longer list is in docs/HANDOFF.md.

COPIES ON THIS MAC
- http://127.0.0.1:4317 is my REAL copy, with my real chats, memory and schedules. Don't send messages or change anything in it. It already has all the changes above. CLAUDE.md gives port 4396 for it; treat both as real.
- It runs as a macOS background service, com.hot-cross-buns.web. Don't start the "bag-of-noids" entry in .claude/launch.json: the port is taken, and the Claude app stops copies it starts.
- Rebuild it only when I ask. Check it isn't busy, then run these in order:
  launchctl bootout gui/$(id -u)/com.hot-cross-buns.web
  fnm exec --using=26.7.0 make build
  launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.hot-cross-buns.web.plist
  This keeps the service's saved settings, so it doesn't need reinstalling. Reinstall only if the folder moves or the settings change; docs/HANDOFF.md says what to leave out of its PATH.
- The throwaway copies on 4392 and 4393 are off. Their files are in temporary folders that may be cleared.

TESTING
- Make your own throwaway profile, with its own folders and a free port. Start it with fnm exec --using=26.7.0 node web/main.mjs after setting: BAG_OF_NOIDS_STATE_DIR, BAG_OF_NOIDS_CONFIG_DIR, BAG_OF_NOIDS_DATA_DIR, XDG_CACHE_HOME, BAG_OF_NOIDS_WEB_USER_DATA, BAG_OF_NOIDS_WEB_WORKSPACE, NOIDS_TEST_SECRETS_DIR, BAG_OF_NOIDS_WEB_PORT and BAG_OF_NOIDS_WEB_BINARY.
- Build the test program somewhere temporary and point BAG_OF_NOIDS_WEB_BINARY at it. Don't rebuild runtime/bag-of-noids-runtime for tests, because my real copy uses it.
- Test copies use my real Codex sign-in, so messages count towards my usage. The two-person trial took about 320 model calls and 10.7 million tokens.
- web/tests/plan-answers-page.test.mjs skips itself unless NOIDS_BROWSER_EVAL_RUNTIME is set.

HOW I LIKE TO WORK
- Keep messages short and in plain words. I often read on my phone, and some of my messages are voice-transcribed, so say how you read anything odd.
- I try the app live and send feedback or screenshots. Fix it, test it in the running app, judge it from screenshots, then commit.
- When trying the app as a made-up person, text casually, not like a robot.
- Make small commits as you go. Push only when I say so, then watch CI until it's green.
- Setup and onboarding should be plain chat messages, not cards. Anything else should have only one or two clear ways to interact, and no text that just describes the interface.
- I've used Muse as a reference for some ideas. Never copy how it looks.
- Say plainly what you haven't tested.

NEXT
Read the files above and check CI, then give me a short summary of where things stand and wait for my next request. Don't change any code yet.
