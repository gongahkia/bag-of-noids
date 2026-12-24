# The Mac app

`make app` builds `dist/Bag of Noids.app`, for people who should never need a terminal. It carries its own Node, the server and pages, and a copy of the Codex installed on the Mac that built it.

- **Opening it** starts the local server, opens the page in the default browser and puts an icon in the menu bar with Open and Quit. If Bag of Noids is already running (`make run`, or the background service), it only opens the page.
- **Signing in** is one card, "Sign in with ChatGPT". Codex's own sign-in opens in the browser. When it finishes, someone with no model gets Codex as their model. A model they chose themselves is never replaced.
- **Their own tools come first.** A Codex already on the computer is used before the one inside the app.
- **Data** lives where it does for every other way of running Bag of Noids, so nothing is lost by switching.
- **If it does not start**, the log is `~/Library/Logs/Bag of Noids/app.log`.

## Giving it to someone else

The app is signed only for the Mac that built it. On another Mac, macOS blocks it the first time, and the person has to allow it in System Settings → Privacy & Security. To avoid that, it has to be signed with an Apple Developer ID and notarised by Apple. Set `NOIDS_SIGN_IDENTITY` to sign with one; notarising is not automated yet.

It works only on the kind of Mac that built it (Apple silicon or Intel), and is about 600 MB, mostly Codex and Node.
