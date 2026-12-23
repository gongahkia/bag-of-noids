class VoicePCM extends AudioWorkletProcessor {
  constructor() {
    super();
    this.chunkSize = Math.round(sampleRate / 10);
    this.chunk = new Int16Array(this.chunkSize);
    this.offset = 0;
  }
  process(inputs) {
    const samples = inputs[0]?.[0];
    if (!samples) return true;
    for (const sample of samples) {
      const value = Math.min(1, Math.max(-1, sample));
      this.chunk[this.offset++] = value * (value < 0 ? 32768 : 32767);
      if (this.offset === this.chunkSize) {
        this.port.postMessage(this.chunk.buffer, [this.chunk.buffer]);
        this.chunk = new Int16Array(this.chunkSize);
        this.offset = 0;
      }
    }
    return true;
  }
}
registerProcessor('noids-voice-pcm', VoicePCM);
