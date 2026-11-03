"use client";

import { forwardRef, useCallback, useEffect, useRef, useState } from "react";
import type { AudioHTMLAttributes, ImgHTMLAttributes, VideoHTMLAttributes } from "react";
import { Image } from "antd";
import type { ImageProps } from "antd";
import { storageMediaId } from "@/lib/storage-media";
import type { StorageImageSize } from "@/lib/storage-media";
import type { StorageThumbnailStatus } from "@/services/api/storage";
import { authenticatedFetch } from "@/services/api/request";
import { cachedStorageMediaUrl, mediaAccessExpiresAt, resolveStorageMediaUrl, storageMediaPreviewUrl, watchStorageThumbnailStatus } from "@/services/media-access";
import { useUserStore } from "@/stores/use-user-store";

type ControlledMediaState = { identity: string; url: string; revision: number; thumbnailStatus?: StorageThumbnailStatus };

export function useControlledMediaSource(source = "", storageKey?: string, beforeRenew?: () => void, thumbnail?: StorageImageSize, enabled = true, watchEnabled = enabled) {
    const session = useUserStore((state) => `${state.sessionId}:${state.sessionVersion}:${state.token}:${state.user?.id || ""}:${state.isReady}`);
    const id = storageMediaId(storageKey, source);
    const mediaKey = id ? `server:${id}` : storageKey;
    const mediaSource = id ? "" : source;
    const identity = `${mediaKey || ""}:${mediaSource}:${session}:${enabled}`;
    const currentIdentity = useRef(identity);
    currentIdentity.current = identity;
    const mounted = useRef(false);
    const [resolved, setResolved] = useState<ControlledMediaState>(() => ({ identity, url: cachedStorageMediaUrl(mediaKey, mediaSource), revision: 0 }));
    const attempted = useRef("");
    const renewCallback = useRef(beforeRenew);
    renewCallback.current = beforeRenew;
    const url = enabled ? resolved.identity === identity ? resolved.url : cachedStorageMediaUrl(mediaKey, mediaSource) : "";
    const thumbnailStatus = resolved.identity === identity ? resolved.thumbnailStatus : undefined;
    const displayUrl = storageMediaPreviewUrl(url, thumbnail, resolved.identity === identity ? resolved.revision : 0);
    useEffect(() => {
        mounted.current = true;
        let active = true;
        attempted.current = "";
        if (id && enabled && useUserStore.getState().isReady) {
            void resolveStorageMediaUrl(mediaKey, mediaSource).then((value) => {
                if (active) setResolved((previous) => previous.identity === identity && previous.url === value ? previous : { identity, url: value, revision: 0 });
            }).catch(() => { if (active) setResolved({ identity, url: "", revision: 0 }); });
        }
        return () => { active = false; mounted.current = false; };
    }, [mediaSource, mediaKey, session, identity, id, enabled]);
    const renew = useCallback(async () => {
        if (!id || !enabled) return false;
        const value = await resolveStorageMediaUrl(`server:${id}`, "", { force: true });
        if (!mounted.current || currentIdentity.current !== identity) return false;
        renewCallback.current?.();
        setResolved((previous) => ({ ...previous, identity, url: value }));
        return true;
    }, [id, enabled, identity]);
    useEffect(() => {
        const expiresAt = mediaAccessExpiresAt(url);
        if (!id || !expiresAt) return;
        const remaining = expiresAt - Date.now();
        const lead = Math.min(30_000, Math.max(250, remaining / 4));
        const timer = window.setTimeout(() => { void renew().catch(() => {}); }, Math.max(100, remaining - lead));
        return () => window.clearTimeout(timer);
    }, [id, url, renew]);
    const waiting = thumbnailStatus === "pending" || thumbnailStatus === "running";
    useEffect(() => {
        if (!id || !thumbnail || !enabled || !watchEnabled || !waiting) return;
        return watchStorageThumbnailStatus(`server:${id}`, (status) => {
            if (!mounted.current || currentIdentity.current !== identity) return;
            setResolved((previous) => previous.identity !== identity || previous.thumbnailStatus === status ? previous : {
                ...previous,
                thumbnailStatus: status,
                revision: status === "ready" ? previous.revision + 1 : previous.revision,
            });
        }, () => {
            if (mounted.current && currentIdentity.current === identity) setResolved((previous) => ({ ...previous, thumbnailStatus: "failed" }));
        });
    }, [id, thumbnail, enabled, watchEnabled, waiting, identity]);
    const onError = useCallback(async () => {
        if (!id || !url || !enabled || attempted.current === displayUrl) return;
        attempted.current = displayUrl;
        try {
            const response = await authenticatedFetch(displayUrl, { method: "HEAD" });
            if (!mounted.current || currentIdentity.current !== identity) return;
            if (response.status === 410) await renew();
            else if (thumbnail && (response.status === 202 || response.status === 503)) {
                setResolved((previous) => ({ ...previous, thumbnailStatus: response.status === 202 ? "pending" : "failed" }));
            }
        } catch { /* Auth/permission failures remain failures, without stale fallback. */ }
    }, [id, url, enabled, displayUrl, identity, thumbnail, renew]);
    return { url: displayUrl || undefined, onError, thumbnailStatus };
}

