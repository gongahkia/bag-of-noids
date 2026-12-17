const api = 'https://api.elevenlabs.io/v1/';
const sessionSeconds = 300;
const voiceID = /^[a-zA-Z0-9]{1,64}$/;
export const elevenSpeechLimit = 5000;
// A stock ElevenLabs voice, used when a key is saved without a voice choice.
export const defaultElevenVoice = '21m00Tcm4TlvDq8ikWAM';

export function elevenLabs(env, fetch = globalThis.fetch) {
  const key = env?.ELEVENLABS_API_KEY?.trim();
  const voice = env?.ELEVENLABS_VOICE_ID?.trim();
  const issue = !key ? 'Add an ElevenLabs key in Settings → Voice to use ElevenLabs. Live voice works without it.' : !voiceID.test(voice || '') ? 'Set ELEVENLABS_VOICE_ID to the ElevenLabs voice you want to use.' : '';
  async function request(path, signal, payload) {
    if (issue) throw new Error(issue);
    const headers = { 'xi-api-key': key };
    if (payload) headers['Content-Type'] = 'application/json';
    const response = await fetch(api + path, { method: 'POST', headers, body: payload && JSON.stringify(payload),
      redirect: 'error', signal });
    if (!response.ok) {
      await response.body?.cancel();
      throw new Error(response.status === 401 || response.status === 403 ? 'ElevenLabs rejected the configured key or voice.' :
        response.status === 429 ? 'ElevenLabs reached its usage or request limit.' : 'ElevenLabs could not start the audio request.');
    }
    return response;
  }
  return {
    status: {ready: !issue, issue},
    async start(signal) {
      const response = await request('single-use-token/realtime_scribe?max_session_duration_seconds=' + sessionSeconds,
        AbortSignal.any([signal, AbortSignal.timeout(10000)]));
      const value = await response.json();
      if (typeof value.token !== 'string' || !value.token || value.token.length > 4096) throw new Error('ElevenLabs did not return a usable microphone token.');
      return { token: value.token, max_seconds: sessionSeconds };
    },
    async synthesize(text, signal) {
      const response = await request('text-to-speech/' + voice + '/stream?output_format=pcm_24000',
        AbortSignal.any([signal, AbortSignal.timeout(60000)]), { text, model_id: 'eleven_flash_v2_5' });
      if (!response.body) throw new Error('ElevenLabs returned no audio.');
      return response.body;
    },
  };
}
