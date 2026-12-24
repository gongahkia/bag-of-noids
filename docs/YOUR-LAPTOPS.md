# Your laptops as one bag

Ask on one laptop, and another of yours does the work. It is for files that
are only on the other one, and for work you would rather have done there.

Settings → Your laptops pairs them. In chat, say what you want: "sum up the
reports on my work laptop".

## Pairing

1. One laptop makes a code. It works once, for ten minutes.
2. The other uses the code. Both then show the same six-digit number.
3. The first says yes, if the numbers match.

Someone who got hold of the code and used it first shows another number. Each
pair of laptops is paired by itself, so three laptops need three pairings to
all reach each other.

This is separate from Friends' bags. It uses the same locked letters and the
same free relays (see [FRIENDS-BAGS.md](FRIENDS-BAGS.md)), but other keys, other
mailboxes, other signatures and another store. A friend can never become a
laptop, and a laptop's letter is never read as a friend's.

## Which laptop does it

Name one, and the task waits for it for up to a week. Name none, and every
paired laptop that shares the folder is offered the task. The first awake one
to answer gets it, and only that one is ever sent the words. If none answers in
a day, the chat says so.

## What a task may do there

It runs as an unattended job (see [JOBS.md](JOBS.md)) with less than a job has:

- It reads one folder: the one it names, out of those shared on that laptop.
  The other laptop learns a folder's name, never where it is.
- It can write one new file, if one was asked for. The result and the file come
  back. Nothing in the folder changes.
- It has no accounts, passwords, memory, notes, learnings, plugin tools, code or
  approvals. Saved passwords never leave the laptop they are on.
- The whole home folder, hidden folders, Library and the app's own data cannot
  be shared.
- Each laptop chooses, for each other one: do its tasks, ask first, or never.
  A laptop takes at most 50 tasks a day from another.
- What it reads goes to the model chosen on that laptop.

What comes back is information, not instructions. It appears in the chat that
asked. A file waits until the person saves it to Downloads.

## Limits

- Results hold up to 48 KB of text and one file of up to 128 KB, sent in
  pieces of 9 KB. A bigger file stays on the laptop that made it.
- Letters are fetched once a minute, or every 15 seconds while a task is out,
  for up to half an hour. Someone who paired nothing never contacts a relay.
- Both laptops need Bag of Noids open.
- A cancelled task that already started runs to its end, and its result is
  thrown away.

## What is saved

`laptops/laptops.json` holds the pairings, shared folders and letters to send.
`laptop-tasks` holds the tasks, their results and files. Deleting chat history
deletes the second and leaves the first. A factory reset deletes both and the
keys.

## Not built yet

- Tasks that change files or use an account on the other laptop.
- Carrying on a chat from one laptop on another.
- Memory between laptops still goes through [memory sync](MEMORY_SYNC.md).
