const mediaPath = /^\/(?:api|media)\/files\/([^/]+)\/content$/;
const sourceFields: Record<string, boolean> = { url: true, dataUrl: true, content: true };
const issuedMediaOrigins = new Set<string>();

/** Trust canonical origins only after the authenticated access API has issued a media URL. */
export function rememberStorageMediaOrigin(value: string) {
    const url = new URL(value, typeof window === "undefined" ? "http://localhost" : window.location.origin);
    if (mediaPath.test(url.pathname)) issuedMediaOrigins.add(url.origin);
}

export function storageMediaId(storageKey?: string, value = "") {
    if (storageKey?.startsWith("server:") && !storageKey.startsWith("server:webdav:")) return storageKey.slice(7);
    if (!value.includes("/files/") || (!value.startsWith("/") && !/^https?:\/\//.test(value))) return "";
    try {
        const url = new URL(value, typeof window === "undefined" ? "http://localhost" : window.location.origin);
        if (/^https?:/.test(value) && typeof window !== "undefined" && url.origin !== window.location.origin && !issuedMediaOrigins.has(url.origin)) return "";
        const match = mediaPath.exec(url.pathname);
        return match ? decodeURIComponent(match[1]) : "";
    } catch {
        return "";
    }
}

export function stableStorageMediaUrl(storageKey?: string, fallback = "") {
    const id = storageMediaId(storageKey, fallback);
    return id ? `/api/files/${encodeURIComponent(id)}/content` : fallback;
}

export type StorageImageSize = 32 | 160 | 640 | 1600;

/** A size variant shares the original file's session-bound access ticket. */
export function storageMediaThumbnailUrl(value: string, size?: StorageImageSize) {
    if (!size || !storageMediaId(undefined, value)) return value;
    const url = new URL(value, typeof window === "undefined" ? "http://localhost" : window.location.origin);
    url.pathname = url.pathname.replace(/\/content$/, "/thumbnail");
    url.searchParams.set("size", String(size));
    return value.startsWith("/") ? `${url.pathname}${url.search}` : url.toString();
}

/** Remove short-lived access URLs at every state/export boundary, leaving local Blobs intact. */
export function stableStorageMedia<T>(value: T): T {
    if (typeof value === "string") {
        if (value.startsWith("{") || value.startsWith("[")) {
            try { return JSON.stringify(stableStorageMedia(JSON.parse(value))) as T; } catch { /* Plain text, not serialized state. */ }
        }
        const stable = stableStorageMediaUrl(undefined, value);
        if (stable !== value) return stable as T;
        return value.replace(/(?:https?:\/\/[^\s"'<>\\]+)?\/(?:api|media)\/files\/[^/\s?#"'<>\\]+\/content\?[A-Za-z0-9_.~%=&+-]+/g, (url) => stableStorageMediaUrl(undefined, url)) as T;
    }
    if (Array.isArray(value)) return value.map((item) => stableStorageMedia(item)) as T;
    if (!value || typeof value !== "object" || Object.getPrototypeOf(value) !== Object.prototype) return value;
    const record = value as Record<string, unknown>;
    const key = typeof record.storageKey === "string" ? record.storageKey : undefined;
    const data = record.data && typeof record.data === "object" ? record.data as Record<string, unknown> : undefined;
    const coverKey = data && typeof data.storageKey === "string" ? data.storageKey : undefined;
    const mediaRecord = Boolean(storageMediaId(key) || Object.values(record).some((item) => typeof item === "string" && storageMediaId(undefined, item)));
    return Object.fromEntries(Object.entries(record).filter(([name]) => name !== "expiresAt" || !mediaRecord).map(([name, item]) => {
        if (key && sourceFields[name] && typeof item === "string") return [name, stableStorageMediaUrl(key, item)];
        if (name === "coverUrl" && coverKey && typeof item === "string" && (item === data?.url || item === data?.dataUrl)) return [name, stableStorageMediaUrl(coverKey, item)];
        return [name, stableStorageMedia(item)];
    })) as T;
}
