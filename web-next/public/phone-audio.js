// Audio is processed locally in 20 ms frames. No microphone samples are sent
// before the authenticated call is active and the user grants permission.
class PhoneAudio extends AudioWorkletProcessor {
  constructor() {
    super(); this.codec = ''; this.uplink = new Uint8Array(160); this.i = 0;
    this.queue = new Float32Array(1600); this.readPos = 0; this.used = 0;
    this.playPhase = this.capturePhase = this.sum = this.weight = 0;
    this.port.onmessage = ({data}) => {
      if (typeof data === 'string') {
        this.codec = data; this.i = this.used = this.readPos = 0;
        this.playPhase = this.capturePhase = this.sum = this.weight = 0;
        return;
      }
      if (!this.codec || !(data instanceof ArrayBuffer)) return;
      for (const b of new Uint8Array(data)) {
        if (this.used === this.queue.length) { this.readPos = (this.readPos + 1) % this.queue.length; this.used--; }
        this.queue[(this.readPos + this.used++) % this.queue.length] = this.decode(b) / 32768;
      }
    };
  }
  decode(b) {
    if (this.codec === 'PCMU') { b ^= 255; const t = (((b & 15) << 3) + 132) << ((b >> 4) & 7); return b & 128 ? 132 - t : t - 132; }
    b ^= 85; const seg = (b >> 4) & 7; let t = (b & 15) << 4; t = seg ? (t + 264) << (seg - 1) : t + 8; return b & 128 ? t : -t;
  }
  encode(sample) {
    let x = Math.max(-32768, Math.min(32767, Math.round(sample * 32768)));
    if (this.codec === 'PCMU') { const sign = x < 0 ? 128 : 0; x = Math.min(Math.abs(x), 32635) + 132; const e = Math.max(0, 31 - Math.clz32(x) - 7); return (~(sign | e << 4 | ((x >> (e + 3)) & 15))) & 255; }
    const mask = x < 0 ? 0x55 : 0xd5; if (x < 0) x = -x - 1; const e = Math.max(0, 31 - Math.clz32(x) - 7); return ((e << 4) | ((x >> (e ? e + 3 : 4)) & 15)) ^ mask;
  }
  process(inputs, outputs) {
    const o = outputs[0]?.[0]; if (!o) return true; const input = inputs[0]?.[0];
    for (let p = 0; p < o.length; p++) {
      if (this.used) {
        const a = this.queue[this.readPos];
        const b = this.used > 1 ? this.queue[(this.readPos + 1) % this.queue.length] : a;
        o[p] = a + (b - a) * this.playPhase / sampleRate;
        this.playPhase += 8000;
        if (this.playPhase >= sampleRate) {
          this.playPhase -= sampleRate; this.readPos = (this.readPos + 1) % this.queue.length; this.used--;
        }
      } else o[p] = 0;
      if (!this.codec || !input) continue;
      // Integrate the device-rate samples over each 1/8000 second interval.
      let left = 8000;
      while (left > 0) {
        const w = Math.min(left, sampleRate - this.capturePhase);
        this.sum += w * input[p]; this.capturePhase += w; left -= w;
        if (this.capturePhase >= sampleRate) {
          this.uplink[this.i++] = this.encode(this.sum / sampleRate);
          this.sum = this.capturePhase = 0;
          if (this.i === 160) {
            this.port.postMessage(this.uplink.buffer, [this.uplink.buffer]);
            this.uplink = new Uint8Array(160); this.i = 0;
          }
        }
      }
    }
    return true;
  }
}
registerProcessor('nyan-phone', PhoneAudio);
