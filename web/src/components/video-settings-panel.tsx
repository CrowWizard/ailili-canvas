"use client";

import { type CSSProperties, type ReactNode } from "react";
import { Input, InputNumber, Slider, Switch } from "antd";

import { ImageSettingsTheme, type SettingsPanelTheme } from "@/components/image-settings-panel";
import {
    boolConfig,
    isSeedance25Model,
    isSeedanceFastOrMiniModel,
    isSeedanceVideoModel,
    isSeedanceVideoConfig,
    normalizeSeedanceDurationForModel,
    normalizeSeedanceRatio,
    normalizeSeedanceResolution,
    seedancePixelLabel,
    seedanceRatioOptions,
    seedanceResolutionOptionsForModel,
} from "@/lib/seedance-video";
import { COGVIDEOX3_DURATIONS, isCogVideoX3Model, modelKey, normalizeCogVideoX3Duration, supportsVideoAudioGeneration } from "@/lib/video-model-capabilities";
import { GROK_VIDEO_MAX_SECONDS, isGrokVideoModel } from "@/lib/grok-video";
import { isWan3VideoModel, normalizeWan3ResolutionValue, wan3VideoResolutionOptions } from "@/lib/wan3-video";
import { channelIdForActiveModel, publicChannelForActiveModel, useVideoCapability, type AiConfig } from "@/stores/use-config-store";
import { normalizeVideoCapabilityConfig, videoCapabilityGeneratesAudio, type VideoCapability } from "@/lib/video-capability";

export const videoResolutionOptions = [
    { value: "720", label: "720p" },
    { value: "480", label: "480p" },
    { value: "1080", label: "1080p" },
    { value: "2k", label: "2K" },
    { value: "4k", label: "4K" },
];
const ratioOptions = [
    { value: "auto", label: "Auto" },
    { value: "16:9", label: "16:9" },
    { value: "4:3", label: "4:3" },
    { value: "1:1", label: "1:1" },
    { value: "3:4", label: "3:4" },
    { value: "9:16", label: "9:16" },
    { value: "21:9", label: "21:9" },
] as const;
const resolutionButtonOptions = videoResolutionOptions;
const klingV26ModeOptions = [
    { value: "std", title: "标准模式", desc: "(720P 无声)" },
    { value: "pro", title: "专业模式", desc: "(1080P 音频)" },
] as const;
const klingV3ModeOptions = [
    { value: "std", title: "720P", desc: "" },
    { value: "pro", title: "1080P", desc: "" },
    { value: "4k", title: "4K", desc: "" },
] as const;
const klingV26RatioOptions = seedanceRatioOptions.slice(0, 3);
const klingV26DurationOptions = [5, 10] as const;
const klingV26RatioLabels: Record<string, string> = {
    "16:9": "1280x720",
    "9:16": "720x1280",
    "1:1": "960x960",
};

type VideoSettingsPanelProps = {
    config: AiConfig;
    modelName?: string;
    onConfigChange: (key: "vquality" | "size" | "videoSeconds" | "videoMode" | "videoNegativePrompt" | "videoGenerateAudio" | "videoWatermark", value: string) => void;
    theme: SettingsPanelTheme;
    showTitle?: boolean;
    className?: string;
    hideNegativePrompt?: boolean;
    visualOnly?: boolean;
};

