import type { AiConfig } from "@/stores/use-config-store";
import type { VideoReferenceInput } from "@/services/api/video";
import { normalizeResolutionToken, normalizeSeedanceRatio } from "@/lib/seedance-video";

export type VideoInputLimit = {
    maxCount: number;
    maxBytes: number;
    minSeconds: number;
    maxSeconds: number;
    maxTotalSeconds: number;
};
export type VideoInputRole = "first_frame" | "last_frame" | "reference_image" | "reference_video" | "reference_audio";
export type VideoCapability = {
    version: number;
    template: string;
    output: {
        minSeconds: number;
        maxSeconds: number;
        secondsOptions?: number[];
        omitResolution?: boolean;
        omitRatio?: boolean;
        ratios: string[];
        resolutions: string[];
        smartDuration: boolean;
        generateAudio: boolean;
    };
    inputs: Record<VideoInputRole, VideoInputLimit>;
    combinations: {
        maxReferenceCount: number;
        maxInputVideoAndOutputSeconds: number;
        allowAudioOnlyReference: boolean;
        framesExclusiveWithReferences: boolean;
        lastFrameRequiresFirst: boolean;
    };
};

export function parseVideoCapability(raw?: string): VideoCapability | null {
    try {
        const rule = JSON.parse(raw || "{}").video as VideoCapability | undefined;
        if (!rule || rule.version !== 1 || typeof rule.template !== "string") return null;
        if (!/^seedance-2\.(0(?:-fast|-mini)?|5)-(openai|metadata)$/.test(rule.template) &&
            rule.template !== "wan3.0-openai" && rule.template !== "wangpai-wan3") return null;
        const output = rule.output;
        if (!output || !Number.isFinite(output.minSeconds) || !Number.isFinite(output.maxSeconds) ||
            output.minSeconds <= 0 || Math.ceil(output.minSeconds) > Math.floor(output.maxSeconds)) return null;
        if (output.secondsOptions !== undefined && (!Array.isArray(output.secondsOptions) ||
            !output.secondsOptions.length || output.secondsOptions.some((value) => (
                !Number.isInteger(value) || value < output.minSeconds || value > output.maxSeconds
            )))) return null;
        if (![output.ratios, output.resolutions].every((items) => (
            Array.isArray(items) && items.length > 0 && items.every((item) => typeof item === "string" && item)
        ))) return null;
        if (!rule.inputs || !rule.combinations) return null;
        const roles: VideoInputRole[] = ["first_frame", "last_frame", "reference_image", "reference_video", "reference_audio"];
        if (roles.some((role) => !rule.inputs[role] || !Number.isInteger(rule.inputs[role].maxCount))) return null;
        return rule;
    } catch {
        return null;
    }
}

export function videoCapabilityGeneratesAudio(config: AiConfig, rule: VideoCapability) {
    const channelId = config.videoChannelId || config.activeChannelId;
    const channel = config.publicChannels?.find((item) => item.id === channelId);
    return rule.output.generateAudio && channel?.protocol !== "openai-seedance-tun";
}

export function normalizeVideoCapabilityConfig(config: AiConfig, rule: VideoCapability | null): AiConfig {
    if (!rule) return config;
    const { output } = rule;
    const resolution = normalizeResolutionToken(config.vquality);
    const ratio = normalizeSeedanceRatio(config.size);
    const seconds = Number(config.videoSeconds);
    let duration = Math.max(
        Math.ceil(output.minSeconds), Math.min(Math.floor(output.maxSeconds), Math.floor(seconds) || 6),
    );
    if (output.secondsOptions?.length) {
        duration = output.secondsOptions.reduce((nearest, value) => (
            Math.abs(value - duration) < Math.abs(nearest - duration) ? value : nearest
        ));
    }
    const videoSeconds = seconds === -1 && output.smartDuration ? "-1" : String(duration);
    return {
        ...config,
        videoSeconds,
        vquality: output.resolutions.includes(resolution) ? resolution : output.resolutions[0],
        size: output.ratios.includes(ratio) ? ratio : output.ratios[0],
        videoGenerateAudio: String(videoCapabilityGeneratesAudio(config, rule) && config.videoGenerateAudio === "true"),
    };
}

