import { authenticatedFetch } from "@/services/api/request";
import { REQUEST_TIMEOUT_MS } from "@/lib/request-timeout";

export async function extractMediaAudio(source: Blob | { storageKey: string }) {
    let request: RequestInit;
    if (source instanceof Blob) {
        const body = new FormData();
        body.append("file", source, "video");
        request = { method: "POST", body };
    } else {
        request = { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(source) };
    }
    const response = await authenticatedFetch("/api/media/extract-audio", request, REQUEST_TIMEOUT_MS.compose);
    if (!response.ok || !response.headers.get("Content-Type")?.startsWith("audio/wav")) {
        const payload = (await response.json().catch(() => null)) as { msg?: string } | null;
        throw new Error(payload?.msg || "分离音频失败");
    }
    const blob = await response.blob();
    return { blob, durationMs: Number(response.headers.get("X-Audio-Duration-Ms")) || 0, mimeType: "audio/wav" as const };
}