export function VideoSettingsPanel({ config, modelName, onConfigChange, theme, showTitle = true, className = "w-[300px] space-y-3 rounded-2xl px-1 py-0.5", hideNegativePrompt = false, visualOnly = false }: VideoSettingsPanelProps) {
    const capability = useVideoCapability(modelName || config.model || config.videoModel);
    if (capability) {
        return <CapabilityVideoSettingsPanel config={config} capability={capability} theme={theme}
            onConfigChange={onConfigChange} showTitle={showTitle} className={className} visualOnly={visualOnly} />;
    }
    if (isAPIMartKlingV26Config(config, modelName || config.model || config.videoModel) || isAPIMartKlingV3Config(config, modelName || config.model || config.videoModel)) {
        return <KlingV26VideoSettingsPanel config={config} modelName={modelName} onConfigChange={onConfigChange} theme={theme} showTitle={showTitle} className={className} hideNegativePrompt={hideNegativePrompt} visualOnly={visualOnly} />;
    }
    if (isSeedanceVideoConfig(config)) {
        return <SeedanceVideoSettingsPanel config={config} modelName={modelName} onConfigChange={onConfigChange} theme={theme} showTitle={showTitle} className={className} visualOnly={visualOnly} />;
    }

    const model = modelName || config.videoModel || config.model;
    const wan3Video = isWan3VideoModel(model);
    const cogVideoX3 = isCogVideoX3Model(model);
    const grokVideo = isGrokVideoModel(model);
    const maxDuration = grokVideo ? GROK_VIDEO_MAX_SECONDS : 30;
    const minDuration = wan3Video ? 2 : 1;
    const seconds = cogVideoX3 ? normalizeCogVideoX3Duration(config.videoSeconds) : config.videoSeconds || "6";
    const duration = Math.max(minDuration, Math.min(maxDuration, Math.floor(Number(seconds) || 6)));
    const resolution = wan3Video ? normalizeWan3ResolutionValue(config.vquality) : normalizeVideoResolutionValue(config.vquality);
    const ratio = normalizeSeedanceRatio(config.size);
    const audioGenerationEnabled = supportsVideoAudioGeneration(model);
    const generateAudio = boolConfig(config.videoGenerateAudio, false);
    const updateResolution = (value: string) => {
        const nextResolution = wan3Video ? normalizeWan3ResolutionValue(value) : normalizeVideoResolutionValue(value);
        onConfigChange("vquality", nextResolution);
        onConfigChange("size", videoSizeForResolution(nextResolution, config.size));
    };

    return (
        <ImageSettingsTheme theme={theme}>
            <div className={className} style={{ color: theme.node.text }} onMouseDown={(event) => event.stopPropagation()}>
                {showTitle ? <div className="text-base font-semibold">视频设置</div> : null}
                <SettingGroup title="比例" color={theme.node.muted}>
                    <div className="grid grid-cols-4 gap-1.5">
                        {ratioOptions.slice(0, 4).map((item) => (
                            <RatioOption
                                key={item.value}
                                label={item.label}
                                ratio={item.value}
                                selected={ratio === (item.value === "auto" ? "adaptive" : item.value)}
                                theme={theme}
                                onClick={() => onConfigChange("size", item.value === "auto" ? "auto" : videoSizeForResolution(resolution, item.value))}
                            />
                        ))}
                    </div>
                    <div className="mx-auto mt-1.5 grid w-3/4 grid-cols-3 gap-1.5">
                        {ratioOptions.slice(4).map((item) => (
                            <RatioOption
                                key={item.value}
                                label={item.label}
                                ratio={item.value}
                                selected={ratio === (item.value === "auto" ? "adaptive" : item.value)}
                                theme={theme}
                                onClick={() => onConfigChange("size", item.value === "auto" ? "auto" : videoSizeForResolution(resolution, item.value))}
                            />
                        ))}
                    </div>
                </SettingGroup>
                <SettingGroup title="清晰度" color={theme.node.muted}>
                    <div className="grid grid-cols-2 gap-1.5">
                        {(wan3Video ? wan3VideoResolutionOptions : resolutionButtonOptions).map((item) => (
                            <ConfigChoice key={item.value} selected={resolution === item.value} theme={theme} onClick={() => updateResolution(item.value)}>
                                {item.label}
                            </ConfigChoice>
                        ))}
                    </div>
                </SettingGroup>
                {!visualOnly ? (
                    <>
                        <SettingGroup title="视频时长" color={theme.node.muted}>
                            <DurationSlider
                                value={duration}
                                min={cogVideoX3 ? 5 : minDuration}
                                max={cogVideoX3 ? 10 : maxDuration}
                                options={cogVideoX3 ? COGVIDEOX3_DURATIONS.map(Number) : undefined}
                                theme={theme}
                                onChange={(value) => onConfigChange("videoSeconds", String(value))}
                            />
                        </SettingGroup>
                        {audioGenerationEnabled ? <BinaryChoice label="生成音频" checked={generateAudio} theme={theme} onChange={(checked) => onConfigChange("videoGenerateAudio", String(checked))} /> : null}
                    </>
                ) : null}
            </div>
        </ImageSettingsTheme>
    );
}

