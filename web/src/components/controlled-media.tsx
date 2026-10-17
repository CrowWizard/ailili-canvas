"use client";

import { forwardRef, useCallback, useEffect, useRef, useState, type AudioHTMLAttributes, type ImgHTMLAttributes, type VideoHTMLAttributes } from "react";
import { Image, type ImageProps } from "antd";
import { storageMediaId } from "@/lib/storage-media";
import { authenticatedFetch } from "@/services/api/request";
import { mediaAccessExpiresAt, resolveStorageMediaUrl } from "@/services/media-access";
import { useUserStore } from "@/stores/use-user-store";

export function useControlledMediaSource(source = "", storageKey?: string, beforeRenew?: () => void) {
    const session = useUserStore((state) => `${state.sessionId}:${state.sessionVersion}:${state.token}:${state.user?.id || ""}:${state.isReady}`);
    const id = storageMediaId(storageKey, source);
    const identity = `${storageKey || ""}:${source}:${session}`;
    const currentIdentity = useRef(identity);
    currentIdentity.current = identity;
    const [resolved, setResolved] = useState({ identity, url: id ? "" : source });
    const attempted = useRef("");
    const renewCallback = useRef(beforeRenew);
    renewCallback.current = beforeRenew;
    const url = resolved.identity === identity ? resolved.url : id ? "" : source;
    useEffect(() => {
        let active = true;
        attempted.current = "";
        if (!id || !useUserStore.getState().isReady) return;
        void resolveStorageMediaUrl(storageKey, source).then((value) => {
            if (active) setResolved({ identity, url: value });
        }).catch(() => { if (active) setResolved({ identity, url: "" }); });
        return () => { active = false; };
    }, [source, storageKey, session, identity, id]);
    const renew = useCallback(async () => {
        if (!id) return false;
        const value = await resolveStorageMediaUrl(`server:${id}`, "", { force: true });
        if (currentIdentity.current !== identity) return false;
        renewCallback.current?.();
        setResolved({ identity, url: value });
        return true;
    }, [id, source, session, identity]);
    useEffect(() => {
        const expiresAt = mediaAccessExpiresAt(url);
        if (!id || !expiresAt) return;
        const remaining = expiresAt - Date.now();
        const lead = Math.min(30_000, Math.max(250, remaining / 4));
        const timer = window.setTimeout(() => { void renew().catch(() => {}); }, Math.max(100, remaining - lead));
        return () => window.clearTimeout(timer);
    }, [id, url, renew]);
    const onError = useCallback(async () => {
        if (!id || !url || attempted.current === url) return;
        attempted.current = url;
        try {
            const response = await authenticatedFetch(url, { method: "HEAD" });
            if (response.status === 410) await renew();
        } catch { /* Auth/permission failures remain failures, without stale fallback. */ }
    }, [id, url, renew]);
    return { url: url || undefined, onError };
}

type MediaIdentity = { storageKey?: string };

export const ControlledImage = forwardRef<HTMLImageElement, ImgHTMLAttributes<HTMLImageElement> & MediaIdentity>(function ControlledImage({ src, storageKey, onError, ...props }, ref) {
    const media = useControlledMediaSource(src, storageKey);
    return <img {...props} ref={ref} src={media.url} onError={(event) => { void media.onError(); onError?.(event); }} />;
});

export function ControlledPreviewImage({ src, storageKey, onError, preview, ...props }: ImageProps & MediaIdentity) {
    const media = useControlledMediaSource(src, storageKey);
    const alternatePreview = typeof preview === "object" && preview.src !== src ? preview.src || "" : "";
    const previewMedia = useControlledMediaSource(alternatePreview, alternatePreview ? storageKey : undefined);
    return <Image {...props} src={media.url} preview={typeof preview === "object" ? { ...preview, src: alternatePreview ? previewMedia.url : media.url } : preview} onError={(event) => { void media.onError(); onError?.(event); }} />;
}

type PlaybackState = { time: number; paused: boolean; volume: number; muted: boolean; rate: number };
function usePlaybackRenewal() {
    const element = useRef<HTMLMediaElement | null>(null);
    const saved = useRef<PlaybackState | null>(null);
    const beforeRenew = useCallback(() => {
        const media = element.current;
        if (media) saved.current = { time: media.currentTime, paused: media.paused, volume: media.volume, muted: media.muted, rate: media.playbackRate };
    }, []);
    const restore = useCallback(() => {
        const media = element.current;
        const state = saved.current;
        if (!media || !state) return;
        saved.current = null;
        media.currentTime = state.time;
        media.volume = state.volume;
        media.muted = state.muted;
        media.playbackRate = state.rate;
        if (!state.paused) void media.play().catch(() => {});
        else media.pause();
    }, []);
    return { element, beforeRenew, restore };
}

export const ControlledVideo = forwardRef<HTMLVideoElement, VideoHTMLAttributes<HTMLVideoElement> & MediaIdentity>(function ControlledVideo({ src, storageKey, onError, onLoadedMetadata, ...props }, ref) {
    const playback = usePlaybackRenewal();
    const media = useControlledMediaSource(src, storageKey, playback.beforeRenew);
    return <video {...props} ref={(element) => { playback.element.current = element; if (typeof ref === "function") ref(element); else if (ref) ref.current = element; }} src={media.url}
        onError={(event) => { void media.onError(); onError?.(event); }}
        onLoadedMetadata={(event) => { playback.restore(); onLoadedMetadata?.(event); }} />;
});

export const ControlledAudio = forwardRef<HTMLAudioElement, AudioHTMLAttributes<HTMLAudioElement> & MediaIdentity>(function ControlledAudio({ src, storageKey, onError, onLoadedMetadata, ...props }, ref) {
    const playback = usePlaybackRenewal();
    const media = useControlledMediaSource(src, storageKey, playback.beforeRenew);
    return <audio {...props} ref={(element) => { playback.element.current = element; if (typeof ref === "function") ref(element); else if (ref) ref.current = element; }} src={media.url}
        onError={(event) => { void media.onError(); onError?.(event); }}
        onLoadedMetadata={(event) => { playback.restore(); onLoadedMetadata?.(event); }} />;
});