const roleLabels: Record<VideoInputRole, string> = {
    first_frame: "首帧", last_frame: "尾帧", reference_image: "参考图片",
    reference_video: "参考视频", reference_audio: "参考音频",
};

export function videoInputLimitHint(role: VideoInputRole, limit: VideoInputLimit) {
    const label = roleLabels[role];
    if (!limit.maxCount) return `不支持${label}`;
    const parts = [`${label}最多 ${limit.maxCount} 个`];
    if (limit.minSeconds > 0 && limit.maxSeconds > 0) parts.push(`单条 ${limit.minSeconds}–${limit.maxSeconds} 秒`);
    else if (limit.maxSeconds > 0) parts.push(`单条不超过 ${limit.maxSeconds} 秒`);
    else if (limit.minSeconds > 0) parts.push(`单条至少 ${limit.minSeconds} 秒`);
    if (limit.maxTotalSeconds > 0) parts.push(`累计不超过 ${limit.maxTotalSeconds} 秒`);
    if (limit.maxBytes > 0) parts.push(`单个不超过 ${Math.round(limit.maxBytes / 1_000_000)} MB`);
    return parts.join("，");
}

function videoInputError(role: VideoInputRole, items: Array<{ name?: string; durationMs?: number; bytes?: number }>, limit: VideoInputLimit) {
    const label = roleLabels[role];
    if (items.length > limit.maxCount) return videoInputLimitHint(role, limit);
    let total = 0;
    for (const [index, item] of items.entries()) {
        if (item.bytes && limit.maxBytes > 0 && item.bytes > limit.maxBytes) return `${label}${index + 1} 超过大小上限`;
        // 未取得时长的素材交给服务端读取缓存或探测，不把未知值当成零秒拒绝。
        if (!item.durationMs || item.durationMs <= 0) continue;
        const seconds = item.durationMs / 1000;
        if (limit.minSeconds > 0 && seconds < limit.minSeconds || limit.maxSeconds > 0 && seconds > limit.maxSeconds) {
            return `${label}${index + 1} 时长超出限制：${videoInputLimitHint(role, limit)}`;
        }
        total += seconds;
    }
    return limit.maxTotalSeconds > 0 && total > limit.maxTotalSeconds ? `${label}累计时长不能超过 ${limit.maxTotalSeconds} 秒` : "";
}

export function videoCapabilityReferenceError(rule: VideoCapability | null, input: VideoReferenceInput, seconds: string) {
    if (!rule) return "";
    const groups = {
        first_frame: input.firstFrame ? [input.firstFrame] : [], last_frame: input.lastFrame ? [input.lastFrame] : [],
        reference_image: input.references || [], reference_video: input.videoReferences || [], reference_audio: input.audioReferences || [],
    };
    for (const role of Object.keys(groups) as VideoInputRole[]) {
        const error = videoInputError(role, groups[role], rule.inputs[role]);
        if (error) return error;
    }
    const combo = rule.combinations;
    const frames = groups.first_frame.length + groups.last_frame.length;
    const refs = groups.reference_image.length + groups.reference_video.length + groups.reference_audio.length;
    if (combo.lastFrameRequiresFirst && input.lastFrame && !input.firstFrame) return "尾帧需要同时提供首帧";
    if (combo.framesExclusiveWithReferences && frames && refs) return "首尾帧不能与普通参考素材同时使用";
    if (!combo.allowAudioOnlyReference && groups.reference_audio.length && !groups.reference_image.length &&
        !groups.reference_video.length && !frames) return "参考音频需要同时提供参考图片或参考视频";
    if (combo.maxReferenceCount > 0 && frames + refs > combo.maxReferenceCount) return `参考素材合计不能超过 ${combo.maxReferenceCount} 个`;
    const videoSeconds = groups.reference_video.reduce((total, item) => total + (item.durationMs || 0) / 1000, 0);
    if (combo.maxInputVideoAndOutputSeconds > 0 && Number(seconds) > 0 &&
        videoSeconds + Number(seconds) > combo.maxInputVideoAndOutputSeconds) {
        return `参考视频累计时长与生成时长之和不能超过 ${combo.maxInputVideoAndOutputSeconds} 秒`;
    }
    return "";
}
