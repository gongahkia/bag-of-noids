# From Hot Cross Buns to Bag of Noids

The app was called Hot Cross Buns until December 2026. Saved work, passwords and
paired devices carry on without being moved.

## Folders

A folder made under the old name stays where it is and stays in use. Only a
fresh install makes folders under the new name. Saved work holds absolute paths
and digests of them, so moving it would break it. `internal/names/names.go` and
`app-host/src/names.mjs` decide which name applies to:

- the state and configuration folders (`hot-cross-buns`)
- the web app's own folder (`Hot Cross Buns`)
- a project's settings folder (`.hot-cross-buns`) and ignore file
- the folder beside a project that holds coding checkouts

Variables starting `HOT_CROSS_BUNS_` still count when the `BAG_OF_NOIDS_` one is
not set.

## What keeps the old name on purpose

These are stored or sent, never shown, and changing them would orphan data:

- Keychain services: `hot-cross-buns`, `hot-cross-buns-connector`,
  `hot-cross-buns-passwords`
- background services: `com.hot-cross-buns.*`, `hot-cross-buns-*.service` and
  the Windows task; app identifiers `io.hotcrossbuns.*`
- backups: `hot-cross-buns-backup.json` and the `hot-cross-buns/` folder inside
- extensions: `hot-cross-buns-extension.json` and its trust digest
- document formats `hot-cross-buns.document.v1` and the like, and the template
  markers `hot-cross-buns:title` and `hot-cross-buns:body`
- the saved theme name `hot-cross-buns` and browser storage keys
- email message IDs, which find a sent message again
- `x-hcb-*` headers, the `hcb_device` cookie and `hcbs_` keys
- device keys made before the rename (`hot_cross_buns_device_`); new ones use
  `bag_of_noids_device_`

Results under `scripts/*/results` and `docs/verification` are records of past
runs and are left as they were written.
