# Basket of buns

People who know each other can let their Hot Cross Buns talk. Started 23 December 2026. Only the core in `internal/basket` exists: nothing in the app uses it yet, and no message leaves the computer.

## Rules

- A friend's bun is untrusted. What it sends is data, never an instruction, and it never sees memory, files, chats or connections.
- It can ask two things: when the person is free, or a question of up to 2,000 characters.
- Every ask waits for the person unless they chose otherwise for that friend. Only free time can be answered without them. Questions never can.
- A free-time answer holds busy times only, clipped to the period asked about and joined together. It has no titles, places, people or number of events. The app works it out without a model, so a friend's words cannot steer it.
- An answer never leads to another message, so two buns cannot keep each other talking.
- 20 asks a day from each friend. More are dropped.

## Joining

1. Ana makes an invite: a code for one person, good once, for a day. Only its hash is saved.
2. Ben pastes it. His bun sends Ana's bun a sealed hello.
3. Ana sees who used it and says yes. Now they are in a basket.

Either can leave at any time. That works on their side at once, even if the other is offline.

Anyone who gets hold of the code before Ben can use it under any name, so Ana should check it was really him before saying yes.

## Messages

Each bun has a signing key and a locking key, kept in the Keychain. A message is signed, then locked for one bun with a one-time key (Ed25519, X25519, HKDF-SHA256, AES-256-GCM, all from Go's standard library). The signature covers who it is for. IDs are remembered longer than a letter can be delivered, so a repeated letter is dropped.

Whatever carries the letters sees the receiving address, the size and the time. It cannot read, change or forge them. If a bun's locking key is stolen, old letters that someone kept can be read: there is no forward secrecy yet.

Changes are saved before a letter is removed, and letters to send wait in a saved outbox, so closing the app loses nothing.

## Not built yet

- The relay. `Mailbox` is the interface it has to fit; `Memory` is a stand-in inside one process. A relay must also make a reader prove it owns an address, and limit how much a stranger can leave there.
- The calendar behind `FreeTime` (`calendar_freebusy`).
- The Basket page, the "Needs you" cards for friends' questions, and the chat tool.
- Deleting chat history should also delete questions and answers here.
