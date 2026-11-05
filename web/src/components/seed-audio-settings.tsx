"use client";

import { Input, InputNumber, Select, Switch, type SelectProps } from "antd";
import { useId, useState, type ReactNode } from "react";

import type { SettingsPanelTheme } from "@/components/image-settings-panel";
import {
    resolveSeedAudioConfig,
    seedAudioFormatOptions,
    seedAudioReferenceModeOptions,
    seedAudioSampleRates,
    seedAudioVoiceOptions,
    type SeedAudioConfig,
} from "@/lib/seed-audio";
import type { AiConfig } from "@/stores/use-config-store";

const voiceGroups: NonNullable<SelectProps<string>["options"]> = Array.from(new Set(seedAudioVoiceOptions.map((voice) => voice.category))).map((category) => ({
    label: category,
    options: seedAudioVoiceOptions.filter((voice) => voice.category === category).map((voice) => ({
        value: voice.value,
        label: voice.label,
        searchText: `${voice.label} ${category} ${voice.value}`,
    })),
}));

export function SeedAudioSettings({ config, onChange, onInstructionsChange, theme, referenceSelector, globalDefaults = false }: {
    config: AiConfig;
    onChange: (patch: Partial<SeedAudioConfig>) => void;
    onInstructionsChange: (value: string) => void;
    theme: SettingsPanelTheme;
    referenceSelector?: ReactNode;
    globalDefaults?: boolean;
}) {
    const seed = resolveSeedAudioConfig(config.seedAudio);
    const fieldId = useId();
    const [sampleRateNotice, setSampleRateNotice] = useState("");
    const [customSpeaker, setCustomSpeaker] = useState(false);
    const knownVoice = seedAudioVoiceOptions.some((voice) => voice.value === seed.speaker);
    const showCustomSpeaker = customSpeaker || Boolean(seed.speaker && !knownVoice);
    const sampleRates = seedAudioSampleRates(seed.format);
    const popupProps = { classNames: { popup: { root: "seed-audio-select-popup" } }, styles: { popup: { root: { zIndex: 1300 } } } };

    return (
        <div className="min-w-0 space-y-4">
            <Field label="参考方式" htmlFor={`${fieldId}-mode`} color={theme.node.muted}>
                <Select
                    {...popupProps}
                    id={`${fieldId}-mode`}
                    className="w-full"
                    value={seed.referenceMode}
                    options={[...seedAudioReferenceModeOptions]}
                    onChange={(referenceMode: SeedAudioConfig["referenceMode"]) => onChange({ referenceMode })}
                />
            </Field>
            {seed.referenceMode === "free" ? <p className="text-xs leading-5" style={{ color: theme.node.muted }}>用提示词描述对白、音效和氛围；需要说出的正文请放在引号内。</p> : null}
            {seed.referenceMode === "voice" ? (
                <Field label="音色" htmlFor={`${fieldId}-voice`} color={theme.node.muted}>
                    <Select
                        {...popupProps}
                        id={`${fieldId}-voice`}
                        className="w-full"
                        placeholder="搜索官方音色名称、分类或 ID"
                        value={knownVoice ? seed.speaker : undefined}
                        options={voiceGroups}
                        showSearch={{ filterOption: (input, option) => String(option?.searchText || option?.label || "").toLowerCase().includes(input.toLowerCase()) }}
                        onChange={(speaker: string) => { setCustomSpeaker(false); onChange({ speaker }); }}
                        notFoundContent="没有匹配的官方音色，可填写已有音色 ID"
                    />
                    <button type="button" className="text-xs underline underline-offset-4 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--ring)]" style={{ color: theme.node.muted }} aria-expanded={showCustomSpeaker} onClick={() => setCustomSpeaker((current) => !current)}>
                        使用已有复刻音色 ID
                    </button>
                    {showCustomSpeaker ? (
                        <Input aria-label="已有复刻音色 ID" placeholder="输入供应商提供的 speaker ID" value={seed.speaker} onChange={(event) => onChange({ speaker: event.target.value })} />
                    ) : null}
                    {!seed.speaker.trim() ? <p role="alert" className="text-xs text-[var(--ant-color-error)]">请选择音色或填写已有 speaker ID。</p> : null}
                    <p className="text-xs leading-5" style={{ color: theme.node.muted }}>音色能否使用取决于渠道账号权限。</p>
                </Field>
            ) : null}
            {seed.referenceMode === "audio" || seed.referenceMode === "image" ? (
                globalDefaults ? <p className="text-xs leading-5" style={{ color: theme.node.muted }}>参考{seed.referenceMode === "audio" ? "音频" : "图片"}请在画布节点中连接并选择；账号默认设置只保存参考方式。</p> : referenceSelector
            ) : null}
            <Field label="格式" htmlFor={`${fieldId}-format`} color={theme.node.muted}>
                <Select
                    {...popupProps}
                    id={`${fieldId}-format`}
                    className="w-full"
                    value={seed.format}
                    options={[...seedAudioFormatOptions]}
                    onChange={(format: SeedAudioConfig["format"]) => {
                        const resetRate = seed.sampleRate !== 0 && !seedAudioSampleRates(format).includes(seed.sampleRate);
                        onChange(resetRate ? { format, sampleRate: 0 } : { format });
                        setSampleRateNotice(resetRate ? "原采样率不适用于此格式，已重置为自动。可在高级设置中重新选择。" : "");
                    }}
                />
                {sampleRateNotice ? <p role="status" className="text-xs leading-5" style={{ color: theme.node.muted }}>{sampleRateNotice}</p> : null}
            </Field>
            <Field label="语速 · speech_rate" htmlFor={`${fieldId}-speech`} color={theme.node.muted}>
                <InputNumber id={`${fieldId}-speech`} className="!w-full" value={seed.speechRate} min={-50} max={100} precision={0} step={1} onChange={(value) => { if (value !== null) onChange({ speechRate: Math.max(-50, Math.min(100, Math.round(Number(value)))) }); }} />
                <p className="text-xs leading-5" style={{ color: theme.node.muted }}>整数 −50～100；0 为原始语速，负值减慢，正值加快。</p>
            </Field>
            <Field label="声音指令" htmlFor={`${fieldId}-instructions`} color={theme.node.muted}>
                <Input.TextArea id={`${fieldId}-instructions`} autoSize={{ minRows: 2, maxRows: 5 }} value={config.audioInstructions || ""} placeholder="例如：轻声自然地说话，结尾略微上扬。" onChange={(event) => onInstructionsChange(event.target.value)} />
                <p className="text-xs leading-5" style={{ color: theme.node.muted }}>追加声音和表演要求；与主提示词合计最多 3000 字符。</p>
            </Field>
            <details className="border-t pt-3" style={{ borderColor: theme.node.stroke }}>
                <summary className="cursor-pointer py-1 text-sm font-medium focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--ring)]">高级设置</summary>
                <div className="mt-3 space-y-4">
                    <Field label="采样率" htmlFor={`${fieldId}-sample`} color={theme.node.muted}>
                        <Select {...popupProps} id={`${fieldId}-sample`} className="w-full" value={seed.sampleRate} options={[{ value: 0, label: "自动" }, ...sampleRates.filter((rate) => rate !== 0).map((rate) => ({ value: rate, label: `${rate.toLocaleString()} Hz` }))]} onChange={(sampleRate: number) => { onChange({ sampleRate }); setSampleRateNotice(""); }} />
                    </Field>
                    <Field label="音量 · loudness_rate" htmlFor={`${fieldId}-loudness`} color={theme.node.muted}>
                        <InputNumber id={`${fieldId}-loudness`} className="!w-full" value={seed.loudnessRate} min={-50} max={100} precision={0} step={1} onChange={(value) => { if (value !== null) onChange({ loudnessRate: Math.max(-50, Math.min(100, Math.round(Number(value)))) }); }} />
                        <p className="text-xs" style={{ color: theme.node.muted }}>−50～100；0 为不调整。</p>
                    </Field>
                    <Field label="音调 · pitch_rate" htmlFor={`${fieldId}-pitch`} color={theme.node.muted}>
                        <InputNumber id={`${fieldId}-pitch`} className="!w-full" value={seed.pitchRate} min={-12} max={12} precision={0} step={1} onChange={(value) => { if (value !== null) onChange({ pitchRate: Math.max(-12, Math.min(12, Math.round(Number(value)))) }); }} />
                        <p className="text-xs" style={{ color: theme.node.muted }}>−12～12；0 为不调整。</p>
                    </Field>
                    <Toggle label="字幕时间戳" checked={seed.enableSubtitle} onChange={(enableSubtitle) => onChange({ enableSubtitle })} />
                    <Toggle label="音频生成水印" checked={seed.aigcWatermark} onChange={(aigcWatermark) => onChange({ aigcWatermark })} />
                    <Toggle label="生成标识元数据" checked={seed.metadataWatermark} onChange={(metadataWatermark) => onChange({ metadataWatermark })} />
                </div>
            </details>
        </div>
    );
}

function Field({ label, htmlFor, color, children }: { label: string; htmlFor: string; color: string; children: ReactNode }) {
    return <div className="space-y-2"><label htmlFor={htmlFor} className="block text-xs font-medium" style={{ color }}>{label}</label>{children}</div>;
}

function Toggle({ label, checked, onChange }: { label: string; checked: boolean; onChange: (checked: boolean) => void }) {
    const id = useId();
    return <div className="flex items-center justify-between gap-3 text-sm"><label htmlFor={id}>{label}</label><Switch id={id} size="small" checked={checked} onChange={onChange} /></div>;
}
