"use client";

import { useEffect, useRef, useState } from "react";
import { nanoid } from "nanoid";
import { getErrorMessage } from "@/lib/error-message";
import { generateAnatomyWithProgress, type AnatomyChatContext, type AnatomyGenerationResult, type AnatomyProgress } from "@/services/api/anatomy";
import { useUserStore } from "@/stores/use-user-store";

export type AnatomyChatMessage = {
    id: string;
    role: "user" | "assistant";
    text: string;
    status: "running" | "success" | "error" | "cancelled";
    events: AnatomyProgress[];
};

export function useAnatomyChat() {
    const sessionId = useUserStore((state) => state.sessionId);
    const [messages, setMessages] = useState<AnatomyChatMessage[]>([]);
    const [input, setInput] = useState("");
    const [running, setRunning] = useState(false);
    const [resumeId, setResumeId] = useState("");
    const request = useRef<AbortController | null>(null);
    useEffect(() => {
        request.current?.abort();
        request.current = null;
        setResumeId("");
        setMessages([]);
        setInput("");
        setRunning(false);
        return () => { request.current?.abort(); request.current = null; };
    }, [sessionId]);

    const reset = () => {
        request.current?.abort();
        request.current = null;
        setRunning(false);
        setResumeId("");
        setInput("");
        setMessages([]);
    };
    const send = async (model: string, currentArtifact: AnatomyChatContext["currentArtifact"], onResult: (result: AnatomyGenerationResult, prompt: string) => void) => {
        const text = input.trim();
        if (!text || request.current) return;
        const controller = new AbortController();
        request.current = controller;
        const assistantId = nanoid();
        const conversation: AnatomyChatContext["conversation"] = [];
        const encoder = new TextEncoder();
        let historyBytes = 0;
        for (const item of messages.filter((item) => item.status !== "running").slice(-16).reverse()) {
            const text = item.text.slice(0, 3000);
            historyBytes += encoder.encode(text).length;
            if (historyBytes > 64 * 1024) break;
            conversation.unshift({ role: item.role, text });
        }
        const update = (patch: Partial<AnatomyChatMessage>) => setMessages((current) => current.map((item) => item.id === assistantId ? { ...item, ...patch } : item));
        setMessages((current) => [...current,
            { id: nanoid(), role: "user", text, status: "success", events: [] },
            { id: assistantId, role: "assistant", text: "", status: "running", events: [] },
        ]);
        setInput("");
        setRunning(true);
        const checkpointId = resumeId || undefined;
        let latestCheckpoint = resumeId;
        try {
            const result = await generateAnatomyWithProgress(text, model, (event) => {
                if (request.current !== controller || controller.signal.aborted) return;
                if (event.kind === "progress" && event.data.checkpointId) latestCheckpoint = event.data.checkpointId;
                if (event.kind === "progress") setMessages((current) => current.map((item) => item.id === assistantId ? { ...item, events: [...item.events, event.data] } : item));
            }, controller.signal, { conversation, currentArtifact, checkpointId });
            if (request.current !== controller || controller.signal.aborted || useUserStore.getState().sessionId !== sessionId) return;
            setResumeId("");
            onResult(result, text);
            update({ status: "success", text: `「${result.title}」已更新到预览。可以继续提出修改要求，满意后保存项目。` });
        } catch (error) {
            if (request.current !== controller) return;
            setResumeId(latestCheckpoint);
            const hint = latestCheckpoint ? "再次发送会从中断处继续，复用已完成的场景、组件和配图；点“新对话”则重新开始。" : "";
            update({ status: controller.signal.aborted ? "cancelled" : "error", text: `${controller.signal.aborted ? "已停止本次制作，当前预览已保留。" : getErrorMessage(error, "制作失败，当前预览已保留")}${hint ? `\n${hint}` : ""}` });
        } finally {
            if (request.current === controller) {
                request.current = null;
                setRunning(false);
            }
        }
    };
    return { messages, input, setInput, running, resumable: !!resumeId, send, reset, stop: () => request.current?.abort() };
}
