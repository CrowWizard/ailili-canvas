import { normalizeSeedanceRatio } from "@/lib/seedance-video";

export function isWan3VideoModel(modelName: string) {
    const model = modelName
        .trim()
        .toLowerCase()
        .replace(/[._/]+/g, "-");
    return model === "wan3" || model.startsWith("wan3-") || model.startsWith("wan-3-");
}

export const wan3VideoResolutionOptions = [
    { value: "480", label: "480p" },
    { value: "720", label: "720p" },
    { value: "1080", label: "1080p" },
] as const;

export function normalizeWan3ResolutionValue(value: string) {
    const resolution = value.trim().toLowerCase().replace(/p$/, "");
    return wan3VideoResolutionOptions.some((item) => item.value === resolution) ? resolution : "720";
}

export function normalizeWan3Resolution(value: string) {
    return `${normalizeWan3ResolutionValue(value)}P`;
}

export function normalizeWan3Seconds(value: string) {
    const seconds = Math.floor(Number(value) || 5);
    return Math.max(1, Math.min(30, seconds));
}

export function normalizeWan3Ratio(value: string) {
    const ratio = normalizeSeedanceRatio(value);
    return ratio === "adaptive" ? "16:9" : ratio;
}
