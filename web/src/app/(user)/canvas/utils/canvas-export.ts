import { saveAs } from "file-saver";
import { StaleSessionError } from "@/lib/auth-required";
import { useUserStore } from "@/stores/use-user-store";

import { createZip } from "@/lib/zip";
import { getMediaBlob, uploadMediaFile } from "@/services/file-storage";
import { getImageBlob, uploadImage } from "@/services/image-storage";
import type { CanvasExportAsset, CanvasExportFile } from "../export-types";
import type { CanvasProject } from "../stores/use-canvas-store";
import { stableStorageMedia, storageMediaId } from "@/lib/storage-media";

export async function exportCanvasProjects(projects: CanvasProject[], fileName = "无限画布") {
    useUserStore.getState().requireLogin();
    const zipFiles: { name: string; data: BlobPart }[] = [];
    const exportedProjects = await Promise.all(
        projects.map(async (project) => {
            const files: CanvasExportAsset[] = [];
            await Promise.all(
                [...collectStorageKeys(project)].map(async (storageKey) => {
                    const blob = storageKey.startsWith("image:") ? await getImageBlob(storageKey) : await getMediaBlob(storageKey);
                    if (!blob) return;
                    const path = `projects/${project.id}/files/${safeFileName(storageKey)}.${fileExtension(blob.type, storageKey)}`;
                    files.push({ storageKey, path, mimeType: blob.type || "application/octet-stream", bytes: blob.size });
                    zipFiles.push({ name: path, data: blob });
                }),
            );
            return { project, files };
        }),
    );

    const data: CanvasExportFile = { app: "infinite-canvas", version: 3, exportedAt: new Date().toISOString(), projects: exportedProjects };
    const zip = await createZip([{ name: "projects.json", data: JSON.stringify(stableStorageMedia(data), null, 2) }, ...zipFiles]);
    saveAs(zip, `${safeFileName(fileName)}.zip`);
}

type RestoredArchiveMedia = { storageKey: string; url: string };

export async function restoreCanvasArchiveMedia(data: CanvasExportFile, zip: Map<string, Blob>) {
    let session = useUserStore.getState();
    if (session.token && !session.user?.id) await session.hydrateUser();
    session = useUserStore.getState();
    session.requireLogin();
    const assertSession = () => {
        const current = useUserStore.getState();
        if (current.token !== session.token || current.sessionId !== session.sessionId || current.sessionVersion !== session.sessionVersion) throw new StaleSessionError();
    };
    const restored = new Map<string, RestoredArchiveMedia>();
    const files = new Map(data.projects.flatMap((item) => item.files.map((file) => [file.storageKey, file] as const)));
    for (const item of files.values()) {
        assertSession();
        const blob = zip.get(item.path);
        if (!blob) throw new Error("压缩包缺少媒体文件");
        const typedBlob = blob.type ? blob : blob.slice(0, blob.size, item.mimeType);
        const image = item.mimeType.startsWith("image/") || item.storageKey.startsWith("image:");
        const media = image ? await uploadImage(typedBlob) : await uploadMediaFile(typedBlob, "imported-media");
        assertSession();
        restored.set(item.storageKey, media);
    }
    return data.projects.map((item) => ({ ...remapArchiveMedia(item.project, restored), flowId: undefined, flowRevision: 0, metadataRevision: 0, workspaceRevision: 0 }));
}

function remapArchiveMedia<T>(value: T, restored: Map<string, RestoredArchiveMedia>, inheritedMedia = false, keyReference = false): T {
    if (typeof value === "string" && keyReference) return (restored.get(value)?.storageKey || value) as T;
    if (Array.isArray(value)) return value.map((item) => remapArchiveMedia(item, restored, inheritedMedia, keyReference)) as T;
    if (!value || typeof value !== "object") return value;
    const record = value as Record<string, unknown>;
    const kind = record.type || record.kind;
    const media = kind === "text" ? false : inheritedMedia || typeof kind === "string" && ["image", "panorama", "video", "videoCompose", "audio"].includes(kind);
    let reference = typeof record.storageKey === "string" ? restored.get(record.storageKey) : undefined;
    if (!reference) {
        for (const [name, item] of Object.entries(record)) {
            if (typeof item !== "string" || !(name === "url" || name === "dataUrl" || name === "content" && media)) continue;
            const id = storageMediaId(undefined, item);
            if (id && restored.has(`server:${id}`)) { reference = restored.get(`server:${id}`); break; }
        }
    }
    const result = Object.fromEntries(Object.entries(record).map(([name, item]) => {
        if (name === "storageKey" && reference) return [name, reference.storageKey];
        if (typeof item === "string" && (["url", "dataUrl", "coverUrl", "thumbnailUrl"].includes(name) || name === "content" && media)) {
            const id = storageMediaId(undefined, item);
            const replacement = id ? restored.get(`server:${id}`) : undefined;
            const primary = name === "url" || name === "dataUrl" || name === "content";
            if (replacement || primary && reference) return [name, (replacement || reference)!.url];
        }
        return [name, remapArchiveMedia(item, restored, media, name === "references" || /storage_?keys?$/i.test(name))];
    }));
    if (reference) { result.storageKey = reference.storageKey; delete result.expiresAt; }
    return result as T;
}


function collectStorageKeys(value: unknown, keys = new Set<string>(), inheritedMedia = false, keyReference = false): Set<string> {
    if (typeof value === "string" && keyReference && /^(?:server|image|file|video|audio|asset-video|asset-audio):/.test(value)) keys.add(value);
    if (Array.isArray(value)) {
        value.forEach((item) => collectStorageKeys(item, keys, inheritedMedia, keyReference));
        return keys;
    }
    if (!value || typeof value !== "object") return keys;
    const record = value as Record<string, unknown>;
    const kind = record.type || record.kind;
    const media = kind === "text" ? false : inheritedMedia || typeof kind === "string" && ["image", "panorama", "video", "videoCompose", "audio"].includes(kind);
    for (const [name, item] of Object.entries(record)) {
        if (typeof item === "string" && (["url", "dataUrl", "coverUrl", "thumbnailUrl"].includes(name) || name === "content" && media)) {
            const id = storageMediaId(undefined, item);
            if (id) keys.add(`server:${id}`);
        } else collectStorageKeys(item, keys, media, name === "references" || /storage_?keys?$/i.test(name));
    }
    return keys;
}

function safeFileName(value: string) {
    return value.replace(/[\\/:*?"<>|]/g, "_");
}

function fileExtension(mimeType: string, storageKey: string) {
    if (mimeType.includes("png")) return "png";
    if (mimeType.includes("jpeg")) return "jpg";
    if (mimeType.includes("webp")) return "webp";
    if (mimeType.includes("gif")) return "gif";
    if (mimeType.includes("mp4")) return "mp4";
    if (mimeType.includes("webm")) return "webm";
    return storageKey.startsWith("image:") ? "png" : "bin";
}
