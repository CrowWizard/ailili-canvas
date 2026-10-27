"use client";

import { useEffect, useRef, useState } from "react";
import { App } from "antd";
import { useUserStore } from "@/stores/use-user-store";
import { connectVoiceInput } from "@/services/api/voice-input";

export function useVoiceInput(prompt: string, onPromptChange: (value: string) => void) {
    const { message } = App.useApp();
    const [state, setState] = useState<"idle" | "connecting" | "listening" | "finishing">("idle");
    const current = useRef({ prompt, onPromptChange });
    current.current = { prompt, onPromptChange };
    const active = useRef<{ stop: () => void; dispose: () => void } | null>(null);
    useEffect(() => () => active.current?.dispose(), []);

    const toggle = async () => {
        if (active.current) {
            active.current.stop();
            return;
        }
        if (!useUserStore.getState().token) {
            message.info("请先登录后使用语音输入");
            return;
        }
        if (!navigator.mediaDevices?.getUserMedia || !window.AudioWorkletNode) {
            message.error("语音输入需要 HTTPS 或 localhost，以及支持音频采集的浏览器");
            return;
        }
        let disposed = false;
        let stopping = false;
        let complete = false;
        let text = "";
        let socket: WebSocket | undefined;
        let stream: MediaStream | undefined;
        let context: AudioContext | undefined;
        let source: MediaStreamAudioSourceNode | undefined;
        let processor: AudioWorkletNode | undefined;
        let timer: ReturnType<typeof setTimeout> | undefined;
        const audioChunks: ArrayBuffer[] = [];
        let audioBytes = 0;
        const releaseAudio = () => {
            stream?.getTracks().forEach((track) => track.stop());
            source?.disconnect();
            processor?.disconnect();
            if (context && context.state !== "closed") void context.close();
        };
        const dispose = () => {
            if (disposed) return;
            disposed = true;
            clearTimeout(timer);
            releaseAudio();
            socket?.close();
            if (active.current === session) active.current = null;
        };
        const finish = (error?: string) => {
            if (disposed) return;
            dispose();
            setState("idle");
            if (error) message.error(error);
        };
        const stop = () => {
            if (disposed || stopping) return;
            stopping = true;
            if (!processor) {
                finish();
                return;
            }
            setState("finishing");
            clearTimeout(timer);
            timer = setTimeout(() => finish("等待语音识别结果超时，请重试"), 15000);
            processor.port.postMessage({ type: "stop" });
        };
        const session = { stop, dispose };
        active.current = session;
        setState("connecting");
        timer = setTimeout(() => finish("连接语音服务超时，请检查服务配置和网络"), 20000);
        try {
            stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true } });
            if (disposed) {
                releaseAudio();
                return;
            }
            context = new AudioContext({ sampleRate: 16000 });
            await context.resume();
            await context.audioWorklet.addModule("/audio/pcm-capture-processor.js");
            if (disposed) {
                releaseAudio();
                return;
            }
            source = context.createMediaStreamSource(stream);
            processor = new AudioWorkletNode(context, "pcm-capture-processor");
            socket = connectVoiceInput();
            processor.port.onmessage = ({ data }) => {
                if (disposed || socket?.readyState !== WebSocket.OPEN) return;
                if (data.type === "pcm") {
                    audioChunks.push(data.audio as ArrayBuffer);
                    audioBytes += (data.audio as ArrayBuffer).byteLength;
                    if (audioBytes > 3_840_000) finish("单次语音输入不能超过两分钟");
                }
                if (data.type === "stopped") {
                    for (const chunk of audioChunks) socket.send(chunk);
                    socket.send(JSON.stringify({ type: "stop" }));
                    releaseAudio();
                }
            };
            socket.onmessage = ({ data }) => {
                if (disposed) return;
                try {
                    const event = JSON.parse(data) as { type: string; text?: string; message?: string; isFinal?: boolean };
                    if (event.type === "ready") {
                        clearTimeout(timer);
                        source!.connect(processor!);
                        processor!.connect(context!.destination);
                        setState("listening");
                        timer = setTimeout(stop, 110000);
                    } else if (event.type === "transcript" && event.isFinal) {
                        text = event.text || "";
                    } else if (event.type === "done") {
                        complete = true;
                        if (text.trim()) {
                            const { prompt: latest, onPromptChange: update } = current.current;
                            update(`${latest}${latest && !/\s$/.test(latest) ? " " : ""}${text.trim()}`);
                        } else message.info("没有收到可识别的语音，请重试");
                        finish();
                    } else if (event.type === "error") finish(event.message || "语音识别失败");
                } catch {
                    finish("语音服务返回了无效消息");
                }
            };
            socket.onerror = () => finish("无法连接语音接口，请检查登录状态、服务配置和 WebSocket 代理");
            socket.onclose = () => {
                if (!disposed && !complete) finish("语音连接已中断，识别结果未写入");
            };
        } catch (error) {
            releaseAudio();
            const name = error instanceof Error ? error.name : "";
            finish(name === "NotAllowedError" ? "请允许浏览器使用麦克风" : name === "NotFoundError" ? "未检测到可用麦克风" : "无法启动音频采集，请检查麦克风和浏览器支持");
        }
    };
    return { state, toggle };
}
