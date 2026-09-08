import { normalizeSeedanceRatio } from "@/lib/seedance-video";

export const MINIMAX_CHANNEL_PROTOCOL = "h32api" as const;
export const miniMaxModels = ["MiniMax-H3"] as const;

export function isMiniMaxChannel(channel?: { protocol?: string }) {
    return channel?.protocol === MINIMAX_CHANNEL_PROTOCOL;
}

export function isMiniMaxH3Model(modelName: string) {
    return modelName.trim().toLowerCase() === "minimax-h3";
}

export function normalizeMiniMaxH3Resolution(value: string) {
    const resolution = value.trim().toLowerCase().replace(/p$/, "");
    return ["1080", "2k", "4k"].includes(resolution) ? "2K" : "768P";
}

export function normalizeMiniMaxH3Duration(value: string) {
    const seconds = Math.floor(Number(value) || 5);
    return Math.max(4, Math.min(15, seconds));
}

export function normalizeMiniMaxH3Ratio(value: string) {
    return normalizeSeedanceRatio(value);
}