function CapabilityVideoSettingsPanel({ config, capability, theme, onConfigChange, showTitle, className, visualOnly }:
    VideoSettingsPanelProps & { capability: VideoCapability }) {
    const selected = normalizeVideoCapabilityConfig(config, capability);
    const { output } = capability;
    return (
        <ImageSettingsTheme theme={theme}>
            <div className={className} style={{ color: theme.node.text }} onMouseDown={(event) => event.stopPropagation()}>
                {showTitle ? <div className="text-base font-semibold">视频设置</div> : null}
                {!output.omitResolution ? <SettingGroup title="清晰度" color={theme.node.muted}>
                    <div className="grid grid-cols-3 gap-2">
                        {output.resolutions.map((value) => (
                            <OptionPill key={value} selected={selected.vquality === value} theme={theme}
                                onClick={() => onConfigChange("vquality", value)}>{value}</OptionPill>
                        ))}
                    </div>
                </SettingGroup> : null}
                {!output.omitRatio ? <SettingGroup title="比例" color={theme.node.muted}>
                    <div className="grid grid-cols-3 gap-2">
                        {output.ratios.map((value) => (
                            <RatioOption key={value} label={value === "adaptive" ? "自适应" : value} ratio={value}
                                selected={selected.size === value} theme={theme}
                                onClick={() => onConfigChange("size", value)} />
                        ))}
                    </div>
                </SettingGroup> : null}
                {!visualOnly ? <>
                    <SettingGroup title="视频时长" color={theme.node.muted}>
                        <DurationSlider value={Number(selected.videoSeconds) === -1 ? output.minSeconds : Number(selected.videoSeconds)}
                            min={Math.ceil(output.minSeconds)} max={Math.floor(output.maxSeconds)}
                            options={output.secondsOptions} theme={theme}
                            onChange={(value) => onConfigChange("videoSeconds", String(value))} />
                        <div className="text-xs" style={{ color: theme.node.muted }}>
                            {output.secondsOptions?.length ? output.secondsOptions.join("／") : `${output.minSeconds}–${output.maxSeconds}`} 秒
                        </div>
                    </SettingGroup>
                    {videoCapabilityGeneratesAudio(config, capability) ? <AudioGenerationSetting checked={selected.videoGenerateAudio === "true"}
                        theme={theme} onChange={(checked) => onConfigChange("videoGenerateAudio", String(checked))} /> : null}
                    {capability.template.startsWith("seedance-") ? <SwitchRow label="添加水印"
                        checked={boolConfig(config.videoWatermark, false)} theme={theme}
                        onChange={(checked) => onConfigChange("videoWatermark", String(checked))} /> : null}
                </> : null}
            </div>
        </ImageSettingsTheme>
    );
}

