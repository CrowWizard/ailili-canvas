"use client";

import { useSyncExternalStore } from "react";
import type { StorageImageSize } from "@/lib/storage-media";

const listeners = new Set<() => void>();
let resolution: MediaQueryList | undefined;
const pixelRatio = () => window.devicePixelRatio || 1;
const serverPixelRatio = () => 1;

function watchResolution() {
    resolution?.removeEventListener("change", notify);
    resolution = window.matchMedia(`(resolution: ${pixelRatio()}dppx)`);
    resolution.addEventListener("change", notify);
}

function notify() {
    watchResolution();
    for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
    if (!listeners.size) watchResolution();
    listeners.add(listener);
    return () => {
        listeners.delete(listener);
        if (!listeners.size) {
            resolution?.removeEventListener("change", notify);
            resolution = undefined;
        }
    };
}

export function useCanvasPreviewSize(width: number, height: number, scale: number): StorageImageSize {
    const ratio = useSyncExternalStore(subscribe, pixelRatio, serverPixelRatio);
    const pixels = Math.max(width, height) * scale * ratio;
    return pixels <= 160 ? 160 : pixels <= 640 ? 640 : 1600;
}
