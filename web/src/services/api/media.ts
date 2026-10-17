import { authenticatedFetch } from "@/services/api/request";

export async function extractMediaAudio(file: Blob) {
    const body = new FormData();
    body.append("file", file, "video");
    const response = await authenticatedFetch("/api/media/extract-audio", { method: "POST", body });
    if (!response.ok || !response.headers.get("Content-Type")?.startsWith("audio/wav")) {
        const payload = (await response.json().catch(() => null)) as { msg?: string } | null;
        throw new Error(payload?.msg || "分离音频失败");
    }
    const blob = await response.blob();
    return { blob, durationMs: Number(response.headers.get("X-Audio-Duration-Ms")) || 0, mimeType: "audio/wav" as const };
}