type MediaIdentity = { storageKey?: string };

export const ControlledImage = forwardRef<HTMLImageElement, ImgHTMLAttributes<HTMLImageElement> & MediaIdentity & { thumbnail?: StorageImageSize }>(function ControlledImage({ src, storageKey, thumbnail, loading = "lazy", onError, ...props }, ref) {
    const source = typeof src === "string" ? src : "";
    const imageRef = useRef<HTMLImageElement>(null);
    const [visible, setVisible] = useState(loading !== "lazy");
    const [seen, setSeen] = useState(() => loading !== "lazy" || Boolean(cachedStorageMediaUrl(storageKey, source)));
    useEffect(() => {
        if (loading !== "lazy") return;
        if (typeof IntersectionObserver === "undefined") { setVisible(true); setSeen(true); return; }
        const observer = new IntersectionObserver(([entry]) => {
            setVisible(entry.isIntersecting);
            if (entry.isIntersecting) setSeen(true);
        });
        if (imageRef.current) observer.observe(imageRef.current);
        return () => observer.disconnect();
    }, [loading]);
    const media = useControlledMediaSource(source, storageKey, undefined, thumbnail, seen || loading !== "lazy", visible || loading !== "lazy");
    return <img {...props} loading={loading} ref={(element) => { imageRef.current = element; if (typeof ref === "function") ref(element); else if (ref) ref.current = element; }} src={media.url} onError={(event) => { void media.onError(); onError?.(event); }} />;
});

type ProgressiveImageProps = Omit<ImgHTMLAttributes<HTMLImageElement>, "src" | "onLoad" | "onError"> & MediaIdentity & {
    src?: string;
    lowThumbnail?: 32;
    highThumbnail?: StorageImageSize;
};