function KlingV26VideoSettingsPanel({ config, modelName, onConfigChange, theme, showTitle, className, hideNegativePrompt, visualOnly }: VideoSettingsPanelProps) {
    const isV3 = isAPIMartKlingV3Config(config, modelName || config.model || config.videoModel);
    const mode = isV3 && config.videoMode === "4k" ? "4k" : config.videoMode === "pro" ? "pro" : "std";
    const ratio = normalizeKlingV26Ratio(config.size);
    const duration = isV3 ? normalizeKlingV3Duration(config.videoSeconds) : normalizeKlingV26Duration(config.videoSeconds);
    const generateAudio = boolConfig(config.videoGenerateAudio, false);

    return (
        <ImageSettingsTheme theme={theme}>
            <div className={className} style={{ color: theme.node.text }} onMouseDown={(event) => event.stopPropagation()}>
                {showTitle ? <div className="text-base font-semibold">视频设置</div> : null}
                {hideNegativePrompt || visualOnly ? null : (
                    <SettingGroup title="负面提示词" color={theme.node.muted}>
                        <Input.TextArea
                            value={config.videoNegativePrompt || ""}
                            placeholder="描述不希望出现在视频中的内容"
                            autoSize={{ minRows: 3, maxRows: 6 }}
                            className="rounded-xl placeholder:!text-[var(--canvas-placeholder)] placeholder:!opacity-55"
                            style={{ background: theme.node.fill, borderColor: theme.node.stroke, color: theme.node.text, WebkitTextFillColor: theme.node.text, "--canvas-placeholder": theme.node.placeholder } as CSSProperties}
                            onMouseDown={(event) => event.stopPropagation()}
                            onChange={(event) => onConfigChange("videoNegativePrompt", event.target.value)}
                        />
                    </SettingGroup>
                )}
                <SettingGroup title="模式选择" color={theme.node.muted}>
                    <div className={`grid gap-2.5 ${isV3 ? "grid-cols-3" : "grid-cols-2"}`}>
                        {(isV3 ? klingV3ModeOptions : klingV26ModeOptions).map((item) => (
                            <button
                                key={item.value}
                                type="button"
                                className="flex min-h-10 cursor-pointer flex-col items-center justify-center rounded-lg border bg-transparent px-2 text-xs leading-4 transition hover:brightness-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--ring)]"
                                aria-pressed={mode === item.value}
                                style={{ background: mode === item.value ? theme.toolbar.activeBg : theme.node.panel, borderColor: mode === item.value ? theme.node.activeStroke : theme.node.stroke, color: theme.node.text }}
                                onMouseDown={(event) => event.stopPropagation()}
                                onClick={() => onConfigChange("videoMode", item.value)}
                            >
                                <span>{item.title}</span>
                                <span>{item.desc}</span>
                            </button>
                        ))}
                    </div>
                </SettingGroup>
                <SettingGroup title="比例" color={theme.node.muted}>
                    <div className={`grid gap-2 ${isV3 ? "grid-cols-3" : "grid-cols-2"}`}>
                        {klingV26RatioOptions.map((item) => (
                            <button
                                key={item.value}
                                type="button"
                                className="canvas-video-choice canvas-video-ratio-button canvas-video-ratio-button--meta h-12 cursor-pointer rounded-lg border bg-transparent px-1 text-xs transition hover:brightness-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--ring)]"
                                aria-pressed={ratio === item.value}
                                style={{ background: ratio === item.value ? theme.toolbar.activeBg : theme.node.panel, borderColor: ratio === item.value ? theme.node.activeStroke : theme.node.stroke, color: theme.node.text }}
                                onMouseDown={(event) => event.stopPropagation()}
                                onClick={() => onConfigChange("size", item.value)}
                            >
                                <span className="canvas-video-ratio-preview">
                                    <SizePreview width={ratioPreview(item.value).width} height={ratioPreview(item.value).height} color={theme.node.text} />
                                </span>
                                <span className="canvas-video-ratio-label">{item.label}</span>
                                <span className="canvas-video-ratio-meta">{klingV26RatioLabels[item.value]}</span>
                            </button>
                        ))}
                    </div>
                </SettingGroup>
                {!visualOnly ? (
                    <>
                        <SettingGroup title="时长" color={theme.node.muted}>
                            <DurationSlider
                                value={duration}
                                min={isV3 ? 3 : 5}
                                max={isV3 ? 15 : 10}
                                options={isV3 ? undefined : klingV26DurationOptions}
                                theme={theme}
                                onChange={(value) => onConfigChange("videoSeconds", String(value))}
                            />
                        </SettingGroup>
                        <AudioGenerationSetting checked={generateAudio} hint={isV3 ? undefined : "仅专业模式，仅一张参考图可用"} theme={theme} onChange={(checked) => onConfigChange("videoGenerateAudio", String(checked))} />
                    </>
                ) : null}
            </div>
        </ImageSettingsTheme>
    );
}

