# Cheaper live voice, and talking to Noids continuously (research, 17 Dec 2026)

This replaces the Caramel-2 proposal (HANDOFF §4), which is set aside for
now. The question: what is the cheapest web text-to-speech and speech-to-text
that still feels like a conversation, and can Noids listen continuously, the
way a phone call with Claude feels, instead of turn by turn?

Nothing here is built. Prices are list prices read from vendor pages in
December 2026. Re-check them before choosing, and treat the items under
"Not verified" as guesses.

## What Noids does today

[Browser voice](../BROWSER-VOICE.md) has a live mode built on ElevenLabs.
Scribe v2 Realtime transcribes the microphone, ElevenLabs decides when a turn
has ended, Noids runs the orchestrator, and then it reads the **finished**
answer aloud with Flash v2.5. You can interrupt during playback.

- **Cost:** about $1.30 for an hour of active talk, depending on plan and on
  how much the assistant says.
- **Feel:** the main delay is not the voice. Noids waits for the whole answer
  before it starts speaking.

## Options, cheapest first

| Setup | Ears (speech to text) | Mouth (text to speech) | Rough cost per active hour | Feel |
|---|---|---|---|---|
| Free, on the laptop | Silero VAD plus local whisper | Kokoro-82M on WebGPU in the browser | $0 | Fine on Apple Silicon. Turn ends are detected by silence only. Needs whisper-cli and a model download. |
| **Cheapest that still feels live** | Deepgram **Flux** (~$0.39/hr). Its model decides when you've finished a turn, and the browser gets short-lived tokens. | **Inworld TTS-2 Flash** ($15 per 1M characters; about $10 of use on the $25/mo plan) | **≈ $0.80** | Good. Flux's end-of-turn detection is the main improvement. |
| Cheap mouth, any ears | Flux, or the current Scribe | Kokoro hosted on DeepInfra (~$0.80 per 1M characters) | ≈ $0.45 to $0.50 | Voice quality is a notch lower. Latency not measured. |
| Cheap mouth from a big vendor | Flux | Gemini 3.8 Flash-Lite TTS (~$0.009/min until 31 Dec, then $0.018/min) or OpenAI gpt-4o-mini-tts (~$0.015/min) | ≈ $0.90 to $1.50 | OK. Both are slower to start than the speech-first vendors. |
| Best feel | Flux with eager end-of-turn | **Cartesia Sonic** | ≈ $1.40 to $1.75 | Best. Very fast first audio, and it can start on a turn early. |
| Today | ElevenLabs Scribe v2 Realtime | ElevenLabs Flash v2.5 | ≈ $1.30 | Good, but costs more than the Flux plus Inworld setup. |

Not a good fit: realtime speech-to-speech APIs (OpenAI Realtime, Gemini
Live) used only as ears and mouth. Noids' own orchestrator writes the answer,
and those APIs don't reliably read out injected text word for word. They
would also bypass Noids' tools and approvals.

**Recommendation:** Deepgram Flux for ears and Inworld TTS-2 Flash for the
mouth, with the on-laptop setup as a free fallback. Make the TTS vendor a
setting, so Cartesia can be swapped in for the best feel.

## Continuous conversation (the part that makes it feel like Claude)

Most of the improvement comes from the design below, not from the vendor.

1. **Keep listening all the time.** One microphone stream stays open for the
   whole session. It goes to Flux over a WebSocket, using a short-lived
   token that `server.mjs` mints, the same way ElevenLabs works today. Flux
   sends interim transcripts and two events: `EagerEndOfTurn` (probably
   done) and `EndOfTurn` (done).
2. **Start thinking early.** On `EagerEndOfTurn`, start the orchestrator turn
   speculatively. If speech resumes (`TurnResumed`), cancel that turn and
   drop its output. On `EndOfTurn`, commit. This saves a few hundred
   milliseconds per turn. Speculative turns must not run tools that change
   anything: hold them until commit, which Noids' approval gate already does
   for writes.
3. **Speak while the answer is still being written.** Pass the orchestrator's
   streamed text through a sentence splitter: cut on `. ! ?` or a newline
   once at least about 40 characters have built up; cut sooner on the first
   sentence. Send each sentence to TTS as it completes, through a
   `server.mjs` proxy so the API key stays on the laptop. Play the chunks in
   order through one `AudioContext` queue. First audio then arrives about
   300 to 600 ms after the first sentence instead of after the whole answer.
   Don't read code blocks, tables or citations aloud; say "I've put the
   details in the chat" instead.
4. **Interrupting (barge-in).** While audio plays, keep listening. When Flux
   reports speech that isn't the assistant's own voice, stop playback
   immediately and cancel any unsent TTS chunks. Keep the transcript of what
   was actually spoken so far, so the chat shows where the answer was cut
   off. Echo cancellation comes from the browser's `getUserMedia({audio:
   {echoCancellation: true}})`. Test this with laptop speakers, not only
   headphones.
5. **Approvals end voice, as they do now.** An action that needs review
   pauses the conversation and shows the card in the chat.

Suggested files: `web/voice-flux.mjs` (token minting and the TTS proxy, next
to `web/elevenlabs.mjs`), `web/public/voice-stream.mjs` (sentence splitter,
playback queue and barge-in, kept pure so it can be unit tested), and a
`voice_live_provider` setting (`elevenlabs` | `flux-inworld` |
`flux-cartesia` | `local`).

## Not verified

- Prices for Hume, Azure, Fish Audio and Speechmatics, and whether PlayHT is
  still running.
- Whether AssemblyAI and Gemini issue short-lived browser tokens.
- Real time to first audio for Kokoro on DeepInfra.

## Sources

elevenlabs.io/pricing/api · inworld.ai/pricing · deepgram.com/pricing (and
the Flux docs) · cartesia.ai/pricing · deepinfra.com/hexgrad/Kokoro-82M/api ·
ai.google.dev/gemini-api/docs/pricing · developers.openai.com/api/docs/pricing