export const ProgressiveImage = forwardRef<HTMLImageElement, ProgressiveImageProps>(function ProgressiveImage({ src = "", storageKey, lowThumbnail = 32, highThumbnail = 640, loading = "lazy", className, alt, ...props }, ref) {
    const hostRef = useRef<HTMLSpanElement>(null);
    const [visible, setVisible] = useState(loading !== "lazy");
    const [lowLoaded, setLowLoaded] = useState(false);
    const [highLoaded, setHighLoaded] = useState(false);
    const progressive = Boolean(storageMediaId(storageKey, src) && lowThumbnail < highThumbnail);
    const enabled = visible || loading !== "lazy";
    const lowMedia = useControlledMediaSource(src, storageKey, undefined, progressive ? lowThumbnail : highThumbnail, enabled, enabled);
    const highMedia = useControlledMediaSource(src, storageKey, undefined, highThumbnail, enabled, enabled);

    useEffect(() => {
        if (loading !== "lazy" || typeof IntersectionObserver === "undefined") {
            setVisible(true);
            return;
        }
        const element = hostRef.current;
        if (!element) return;
        const observer = new IntersectionObserver(([entry]) => {
            if (entry.isIntersecting) setVisible(true);
        });
        observer.observe(element);
        return () => observer.disconnect();
    }, [loading]);

    const lowSource = progressive ? lowMedia.url : highMedia.url;
    const highSource = progressive ? highMedia.url : undefined;
    const imageClassName = `absolute inset-0 h-full w-full ${className || ""}`;
    return (
        <span ref={hostRef} className={`relative block overflow-hidden ${className || ""}`}>
            {lowSource ? <img {...props} src={lowSource} alt="" aria-hidden className={`${imageClassName} ${progressive && (highLoaded || !lowLoaded) ? "opacity-0" : "opacity-100"} ${progressive ? "blur-xl scale-105" : ""}`} onLoad={() => setLowLoaded(true)} onError={() => { void lowMedia.onError(); }} /> : null}
            {highSource ? <img {...props} ref={(element) => { if (typeof ref === "function") ref(element); else if (ref) ref.current = element; }} src={highSource} alt={alt} className={`${imageClassName} motion-safe:transition-opacity motion-safe:duration-300 ${highLoaded ? "opacity-100" : "opacity-0"}`} onLoad={() => setHighLoaded(true)} onError={() => { void highMedia.onError(); }} /> : highMedia.url ? <img {...props} ref={(element) => { if (typeof ref === "function") ref(element); else if (ref) ref.current = element; }} src={highMedia.url} alt={alt} className={imageClassName} onError={() => { void highMedia.onError(); }} /> : null}
        </span>
    );
});

export function ControlledPreviewImage({ src, storageKey, thumbnail, onError, preview, loading = "lazy", ...props }: ImageProps & MediaIdentity & { thumbnail?: StorageImageSize }) {
    const [image, setImage] = useState<HTMLImageElement | null>(null);
    const [visible, setVisible] = useState(false);
    useEffect(() => {
        if (!image) return;
        if (typeof IntersectionObserver === "undefined") { setVisible(true); return; }
        const observer = new IntersectionObserver(([entry]) => { setVisible(entry.isIntersecting); });
        observer.observe(image);
        return () => observer.disconnect();
    }, [image]);
    const media = useControlledMediaSource(src, storageKey, undefined, thumbnail, true, visible);
    const alternatePreview = typeof preview === "object" && preview.src !== src ? preview.src || "" : "";
    const previewMedia = useControlledMediaSource(alternatePreview || src, alternatePreview ? undefined : storageKey, undefined, undefined, preview !== false);
    return <Image {...props} loading={loading} src={media.url} preview={preview === false ? false : { ...(typeof preview === "object" ? preview : {}), src: previewMedia.url }} onError={(event) => { setImage(event.currentTarget); void media.onError(); onError?.(event); }} />;
}
type ProgressivePreviewImageProps = ImageProps & MediaIdentity & { thumbnail?: StorageImageSize };