function SeedanceVideoSettingsPanel({ config, modelName, onConfigChange, theme, showTitle, className, visualOnly }: VideoSettingsPanelProps) {
    const model = modelName || config.model || config.videoModel;
    const resolution = normalizeSeedanceResolution(config.vquality, model);
    const resolutionOptions = seedanceResolutionOptionsForModel(model);
    const resolutionGridClass = resolutionOptions.length === 4 ? "grid-cols-4" : resolutionOptions.length === 2 ? "grid-cols-2" : "grid-cols-3";
    const ratio = normalizeSeedanceRatio(config.size);
    const duration = normalizeSeedanceDurationForModel(config.videoSeconds, model);
    const maxDuration = isSeedance25Model(model) ? 30 : 15;
    const audioGenerationEnabled = !isSeedanceVideoModel(model) && supportsVideoAudioGeneration(model);
    const generateAudio = boolConfig(config.videoGenerateAudio, false);
    const watermark = boolConfig(config.videoWatermark, false);

    return (
        <ImageSettingsTheme theme={theme}>
            <div className={className} style={{ color: theme.node.text }} onMouseDown={(event) => event.stopPropagation()}>
                {showTitle ? <div className="text-base font-semibold">视频设置</div> : null}
                <SettingGroup title="分辨率" color={theme.node.muted}>
                    <div className={`grid gap-2 ${resolutionGridClass}`}>
                        {resolutionOptions.map((item) => (
                            <OptionPill key={item.value} selected={resolution === item.value} theme={theme} onClick={() => onConfigChange("vquality", item.value)}>
                                {item.label}
                            </OptionPill>
                        ))}
                    </div>
                    {isSeedanceFastOrMiniModel(model) ? <div className="text-[11px] leading-4 opacity-55">{model.toLowerCase().includes("mini") ? "mini 模型支持 480p、720p。" : "fast 模型仅支持 720p。"}</div> : null}
                </SettingGroup>
                <SettingGroup title="比例" color={theme.node.muted}>
                    <div className="grid grid-cols-3 gap-2">
                        {seedanceRatioOptions.map((item) => (
                            <button
                                key={item.value}
                                type="button"
                                className="canvas-video-choice canvas-video-ratio-button canvas-video-ratio-button--meta h-12 cursor-pointer rounded-lg border bg-transparent px-1 text-xs transition hover:brightness-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--ring)]"
                                aria-pressed={ratio === item.value}
                                style={{ background: ratio === item.value ? theme.toolbar.activeBg : theme.node.panel, borderColor: ratio === item.value ? theme.node.activeStroke : theme.node.stroke, color: theme.node.text }}
                                onMouseDown={(event) => event.stopPropagation()}
                                onClick={() => onConfigChange("size", item.value)}
                            >
                                <span className="canvas-video-ratio-preview">
                                    <SizePreview width={ratioPreview(item.value).width} height={ratioPreview(item.value).height} color={theme.node.text} />
                                </span>
                                <span className="canvas-video-ratio-label">{item.label}</span>
                                <span className="canvas-video-ratio-meta">{item.value === "adaptive" ? "adaptive" : seedancePixelLabel(resolution, item.value)}</span>
                            </button>
                        ))}
                    </div>
                </SettingGroup>
                {!visualOnly ? (
                    <>
                        <SettingGroup title="时长" color={theme.node.muted}>
                            <DurationSlider
                                value={duration}
                                min={4}
                                max={maxDuration}
                                theme={theme}
                                onChange={(value) => onConfigChange("videoSeconds", String(value))}
                            />
                        </SettingGroup>
                        {audioGenerationEnabled ? <AudioGenerationSetting checked={generateAudio} theme={theme} onChange={(checked) => onConfigChange("videoGenerateAudio", String(checked))} /> : null}
                        <SettingGroup title="输出" color={theme.node.muted}>
                            <div className="grid gap-2 rounded-xl border p-2.5" style={{ borderColor: theme.node.stroke }}>
                                <SwitchRow label="添加水印" checked={watermark} theme={theme} onChange={(checked) => onConfigChange("videoWatermark", String(checked))} />
                            </div>
                        </SettingGroup>
                    </>
                ) : null}
            </div>
        </ImageSettingsTheme>
    );
}

