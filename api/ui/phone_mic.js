// Telefon robotini mikrofon bilan sinaş (app.js, phoneTalkCard): 8 kHz, 20 ms bölaklar. AudioWorklet alohida fayl bölişi şart.
class IrmoqPhone extends AudioWorkletProcessor {
  constructor() {
    super();
    this.queue = []; this.size = 0; this.pos = 0; this.playing = false;
    this.out = new Int16Array(160); this.n = 0;
    this.port.onmessage = (e) => {
      const part = new Int16Array(e.data);
      this.queue.push(part);
      this.size += part.length;
      while (this.size > 4000) { this.size -= this.queue.shift().length; this.pos = 0; } // 0,5 soniyadan eski ovoz kerak emas
    };
  }
  process(inputs, outputs) {
    const speaker = outputs[0][0];
    if (!this.playing && this.size >= 480) this.playing = true; // 60 ms zaxira: tarmoqdagi uziliş eşitilmaydi
    for (let i = 0; i < speaker.length; i++) {
      if (!this.playing || !this.queue.length) { speaker[i] = 0; this.playing = false; continue; }
      speaker[i] = this.queue[0][this.pos++] / 32768;
      if (this.pos >= this.queue[0].length) { this.size -= this.queue.shift().length; this.pos = 0; }
    }
    for (const s of inputs[0][0] || []) {
      this.out[this.n++] = Math.max(-1, Math.min(1, s)) * 32767;
      if (this.n === 160) { this.port.postMessage(this.out.slice().buffer); this.n = 0; }
    }
    return true;
  }
}
registerProcessor("irmoq-phone", IrmoqPhone);
