# Voice in the browser app

The microphone button immediately left of Send starts transcription directly.
Open **Models → Voice** to manage dictation and live conversation.

1. Transcription is **off by default**, including existing profiles that have no explicit `enabled` preference. Turn **Enable transcription** on or off in Settings → Voice. Opening Settings does not start recording. The initial provider choice is local Whisper, separate from the orchestrator's provider.
2. For local transcription, choose **Whisper · on this laptop** and a model. Install the optional `whisper-cli` runtime as described in [Local voice](LOCAL-VOICE.md), then use **Download selected model**; the same button cancels an active download. Downloads are explicit and verify the pinned model digest. The app reports missing runtime/model setup rather than switching to a cloud provider.
3. Once enabled and available, click the composer microphone to record up to two minutes. Its recording bar shows microphone-derived waveform levels, Cancel and **Finish transcription**. Finish with the stop control or composer microphone. The transcript is appended to the unchanged draft for review; it is not sent automatically. Clicking the microphone does not open settings or download a model. The words appear in the message box in grey italics as they are recognised (on-device models and live voice only; cloud services return the text at the end). **Finish and send** stops the recording and sends the draft as soon as it is ready. A voice conversation uses the same row: the square ends the conversation.
4. Choose **Start voice conversation** in Voice from an empty composer after active work finishes. In the standard voice mode each spoken turn is sent automatically after a pause or **Finish transcription**. The microphone is released during transcription and while waiting for and reading the reply. The next listening turn starts after playback.
5. **End voice conversation** stops voice capture, transcription and playback. It does not cancel an already submitted assistant task. Use the chat's normal task controls for that.

Standard voice conversation uses the browser's installed local voices. If playback or a local voice is unavailable, the reply remains in chat and the voice session ends.

Cloud transcription is optional. The Voice screen offers OpenAI and Gemini provider/model configuration; choosing one explicitly uses that speech provider's configured API credentials and existing usage accounting. Browser code receives neither API keys nor local Codex login credentials. An orchestration API key is not silently selected for microphone use when no voice provider has been configured. Live Gemini was excluded from this verification.

## Live conversation with ElevenLabs

Set `ELEVENLABS_API_KEY` and `ELEVENLABS_VOICE_ID` in the environment that starts Noids or in the checkout's local `.env`. Allow cloud inference in Models, enable transcription in **Models → Voice**, then turn on **Use ElevenLabs for live conversations**. Start a voice conversation from the browser or use the macOS shortcut. The composer microphone still uses the selected dictation model.

One live session keeps the microphone open for up to five minutes. ElevenLabs detects the end of each spoken turn and sends the transcript to the current Noids chat. Noids runs the selected orchestrator and streams the completed answer as audio. Start speaking during playback to interrupt it. The next spoken turn can be sent after playback starts. If an action needs review, Noids ends voice and shows the review in the chat.

Live mode sends microphone audio to ElevenLabs Scribe v2 Realtime and the text of each spoken answer to ElevenLabs Flash v2.5. The browser receives a short-lived microphone token. Noids keeps the API key in its local server and owns the chat, tool calls, action approvals, and scheduler. [ElevenLabs real-time transcription](https://elevenlabs.io/docs/eleven-api/guides/how-to/speech-to-text/realtime/client-side-streaming) · [Streaming speech API](https://elevenlabs.io/docs/api-reference/text-to-speech/stream)

## Global voice popup on macOS

On macOS 13 or later, run `make run-voice` to start the local app and its
voice shortcut. The first build uses the macOS SDK and Swift compiler from
Xcode Command Line Tools. Enable transcription in **Settings → Voice**
in the browser and choose the transcription provider there.

Press **Command–Shift–Space** from another app to start a voice conversation
with the active Noids chat. The panel shows when it is listening, transcribing,
working, or speaking. Press the shortcut again or click the close button to
end voice. Use **Open Bag of Noids** for the full conversation and any pending
review. To change the shortcut, set `BAG_OF_NOIDS_VOICE_SHORTCUT` before
launching, for example `BAG_OF_NOIDS_VOICE_SHORTCUT=ctrl+option+v make run-voice`.
Choose a letter or `space` with at least one of `cmd`, `ctrl`, or `option`.
You can also add `shift`. Letters use their physical ANSI key position.

The first session can prompt for macOS microphone access. The popup uses the
same voice settings, scoped recording grants, and message admission as the
browser. It sends spoken turns independently of the typed draft. Closing it
releases audio capture and stops playback. Already submitted work can finish in
the chat. With one owned task running, use the shortcut and say what it should
focus on, or say “stop this task.” A live ElevenLabs popup can also accept
guidance while waiting on that task. Noids checks the current task and its run
identity before forwarding guidance or stopping it.

Action and plan reviews release the microphone. If the popup stays open while
you resolve the review in chat, listening can resume in the same conversation.
**Open Bag of Noids** closes the popup, so use the shortcut after review to
resume voice. Closing the local server also stops the shortcut helper.

## Drafts, permissions and cancellation

Microphone permission belongs to the browser. The page requests it only after you start recording. Capture sends no camera request. Audio is converted in browser memory to mono 16 kHz, 16-bit PCM WAV, bounded to two minutes and 8 MiB.

The server binds an expiring, single-use recording grant to the exact conversation, backend instance and reviewed provider route. Changing voice settings revokes existing grants. Chat switches, disconnected or hidden tabs, and explicit cancellation stop the voice session. A late microphone permission result is released after cancellation. A changed draft is retained rather than overwritten by a late transcript.

Voice conversation pauses for action/plan review. Dictation remains available for composing ordinary messages and corrections. Failed or unconfirmed sends use the existing pending-message identity and manual retry behavior; voice does not automatically retry a send.

## Verification boundaries

Automated coverage exercises voice request origin checks, recording limits, grant replay/expiry, chat switches, provider changes, cancellation, audio cleanup/conversion, draft preservation, explicit setup, and turn-based submission/playback behavior. See [the verification record](verification/voice-orchestration-2026-11-24.md) for commands and live orchestration results.

The ElevenLabs tests use simulated vendor responses to exercise consecutive turns on one microphone session, playback interruption, and cancellation for action review. Live recognition and audible playback require an ElevenLabs account and microphone permission on the test device.

The [25 November verification](verification/memory-voice-2026-11-25.md) covers the
current Settings and waveform interface at desktop and narrow widths using
synthetic capture. Physical microphone permission, recognition quality, actual
audible playback and browser-specific audio decoding remain unverified in that
follow-up. Local recognition requires the optional Whisper executable and model
on the machine running the server. Browser speech synthesis availability depends
on the browser and installed OS voices.