export function videoResolutionLabel(value: string) {
    const resolution = normalizeVideoResolutionValue(value);
    return resolution.toLowerCase().endsWith("k") ? resolution : `${resolution}p`;
}

export function videoSizeLabel(value: string) {
    const ratio = normalizeSeedanceRatio(value);
    if (value === "adaptive" || value === "auto") return "自适应";
    if (ratio === value) return seedanceRatioOptions.find((item) => item.value === ratio)?.label || ratio;
    const presetRatio = seedanceRatioOptions.find((item) => item.value !== "adaptive" && videoResolutionOptions.some((resolution) => seedancePixelLabel(resolution.value, item.value) === value));
    if (presetRatio) return presetRatio.label;
    const size = normalizeVideoSizeValue(value);
    return size;
}

export function videoSecondsLabel(value: string) {
    if (String(value).trim() === "-1") return "智能";
    return `${value || "6"}s`;
}

export function normalizeVideoSizeValue(value: string) {
    if (value === "auto") return "auto";
    if (/^\d+x\d+$/.test(value || "")) return value;
    return ["9:16", "2:3", "3:4"].includes(value) ? "720x1280" : "1280x720";
}

export function normalizeVideoResolutionValue(value: string) {
    if (value === "480p" || value === "low") return "480";
    if (value === "720p" || value === "auto" || value === "high" || value === "medium") return "720";
    return value.replace(/p$/i, "") || "720";
}

export function videoSizeForResolution(resolution: string, size: string) {
    const ratio = normalizeSeedanceRatio(size);
    if (ratio === "adaptive") return "auto";
    const normalizedResolution = normalizeVideoResolutionValue(resolution);
    if (!videoResolutionOptions.some((item) => item.value === normalizedResolution.toLowerCase())) return normalizeVideoSizeValue(size);
    return seedancePixelLabel(normalizedResolution, ratio);
}

export function videoSizeOptions(resolution: string) {
    const normalizedResolution = normalizeVideoResolutionValue(resolution);
    return seedanceRatioOptions.map((item) => {
        const value = item.value === "adaptive" ? "auto" : seedancePixelLabel(normalizedResolution, item.value);
        return { value, label: value };
    });
}

function OptionPill({ selected, disabled = false, theme, onClick, children }: { selected: boolean; disabled?: boolean; theme: SettingsPanelTheme; onClick: () => void; children: ReactNode }) {
    return (
        <button
            type="button"
            disabled={disabled}
            className="canvas-video-choice h-8 cursor-pointer rounded-lg border px-2 text-xs transition hover:brightness-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--ring)] disabled:cursor-not-allowed disabled:opacity-35"
            aria-pressed={selected}
            style={{ background: selected ? theme.toolbar.activeBg : theme.node.panel, borderColor: selected ? theme.node.activeStroke : theme.node.stroke, color: theme.node.text }}
            onMouseDown={(event) => event.stopPropagation()}
            onClick={onClick}
        >
            {children}
        </button>
    );
}

function SettingGroup({ title, color, children }: { title: string; color: string; children: ReactNode }) {
    return (
        <div className="space-y-2">
            <div className="text-[11px] font-medium" style={{ color }}>
                {title}
            </div>
            {children}
        </div>
    );
}

