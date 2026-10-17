"use client";

import { downloadRemoteMedia } from "@/services/file-storage";
import { fetchStorageMedia, resolveStorageMediaUrl } from "@/services/media-access";
import { storageMediaId } from "@/lib/storage-media";
import { authenticatedFetch } from "@/services/api/request";

export type VideoFramePosition = "first" | "last" | "current";

export async function captureVideoFrame(source: string, position: VideoFramePosition, currentTime: number) {
    source = await resolveStorageMediaUrl(undefined, source);
    try {
        return await captureFromSource(source, position, currentTime);
    } catch (error) {
        const id = storageMediaId(undefined, source);
        if (id) {
            const response = await authenticatedFetch(source, { method: "HEAD" });
            if (response.status === 410) return captureFromSource(await resolveStorageMediaUrl(`server:${id}`, "", { force: true }), position, currentTime);
            throw error;
        }
        if (!/^https?:\/\//i.test(source)) throw error;
        let blob: Blob;
        try {
            const response = await fetchStorageMedia(source);
            if (!response.ok) throw error;
            blob = await response.blob();
        } catch {
            blob = await downloadRemoteMedia(source);
        }
        const objectUrl = URL.createObjectURL(blob);
        try {
            return await captureFromSource(objectUrl, position, currentTime);
        } finally {
            URL.revokeObjectURL(objectUrl);
        }
    }
}

async function captureFromSource(source: string, position: VideoFramePosition, currentTime: number) {
    const video = document.createElement("video");
    video.crossOrigin = "anonymous";
    video.muted = true;
    video.playsInline = true;
    video.preload = "auto";
    try {
        const metadataLoaded = waitForVideo(video, "loadedmetadata");
        video.src = source;
        video.load();

        await metadataLoaded;
        const endTime = Math.max(0, video.duration - 0.001);
        const time = position === "first" ? 0 : position === "last" ? endTime : Math.min(currentTime, endTime);
        if (time) {
            const seeked = waitForVideo(video, "seeked");
            video.currentTime = time;
            await seeked;
        } else if (video.readyState < HTMLMediaElement.HAVE_CURRENT_DATA) {
            await waitForVideo(video, "loadeddata");
        }

        const canvas = document.createElement("canvas");
        canvas.width = video.videoWidth;
        canvas.height = video.videoHeight;
        canvas.getContext("2d")!.drawImage(video, 0, 0);
        return await new Promise<Blob>((resolve, reject) => canvas.toBlob((result) => (result ? resolve(result) : reject(new Error("Failed to capture video frame"))), "image/png"));
    } finally {
        video.removeAttribute("src");
        video.load();
    }
}

function waitForVideo(video: HTMLVideoElement, eventName: "loadedmetadata" | "loadeddata" | "seeked") {
    return new Promise<void>((resolve, reject) => {
        const finish = () => {
            video.removeEventListener(eventName, finish);
            video.removeEventListener("error", fail);
            resolve();
        };
        const fail = () => {
            video.removeEventListener(eventName, finish);
            video.removeEventListener("error", fail);
            reject(new Error("Failed to read video frame"));
        };
        video.addEventListener(eventName, finish);
        video.addEventListener("error", fail);
    });
}
