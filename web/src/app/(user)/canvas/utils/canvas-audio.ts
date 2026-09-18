import { downloadRemoteMedia } from "@/services/file-storage";

export async function extractAudioWavFromMedia(url: string) {
    const buffer = await decodeAudioBuffer(url);
    if (!buffer.numberOfChannels || buffer.duration < 0.05) throw new Error("视频没有可用音轨");
    const blob = audioBufferToWav(buffer);
    return { blob, durationMs: Math.round(buffer.duration * 1000), mimeType: "audio/wav" as const };
}

export async function trimAudioWav(url: string, startSeconds: number, endSeconds: number) {
    const buffer = await decodeAudioBuffer(url);
    const start = Math.max(0, startSeconds);
    const end = Math.min(buffer.duration, endSeconds);
    if (end - start < 0.5) throw new Error("截取时长至少 0.5 秒");
    const sliced = sliceAudioBuffer(buffer, start, end);
    const blob = audioBufferToWav(sliced);
    return { blob, durationMs: Math.round(sliced.duration * 1000), mimeType: "audio/wav" as const };
}

async function decodeAudioBuffer(url: string) {
    const blob = await readMediaBlob(url);
    const context = new AudioContext();
    try {
        return await context.decodeAudioData(await blob.arrayBuffer());
    } catch {
        throw new Error("无法读取音轨");
    } finally {
        void context.close();
    }
}

async function readMediaBlob(url: string) {
    if (url.startsWith("blob:") || url.startsWith("data:")) {
        const response = await fetch(url);
        if (!response.ok) throw new Error("无法读取媒体");
        return response.blob();
    }
    try {
        const response = await fetch(url);
        if (response.ok) return response.blob();
    } catch {
        // Remote CORS often blocks direct fetch; fall through to proxy download.
    }
    return downloadRemoteMedia(url);
}

function sliceAudioBuffer(buffer: AudioBuffer, startSeconds: number, endSeconds: number) {
    const start = Math.floor(startSeconds * buffer.sampleRate);
    const end = Math.min(buffer.length, Math.ceil(endSeconds * buffer.sampleRate));
    const length = Math.max(1, end - start);
    const sliced = new AudioBuffer({ length, numberOfChannels: buffer.numberOfChannels, sampleRate: buffer.sampleRate });
    for (let channel = 0; channel < buffer.numberOfChannels; channel += 1) {
        sliced.copyToChannel(buffer.getChannelData(channel).subarray(start, start + length), channel);
    }
    return sliced;
}

function audioBufferToWav(buffer: AudioBuffer) {
    const channels = buffer.numberOfChannels;
    const rate = buffer.sampleRate;
    const length = buffer.length;
    const dataSize = length * channels * 2;
    const bytes = new ArrayBuffer(44 + dataSize);
    const view = new DataView(bytes);
    writeAscii(view, 0, "RIFF");
    view.setUint32(4, 36 + dataSize, true);
    writeAscii(view, 8, "WAVE");
    writeAscii(view, 12, "fmt ");
    view.setUint32(16, 16, true);
    view.setUint16(20, 1, true);
    view.setUint16(22, channels, true);
    view.setUint32(24, rate, true);
    view.setUint32(28, rate * channels * 2, true);
    view.setUint16(32, channels * 2, true);
    view.setUint16(34, 16, true);
    writeAscii(view, 36, "data");
    view.setUint32(40, dataSize, true);
    const channelData = Array.from({ length: channels }, (_, index) => buffer.getChannelData(index));
    let offset = 44;
    for (let index = 0; index < length; index += 1) {
        for (let channel = 0; channel < channels; channel += 1) {
            const sample = Math.max(-1, Math.min(1, channelData[channel][index]));
            view.setInt16(offset, sample < 0 ? sample * 0x8000 : sample * 0x7fff, true);
            offset += 2;
        }
    }
    return new Blob([bytes], { type: "audio/wav" });
}

function writeAscii(view: DataView, offset: number, value: string) {
    for (let index = 0; index < value.length; index += 1) view.setUint8(offset + index, value.charCodeAt(index));
}