function RatioOption({ label, ratio, selected, theme, onClick }: { label: string; ratio: string; selected: boolean; theme: SettingsPanelTheme; onClick: () => void }) {
    const preview = ratioPreview(ratio === "auto" ? "adaptive" : ratio);
    return (
        <button
            type="button"
            className="canvas-video-choice canvas-video-ratio-button h-14 min-w-0 rounded-lg border bg-transparent text-xs transition hover:brightness-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--ring)]"
            aria-pressed={selected}
            style={{ background: selected ? theme.toolbar.activeBg : theme.node.panel, borderColor: selected ? theme.node.activeStroke : theme.node.stroke, color: theme.node.text }}
            onMouseDown={(event) => event.stopPropagation()}
            onClick={onClick}
        >
            <span className="canvas-video-ratio-preview">
                {ratio === "auto" ? <span className="size-3 rounded-[2px] border" style={{ borderColor: theme.node.muted }} /> : <SizePreview width={preview.width} height={preview.height} color={theme.node.text} />}
            </span>
            <span className="canvas-video-ratio-label">{label}</span>
        </button>
    );
}

function DurationSlider({ value, min, max, options, theme, onChange }: {
    value: number;
    min: number;
    max: number;
    options?: readonly number[];
    theme: SettingsPanelTheme;
    onChange: (value: number) => void;
}) {
    const normalize = (next: number) => {
        const bounded = Math.max(min, Math.min(max, Math.floor(next)));
        return options?.reduce((best, item) => (
            Math.abs(item - bounded) < Math.abs(best - bounded) ? item : best
        ), options[0]) ?? bounded;
    };
    const updateDuration = (next: number | null) => {
        if (next !== null && Number.isFinite(next)) onChange(normalize(next));
    };
    const seconds = normalize(value);

    return (
        <div className="grid grid-cols-[1fr_auto] items-center gap-3">
            <Slider
                ariaLabelForHandle="视频时长（秒）"
                min={min}
                max={max}
                disabled={min === max}
                step={options ? null : 1}
                marks={options ? Object.fromEntries(options.map((item) => [item, ""])) : undefined}
                value={seconds}
                tooltip={{ open: false }}
                styles={{ rail: { background: theme.node.stroke }, track: { background: theme.node.text }, handle: { borderColor: theme.node.text, background: theme.node.text } }}
                onChange={updateDuration}
            />
            <div className="flex h-7 min-w-12 items-center justify-center gap-0 rounded-md border px-1" style={{ background: theme.node.fill, borderColor: theme.node.stroke, color: theme.node.text }}>
                <InputNumber
                    aria-label="视频时长（秒）"
                    value={seconds}
                    min={min}
                    max={max}
                    precision={0}
                    controls={false}
                    variant="borderless"
                    size="small"
                    className="canvas-video-choice"
                    style={{ width: 32, color: theme.node.text }}
                    onChange={updateDuration}
                />
                <span className="canvas-video-choice text-[10px] opacity-60">s</span>
            </div>
        </div>
    );
}

function BinaryChoice({ label, checked, theme, onChange }: { label: string; checked: boolean; theme: SettingsPanelTheme; onChange: (checked: boolean) => void }) {
    return (
        <SettingGroup title={label} color={theme.node.muted}>
            <div className="grid grid-cols-2 gap-2">
                <ConfigChoice selected={checked} theme={theme} onClick={() => onChange(true)}>
                    开启
                </ConfigChoice>
                <ConfigChoice selected={!checked} theme={theme} onClick={() => onChange(false)}>
                    关闭
                </ConfigChoice>
            </div>
        </SettingGroup>
    );
}

function ConfigChoice({ selected, theme, onClick, children }: { selected: boolean; theme: SettingsPanelTheme; onClick: () => void; children: ReactNode }) {
    return (
        <button
            type="button"
            className="canvas-video-choice h-8 rounded-lg border text-xs transition hover:brightness-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--ring)]"
            aria-pressed={selected}
            style={{ background: selected ? theme.toolbar.activeBg : theme.node.panel, borderColor: selected ? theme.node.activeStroke : theme.node.stroke, color: selected ? theme.node.text : theme.node.muted }}
            onMouseDown={(event) => event.stopPropagation()}
            onClick={onClick}
        >
            {children}
        </button>
    );
}