export function ProgressivePreviewImage({ src = "", storageKey, thumbnail = 640, preview, onLoad, onError, loading = "lazy", ...props }: ProgressivePreviewImageProps) {
    const hostRef = useRef<HTMLSpanElement>(null);
    const [visible, setVisible] = useState(loading !== "lazy");
    const [lowLoaded, setLowLoaded] = useState(false);
    const [highLoaded, setHighLoaded] = useState(false);
    const progressive = Boolean(storageMediaId(storageKey, src) && 32 < thumbnail);
    const enabled = visible || loading !== "lazy";
    const lowMedia = useControlledMediaSource(src, storageKey, undefined, progressive ? 32 : thumbnail, enabled, enabled);
    const highMedia = useControlledMediaSource(src, storageKey, undefined, thumbnail, enabled, enabled);
    const alternatePreview = typeof preview === "object" && preview.src !== src ? preview.src || "" : "";
    const previewMedia = useControlledMediaSource(alternatePreview || src, alternatePreview ? undefined : storageKey, undefined, undefined, preview !== false);
    useEffect(() => {
        if (loading !== "lazy" || typeof IntersectionObserver === "undefined") {
            setVisible(true);
            return;
        }
        const element = hostRef.current;
        if (!element) return;
        const observer = new IntersectionObserver(([entry]) => { if (entry.isIntersecting) setVisible(true); });
        observer.observe(element);
        return () => observer.disconnect();
    }, [loading]);
    const displaySource = highMedia.thumbnailStatus === "failed" ? previewMedia.url : highMedia.url;
    return (
        <span ref={hostRef} className="relative block size-full overflow-hidden">
            {progressive && lowMedia.url ? <img src={lowMedia.url} alt="" aria-hidden className={`absolute inset-0 size-full object-cover ${highLoaded || !lowLoaded ? "opacity-0" : "opacity-100"} blur-xl scale-105`} onLoad={() => setLowLoaded(true)} onError={() => { void lowMedia.onError(); }} /> : null}
            {displaySource ? <Image {...props} src={displaySource} loading={loading} styles={{ root: { position: "absolute", inset: 0, width: "100%", height: "100%" }, image: { width: "100%", height: "100%", objectFit: "cover" } }} preview={preview === false ? false : { ...(typeof preview === "object" ? preview : {}), src: previewMedia.url }} className={`absolute inset-0 !size-full motion-safe:transition-opacity motion-safe:duration-300 ${progressive && !highLoaded ? "opacity-0" : "opacity-100"}`} onLoad={(event) => { setHighLoaded(true); onLoad?.(event); }} onError={(event) => { void highMedia.onError(); onError?.(event); }} /> : null}
        </span>
    );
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

export const ControlledVideo = forwardRef<HTMLVideoElement, VideoHTMLAttributes<HTMLVideoElement> & MediaIdentity & { posterThumbnail?: StorageImageSize }>(function ControlledVideo({ src, storageKey, poster, posterThumbnail, onError, onLoadedMetadata, ...props }, ref) {
    const playback = usePlaybackRenewal();
    const source = typeof src === "string" ? src : "";
    const media = useControlledMediaSource(source, storageKey, playback.beforeRenew);
    const posterUrl = posterThumbnail && storageMediaId(storageKey, source) ? storageMediaPreviewUrl(media.url || "", posterThumbnail) : poster;
    const videoSource = typeof src === "string" ? media.url : src;
    return <video {...props} ref={(element) => { playback.element.current = element; if (typeof ref === "function") ref(element); else if (ref) ref.current = element; }} src={videoSource} poster={posterUrl}
        onError={(event) => { void media.onError(); onError?.(event); }}
        onLoadedMetadata={(event) => { playback.restore(); onLoadedMetadata?.(event); }} />;
});
export const ControlledAudio = forwardRef<HTMLAudioElement, AudioHTMLAttributes<HTMLAudioElement> & MediaIdentity>(function ControlledAudio({ src, storageKey, onError, onLoadedMetadata, ...props }, ref) {
    const playback = usePlaybackRenewal();
    const source = typeof src === "string" ? src : "";
    const media = useControlledMediaSource(source, storageKey, playback.beforeRenew);
    const audioSource = typeof src === "string" ? media.url : src;
    return <audio {...props} ref={(element) => { playback.element.current = element; if (typeof ref === "function") ref(element); else if (ref) ref.current = element; }} src={audioSource}
        onError={(event) => { void media.onError(); onError?.(event); }}
        onLoadedMetadata={(event) => { playback.restore(); onLoadedMetadata?.(event); }} />;
});
