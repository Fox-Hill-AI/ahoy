// Runs beside the page and hands over what the microphone hears.
class Tape extends AudioWorkletProcessor {
  constructor() { super(); this.buf = new Float32Array(2048); this.n = 0; }
  process([input]) {
    if (input[0]) {
      this.buf.set(input[0], this.n);
      this.n += input[0].length;
      if (this.n >= this.buf.length) { this.port.postMessage(this.buf.slice()); this.n = 0; }
    }
    return true;
  }
}
registerProcessor('tape', Tape);