function SizePreview({ width, height, color }: { width: number; height: number; color: string }) {
    if (!width || !height) return null;
    const longSide = Math.max(width, height);
    const previewWidth = Math.max(10, Math.round((width / longSide) * 26));
    const previewHeight = Math.max(10, Math.round((height / longSide) * 26));
    return <span className="rounded-[3px] border" style={{ width: previewWidth, height: previewHeight, borderColor: color }} />;
}

function ratioPreview(ratio: string) {
    if (ratio === "9:16") return { width: 9, height: 16 };
    if (ratio === "1:1") return { width: 1, height: 1 };
    if (ratio === "4:3") return { width: 4, height: 3 };
    if (ratio === "3:4") return { width: 3, height: 4 };
    if (ratio === "21:9") return { width: 21, height: 9 };
    if (ratio === "adaptive") return { width: 0, height: 0 };
    return { width: 16, height: 9 };
}

function SwitchRow({ label, checked, theme, onChange }: { label: string; checked: boolean; theme: SettingsPanelTheme; onChange: (checked: boolean) => void }) {
    return (
        <div className="flex h-8 items-center justify-between gap-3">
            <span className="text-xs" style={{ color: theme.node.text }}>
                {label}
            </span>
            <span onMouseDown={(event) => event.stopPropagation()}>
                <Switch aria-label={label} size="small" checked={checked} onChange={onChange} />
            </span>
        </div>
    );
}

function AudioGenerationSetting({ checked, hint, theme, onChange }: { checked: boolean; hint?: string; theme: SettingsPanelTheme; onChange: (checked: boolean) => void }) {
    return (
        <SettingGroup title="音频生成" color={theme.node.muted}>
            <div className="grid gap-2 rounded-xl border p-2.5" style={{ borderColor: theme.node.stroke }}>
                <SwitchRow label="是否生成与视频同步的AI音频" checked={checked} theme={theme} onChange={onChange} />
                {hint ? <div className="text-[11px] leading-4 opacity-55">{hint}</div> : null}
            </div>
        </SettingGroup>
    );
}

export function isAPIMartKlingV26Config(config: AiConfig, modelName: string) {
    return isAPIMartKlingConfig(config, modelName, "kling-v2-6");
}

export function isAPIMartKlingV3Config(config: AiConfig, modelName: string) {
    return isAPIMartKlingConfig(config, modelName, "kling-v3");
}

export function isAPIMartKlingMotionControlConfig(config: AiConfig, modelName: string) {
    return isProviderKlingConfig(config, modelName, "kling-v2-6-motion-control", "apimart");
}

function isAPIMartKlingConfig(config: AiConfig, modelName: string, key: string) {
    return isProviderKlingConfig(config, modelName, key, "apimart");
}

function isProviderKlingConfig(config: AiConfig, modelName: string, key: string, provider: string) {
    const model = modelName || config.model || config.videoModel;
    if (modelKey(model) !== key) return false;
    const scopedConfig = { ...config, model, videoModel: model };
    const channelId = channelIdForActiveModel(scopedConfig);
    const channels = config.channelMode === "remote" ? config.publicChannels : [publicChannelForActiveModel(scopedConfig)];
    const channel = channels.find((item) => (item?.id || "") === channelId) || channels[0];
    return channel?.protocol === provider;
}

function normalizeKlingV26Ratio(value: string) {
    const normalized = String(value || "")
        .trim()
        .toLowerCase();
    if (["9:16", "720x1280", "1080x1920"].includes(normalized)) return "9:16";
    if (["1:1", "1024x1024", "1080x1080"].includes(normalized)) return "1:1";
    return "16:9";
}

function normalizeKlingV26Duration(value: string) {
    return String(value).trim() === "10" ? 10 : 5;
}

function normalizeKlingV3Duration(value: string) {
    const seconds = Math.floor(Number(value) || 3);
    return Math.max(3, Math.min(15, seconds));
}

function readSizeDimensions(size: string) {
    if (size === "auto") return { width: 0, height: 0 };
    const match = size.match(/^(\d+)x(\d+)$/);
    return { width: Number(match?.[1]) || 1280, height: Number(match?.[2]) || 720 };
}
