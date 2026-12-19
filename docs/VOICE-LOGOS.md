# Voice provider logo assets added December 2026

`web/public/brands/README.md` is kept byte-for-byte unchanged, so this file
records the six logos added on 19 December 2026 for the Voice tab under
Models. Like the rest of the set they identify implemented speech services,
not connected accounts, and the trademarks remain with their owners.

## Sources

- `apple.png`, `assemblyai-color.png`, `elevenlabs.png`: Lobe Icons
  `@lobehub/icons-static-png` **2.12.0**, `package/light/`, MIT (see
  `LOBE-ICONS-LICENSE`), the same package as the original set. The tarball's
  npm integrity (`sha512-tvLsqfUq…`) was checked before use. Copied as is
  (640×640).
- `deepgram.png`: https://deepgram.com/apple-icon.png (linked by
  https://deepgram.com as its apple-touch-icon).
- `soniox.png`: https://soniox.com/icons/apple-touch-icon.png (linked by
  https://soniox.com).
- `cartesia.png`: https://cartesia.ai/apple-touch-icon.png (linked by
  https://cartesia.ai).

The three site icons were 180×180 and were scaled to 128×128 with
`sips -Z 128`.

| File | SHA-256 |
| --- | --- |
| `apple.png` | `e34143fc19c572232102ca8fc74315456f42afcd4a4a9ecc843e9654bf396752` |
| `assemblyai-color.png` | `5d57b38411352ba2ee29881d1912f2c45f249fe2aaf92232d1de58061e7aee12` |
| `elevenlabs.png` | `86b9976c3765c3e601cfe06e9eb7c4ee7fdc02f493039d5f5fc98b529f6c9c87` |
| `deepgram.png` | `c2a39bbd8d5e38723caf0f19a9d721ae81b47efcf2636ed266c0388dd9855715` |
| `soniox.png` | `87dbd8f349916e914ff8ebf6c0e4bc1bb5e2235021a0b0c8ee182fcd0590a818` |
| `cartesia.png` | `d7110bb22cb35692ec6a14279407574704bc25b547e398f7f801b7c0cf5dd82c` |

## Wiring

Each logo has an entry in `internal/branding/catalog.json` with no providers,
connectors or specialists, so it can only be picked by its brand ID.
`web/public/voice.mjs` maps each voice provider to a brand: local Whisper to
OpenAI, Parakeet to NVIDIA, Apple on-device to Apple, and each cloud service
to its own company. The custom endpoint keeps the generic icon.
