import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

const code = readFileSync(new URL("./pcm-capture-processor.js", import.meta.url), "utf8");
for (const rate of [16000, 44100, 48000]) {
    test(`PCM capture at ${rate}Hz emits mono PCM16 at 16kHz and flushes before stop`, () => {
        let Processor;
        const messages = [];
        vm.runInNewContext(code, {
            sampleRate: rate,
            AudioWorkletProcessor: class {
                port = { postMessage: (data) => messages.push(data) };
            },
            registerProcessor: (_, value) => { Processor = value; },
        });
        const processor = new Processor();
        let remaining = rate;
        while (remaining) {
            const size = Math.min(128, remaining);
            processor.process([[new Float32Array(size).fill(0.5), new Float32Array(size).fill(0.5)]]);
            remaining -= size;
        }
        processor.port.onmessage({ data: { type: "stop" } });
        const audio = messages.filter((data) => data.type === "pcm");
        assert.equal(audio.reduce((sum, data) => sum + data.audio.byteLength, 0), 32000);
        assert.equal(new DataView(audio[0].audio).getInt16(0, true), 16383);
        assert.equal(messages.at(-1).type, "stopped");
        const count = messages.length;
        processor.port.onmessage({ data: { type: "stop" } });
        assert.equal(messages.length, count);
        assert.equal(processor.process([]), false);
    });
}
