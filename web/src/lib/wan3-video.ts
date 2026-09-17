import { normalizeSeedanceRatio } from "@/lib/seedance-video";

export function isWan3VideoModel(modelName: string) {
    const model = modelName.trim().toLowerCase().replace(/[._/]+/g, "-");
    return model === "wan3" || model.startsWith("wan3-") || model.startsWith("wan-3-");
}

export function normalizeWan3Resolution(value: string) {
    const resolution = value.trim().toLowerCase().replace(/p$/, "");
    if (resolution === "480") return "480P";
    if (resolution === "1080") return "1080P";
    if (resolution === "2k") return "2K";
    if (resolution === "4k") return "4K";
    return "720P";
}

export function normalizeWan3Seconds(value: string) {
    const seconds = Math.floor(Number(value) || 5);
    return Math.max(1, Math.min(30, seconds));
}

export function normalizeWan3Ratio(value: string) {
    const ratio = normalizeSeedanceRatio(value);
    return ratio === "adaptive" ? "16:9" : ratio;
}
