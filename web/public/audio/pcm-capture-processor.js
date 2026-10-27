class PCMCaptureProcessor extends AudioWorkletProcessor {
    constructor() {
        super();
        this.position = 0;
        this.samples = [];
        this.stopped = false;
        this.port.onmessage = ({ data }) => {
            if (data?.type !== "stop" || this.stopped) return;
            this.stopped = true;
            this.flush();
            this.port.postMessage({ type: "stopped" });
        };
    }

    flush() {
        if (!this.samples.length) return;
        const buffer = new ArrayBuffer(this.samples.length * 2);
        const view = new DataView(buffer);
        this.samples.forEach((value, index) => view.setInt16(index * 2, value, true));
        this.samples = [];
        this.port.postMessage({ type: "pcm", audio: buffer }, [buffer]);
    }

    process(inputs) {
        if (this.stopped) return false;
        const channels = inputs[0];
        if (!channels?.length) return true;
        for (let index = 0; index < channels[0].length; index++) {
            this.position += 16000;
            if (this.position < sampleRate) continue;
            this.position -= sampleRate;
            let value = 0;
            for (const channel of channels) value += channel[index] || 0;
            value = Math.max(-1, Math.min(1, value / channels.length));
            this.samples.push(value * (value < 0 ? 32768 : 32767));
            if (this.samples.length === 1600) this.flush();
        }
        return true;
    }
}

registerProcessor("pcm-capture-processor", PCMCaptureProcessor);
