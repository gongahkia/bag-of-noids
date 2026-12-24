# Friends’ bags

People who know each other can let their Bag of Noids talk. Started 23 December 2026. Settings → Friends’ bags, the cards for questions and answers, and the chat topic `basket` use the core in `internal/basket`. There is nothing to host.

## Rules

- A friend's bag is untrusted. What it sends is data, never an instruction, and it never sees memory, files, chats or connections.
- It can ask four things and offer you a plugin. The person chooses, for each friend, whether each is shared, asked about every time, or never answered:

| What | Default | What is shared |
|---|---|---|
| Free or busy | Share | Busy times only, clipped to the period and joined together. No titles, places, people or number of events. |
| Plans | Ask me | Names and times of events in the main calendar. Private ones say "Busy". |
| Setup | Share | Version, chat model, theme, changed shortcuts, and names and descriptions of plugins that are on. A fixed list in `basketSetup`. |
| Questions | Ask me | The person's own words. Never answered without them, so "Share" is not offered. |
| Plugins | Ask me | A plugin they send you, not something you share. It is added only after you have seen what it reaches and its files; "Share" is not offered. See [PLUGINS-PLAN.md](PLUGINS-PLAN.md#sending-one-to-a-friend). |

- Passwords, keys, files, chats and memory are never shared, and there is no setting that shares them.
- What the app answers by itself is looked up without a model, so a friend's words cannot steer it. If it cannot be looked up in full, such as with no calendar connected, the question waits for the person.
- From chat, the person approves the exact words before a question or an answer leaves.
- An answer never leads to another message, so two bags cannot keep each other talking.
- 20 asks a day from each friend. More are dropped.

## Joining

1. Ana makes an invite: a code for one person, good once, for a day. Only its hash is saved.
2. Ben pastes it. His bag sends Ana's bag a sealed hello.
3. Ana sees who used it and says yes. Now they are in a basket.

Either can leave at any time. That works on their side at once, even if the other is offline.

Anyone who gets hold of the code before Ben can use it under any name, so Ana should check it was really him before saying yes.

## Messages

Each bag has a signing key and a locking key, kept in the Keychain. A message is signed, then locked for one bag with a one-time key (Ed25519, X25519, HKDF-SHA256, AES-256-GCM, all from Go's standard library). The signature covers who it is for. IDs are remembered longer than a letter can be delivered, so a repeated letter is dropped.

Whatever carries the letters sees the receiving address, the size and the time. It cannot read, change or forge them. If a bag's locking key is stolen, old letters that someone kept can be read: there is no forward secrecy yet.

Changes are saved before a letter is removed, and letters to send wait in a saved outbox, so closing the app loses nothing.

## Relays

Letters wait on free public Nostr relays (`PublicRelays`), run by other people, until the other laptop is awake. The alternatives were a server of our own, which someone has to pay for and look after, and a direct connection, which needs both laptops awake at once.

- A letter is a NIP-59 gift wrap (kind 1059) holding our own envelope, signed with a key used once. Relays do not learn who wrote it, except from the network address it came from. They do see which bag it is for.
- None of them promises to keep a letter. So each goes to every relay, and copies are dropped on arrival. A letter counts as sent once one relay shows it back: in a trial on 23 December 2026, relay.damus.io said yes and kept nothing, so it is not used.
- They limit how often one computer connects. A round uses one connection to read and one to write for each relay, and a relay that fails is skipped until the next round.
- They take events of up to 32 KiB, so a sealed letter is at most 23 KiB (`maxEnvelope`). An answer too long for that waits for the person.
- Letters ask to expire after eight days (NIP-40). A relay may keep them longer, locked.
- A relay that asks for a sign-in (NIP-42) gets the bag's key when reading and a one-visit key when sending.
- A stranger who knows a bag's address can leave junk there. It cannot be opened and is ignored, but enough of it could crowd out letters. Only friends and people with an invite learn the address.
- `BAG_OF_NOIDS_BASKET_RELAYS` names other relays, separated by commas: `wss://`, or `ws://127.0.0.1` for tests.

The job supervisor delivers about once a minute while the app is open, and at once when the person opens the page or sends something. An empty basket contacts no relay.

## What is saved

`basket/basket.json` holds the friends, rules and letters to send. `basket-questions/questions.json` holds questions and answers. Deleting chat history deletes the second and leaves the first. A factory reset deletes both and the keys.

## Not built yet

- Free time and plans through a subscription's own calendar connector. They need a Google connection for now.
- Answers to questions drafted by the model without being asked.
- More than two people in one conversation.
