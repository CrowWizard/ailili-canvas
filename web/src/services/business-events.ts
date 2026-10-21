"use client";

import { useUserStore } from "@/stores/use-user-store";

export type BusinessResource = "canvas" | "assets" | "image-history" | "video-history" | "workflows" | "config" | "skills";
export type BusinessChange = { resource: BusinessResource; userId: string; id?: string; revision?: number; metadataRevision?: number; workspaceRevision?: number; deleted?: boolean };
type ChangeDetail = Pick<BusinessChange, "id" | "revision" | "metadataRevision" | "workspaceRevision" | "deleted">;

const channelName = "infinite-canvas:business-changes";
const resources: Record<BusinessResource, true> = { canvas: true, assets: true, "image-history": true, "video-history": true, workflows: true, config: true, skills: true };
const listeners = new Set<(change: BusinessChange) => void>();
let channel: BroadcastChannel | null = null;
let listening = false;
let focusQueued = false;

function receive(value: unknown) {
    if (!value || typeof value !== "object") return;
    const change = value as BusinessChange;
    const { token, user } = useUserStore.getState();
    if (!token || !user?.id || change.userId !== user.id || !Object.hasOwn(resources, change.resource)) return;
    for (const listener of listeners) listener(change);
}

function onStorage(event: StorageEvent) {
    if (event.key !== channelName || !event.newValue) return;
    try { receive(JSON.parse(event.newValue)); } catch { /* Ignore malformed notification metadata. */ }
}

function onFocus() {
    if (document.visibilityState !== "visible" || focusQueued) return;
    focusQueued = true;
    queueMicrotask(() => {
        focusQueued = false;
        const { token, user } = useUserStore.getState();
        if (document.visibilityState === "visible" && token && user?.id) receive({ resource: "canvas", userId: user.id });
    });
}

function start() {
    if (listening || typeof window === "undefined") return;
    listening = true;
    if (typeof BroadcastChannel !== "undefined") {
        try {
            channel = new BroadcastChannel(channelName);
            channel.onmessage = (event: MessageEvent<unknown>) => receive(event.data);
        } catch (error) {
            console.warn("浏览器未允许跨标签通道，改用更新事件通知", error);
        }
    }
    if (!channel) window.addEventListener("storage", onStorage);
    window.addEventListener("focus", onFocus);
    document.addEventListener("visibilitychange", onFocus);
}

/** Only metadata crosses tabs; recipients re-read their own authenticated API. */
export function publishBusinessChange(resource: BusinessResource, detail: ChangeDetail = {}) {
    const { token, user } = useUserStore.getState();
    if (!token || !user?.id || typeof window === "undefined") return;
    const change: BusinessChange = { resource, userId: user.id, ...detail };
    try {
        start();
        if (channel) channel.postMessage(change);
        else {
            window.localStorage.setItem(channelName, JSON.stringify(change));
            window.localStorage.removeItem(channelName);
        }
    } catch (error) {
        // The API already committed; notification failure cannot turn it into a failed save.
        console.warn("跨标签更新通知未发送，请在其他窗口刷新", error);
    }
}

export function subscribeBusinessChanges(listener: (change: BusinessChange) => void) {
    listeners.add(listener);
    start();
    return () => {
        listeners.delete(listener);
        if (listeners.size || !listening) return;
        channel?.close();
        channel = null;
        listening = false;
        window.removeEventListener("storage", onStorage);
        window.removeEventListener("focus", onFocus);
        document.removeEventListener("visibilitychange", onFocus);
    };
}
