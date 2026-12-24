# Bag of Noids

A personal assistant that runs on the owner's laptop, with a Go backend and a local browser interface. It was renamed from Hot Cross Buns (HCB) on 23 December 2026, so older docs and folder names may still say that.

## Product rules

- **One assistant, not a team to manage.** People talk to one noid. It brings in specialists and helpers mostly out of sight.
- **It has to work for non-technical people.** Prefer sensible defaults to setup steps.
- **Safety is fixed, the rest is flexible.** Approvals, passwords and how noids are drawn can't be changed by plugins. Most other things can be reworded, replaced or switched off.
- **Saved passwords and keys stay on the laptop** that is running it.
- **Let the model decide.** Don't add regex or keyword lists to work out what someone means.

## Interface rules

- Use the existing shared components. Every card, approval and follow-up uses the one card design. Don't make a custom card for one feature.
- Pages must look consistent with each other, including provider logos and text sizes.
- Settings save by themselves. Don't add Save buttons.
- Noids are drawn as one bold shape in one colour with two eyes. See [docs/NOIDS.md](docs/NOIDS.md).
- Judge interface work from screenshots of the running app, not from the code alone.

## Never

- Touch the owner's real copy (port 4396) or its chats, schedules, accounts or files, unless asked to restart it. Test with a throwaway profile and made-up data.
- Edit any README unless asked. Notes go in `docs/`.
- Put credentials in logs or commits.

## Checking a change

- Page tests need Node 22.12 or newer. On this Mac: `fnm exec --using=26.7.0 node --test web/tests/<file>.test.mjs`.
- While working, run only the tests for what changed, one file at a time. Never run two Chromiums at once.
- Then try the change in the running app (the `bag-of-noids` entry in `.claude/launch.json`).
- Test setup is in [docs/HANDOFF.md](docs/HANDOFF.md) and [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md).

## Shipping

Make atomic commits as you go. Push only when asked. When asked, do all of it without checking in between steps:

1. Run the tests for what changed, plus `gofmt -l cmd internal` and `go vet ./...`.
2. Push `main` and wait for the CI workflow.
3. If CI fails, fix the cause and push again. It isn't done until CI is green. Don't raise a timeout or skip a test just to get there.
4. Say what shipped and what wasn't tested.
