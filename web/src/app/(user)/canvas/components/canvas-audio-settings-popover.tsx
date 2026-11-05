"use client";

import { useEffect, useId, useMemo, useRef, useState, type RefObject } from "react";
import { createPortal } from "react-dom";
import { ArrowDown, ArrowUp, Settings2, X } from "lucide-react";
import { Button } from "antd";

import { AudioSettingsPanel, type AudioSettingKey, type AudioSettingValue } from "@/components/audio-settings-panel";
import { audioFormatLabel, audioSpeedLabel, audioVoiceLabel, glmTtsVoiceLabel, isGlmTtsModel, normalizeGlmTtsFormat, normalizeGlmTtsSpeed } from "@/lib/audio-generation";
import { canvasThemes } from "@/lib/canvas-theme";
import { isGrokTtsConfig, normalizeGrokTtsFormat, normalizeGrokTtsLanguage, normalizeGrokTtsSpeed } from "@/lib/grok-tts";
import { isMimoPresetTtsModel, isMimoTtsModel, isMimoVoiceCloneModel, isMimoVoiceDesignModel, mimoTtsVoiceLabel, normalizeMimoTtsFormat } from "@/lib/mimo-tts";
import { isGeminiConfig, isGeminiTtsModel } from "@/lib/gemini";
import { normalizeGeminiTtsVoice } from "@/lib/gemini-tts";
import { isSeedAudioModel, resolveSeedAudioConfig, seedAudioFormatOptions, seedAudioReferenceModeOptions, seedAudioVoiceOptions } from "@/lib/seed-audio";
import { useThemeStore } from "@/stores/use-theme-store";
import type { AiConfig } from "@/stores/use-config-store";
import { ResourceSinglePicker, type CanvasVideoResourceOption } from "./canvas-video-settings-popover";
import type { CanvasNodeMetadata } from "../types";

export type CanvasAudioSettingKey = AudioSettingKey;

type CanvasAudioSettingsPopoverProps = {
    config: AiConfig;
    onConfigChange: (key: CanvasAudioSettingKey, value: AudioSettingValue) => void;
    resourceOptions?: CanvasVideoResourceOption[];
    metadata?: CanvasNodeMetadata;
    onMetadataChange?: (patch: Partial<CanvasNodeMetadata>) => void;
    onSeedAudioReferenceOrderChange?: (oldIds: string[], newIds: string[]) => void;
    buttonClassName?: string;
    placement?: "topLeft" | "top" | "topRight" | "bottomLeft" | "bottom" | "bottomRight";
};

export function CanvasAudioSettingsPopover({ config, onConfigChange, resourceOptions = [], metadata, onMetadataChange, onSeedAudioReferenceOrderChange, buttonClassName, placement = "topLeft" }: CanvasAudioSettingsPopoverProps) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const buttonRef = useRef<HTMLSpanElement>(null);
    const panelRef = useRef<HTMLDivElement>(null);
    const [open, setOpen] = useState(false);
    const [buttonRect, setButtonRect] = useState<DOMRect | null>(null);
    const panelId = useId();

    const closeAndFocus = () => {
        setOpen(false);
        buttonRef.current?.querySelector<HTMLButtonElement>("button")?.focus();
    };

    useEffect(() => {
        if (!open) return;
        const syncPosition = () => setButtonRect(buttonRef.current?.getBoundingClientRect() || null);
        const closeOnOutsidePointer = (event: PointerEvent) => {
            const target = event.target;
            if (!(target instanceof Node)) return;
            if (buttonRef.current?.contains(target) || panelRef.current?.contains(target)) return;
            if (target instanceof Element && target.closest(".ant-select-dropdown")) return;
            setOpen(false);
        };
        const closeOnEscape = (event: KeyboardEvent) => {
            if (event.key !== "Escape" || panelRef.current?.querySelector(".ant-select-open")) return;
            event.preventDefault();
            event.stopPropagation();
            setOpen(false);
            buttonRef.current?.querySelector<HTMLButtonElement>("button")?.focus();
        };
        syncPosition();
        const focusFrame = requestAnimationFrame(() => panelRef.current?.focus());
        window.addEventListener("resize", syncPosition);
        window.addEventListener("scroll", syncPosition, true);
        window.visualViewport?.addEventListener("resize", syncPosition);
        window.visualViewport?.addEventListener("scroll", syncPosition);
        window.addEventListener("pointerdown", closeOnOutsidePointer, true);
        window.addEventListener("keydown", closeOnEscape, true);
        return () => {
            cancelAnimationFrame(focusFrame);
            window.removeEventListener("resize", syncPosition);
            window.removeEventListener("scroll", syncPosition, true);
            window.visualViewport?.removeEventListener("resize", syncPosition);
            window.visualViewport?.removeEventListener("scroll", syncPosition);
            window.removeEventListener("pointerdown", closeOnOutsidePointer, true);
            window.removeEventListener("keydown", closeOnEscape, true);
        };
    }, [open]);

    const audioOptions = useMemo(() => resourceOptions.filter((item) => item.kind === "audio"), [resourceOptions]);
    const cloneAudioNodeId = validCloneAudioNodeId(metadata?.mimoVoiceCloneAudioNodeId, audioOptions);

    return (
        <>
            <span ref={buttonRef} className="inline-flex min-w-0">
                <Button
                    size="small"
                    type="text"
                    className={buttonClassName || "!h-8 !max-w-[170px] !justify-start !rounded-full !px-2.5"}
                    style={{ background: theme.node.fill, color: theme.node.text }}
                    icon={<Settings2 className="size-3.5" />}
                    aria-haspopup="dialog"
                    aria-expanded={open}
                    aria-controls={open ? panelId : undefined}
                    title={audioSettingsSummary(config, cloneAudioNodeId, audioOptions, metadata)}
                    onClick={() => setOpen((current) => !current)}
                >
                    <span className="truncate">{audioSettingsSummary(config, cloneAudioNodeId, audioOptions, metadata)}</span>
                </Button>
            </span>
            {open && buttonRect ? (
                <AudioSettingsPortal
                    panelId={panelId}
                    buttonRect={buttonRect}
                    panelRef={panelRef}
                    placement={placement}
                    theme={theme}
                    config={config}
                    onConfigChange={onConfigChange}
                    audioOptions={audioOptions}
                    resourceOptions={resourceOptions}
                    cloneAudioNodeId={cloneAudioNodeId}
                    metadata={metadata}
                    onMetadataChange={onMetadataChange}
                    onSeedAudioReferenceOrderChange={onSeedAudioReferenceOrderChange}
                    onClose={closeAndFocus}
                />
            ) : null}
        </>
    );
}

function AudioSettingsPortal({ panelId, buttonRect, panelRef, placement, theme, config, onConfigChange, audioOptions, resourceOptions, cloneAudioNodeId, metadata, onMetadataChange, onSeedAudioReferenceOrderChange, onClose }: {
    panelId: string;
    buttonRect: DOMRect;
    panelRef: RefObject<HTMLDivElement | null>;
    placement: CanvasAudioSettingsPopoverProps["placement"];
    theme: (typeof canvasThemes)[keyof typeof canvasThemes];
    config: AiConfig;
    onConfigChange: CanvasAudioSettingsPopoverProps["onConfigChange"];
    audioOptions: CanvasVideoResourceOption[];
    resourceOptions: CanvasVideoResourceOption[];
    cloneAudioNodeId: string;
    metadata?: CanvasNodeMetadata;
    onMetadataChange?: CanvasAudioSettingsPopoverProps["onMetadataChange"];
    onSeedAudioReferenceOrderChange?: CanvasAudioSettingsPopoverProps["onSeedAudioReferenceOrderChange"];
    onClose: () => void;
}) {
    const gap = 8;
    const margin = 12;
    const viewport = window.visualViewport;
    const viewportLeft = viewport?.offsetLeft || 0;
    const viewportTop = viewport?.offsetTop || 0;
    const viewportWidth = viewport?.width || window.innerWidth;
    const viewportBottom = viewportTop + (viewport?.height || window.innerHeight);
    const width = Math.min(356, viewportWidth - margin * 2);
    const alignRight = placement?.endsWith("Right");
    const alignCenter = placement === "top" || placement === "bottom";
    const left = alignCenter ? buttonRect.left + buttonRect.width / 2 - width / 2 : alignRight ? buttonRect.right - width : buttonRect.left;
    const anchorTop = Math.max(viewportTop + margin, Math.min(viewportBottom - margin, buttonRect.top));
    const anchorBottom = Math.max(viewportTop + margin, Math.min(viewportBottom - margin, buttonRect.bottom));
    const above = Math.max(0, anchorTop - viewportTop - margin - gap);
    const below = Math.max(0, viewportBottom - anchorBottom - margin - gap);
    const topPlacement = placement?.startsWith("top") ? above >= Math.min(260, below) : below < Math.min(260, above);
    const style = {
        position: "fixed",
        zIndex: 1200,
        width,
        left: Math.max(viewportLeft + margin, Math.min(viewportLeft + viewportWidth - width - margin, left)),
        ...(topPlacement ? { bottom: window.innerHeight - anchorTop + gap, maxHeight: above } : { top: anchorBottom + gap, maxHeight: below }),
        background: theme.toolbar.panel,
        borderRadius: 12,
        border: `1px solid ${theme.toolbar.border}`,
        boxShadow: theme.overlay.shadow,
        padding: 18,
        overflowY: "auto",
        overscrollBehavior: "contain",
        color: theme.node.text,
    } as const;
    const model = config.model || config.audioModel || "";

    return createPortal(
        <div id={panelId} ref={panelRef} role="dialog" aria-labelledby={`${panelId}-title`} tabIndex={-1} className="canvas-image-settings-popover outline-none" style={style} onPointerDown={(event) => event.stopPropagation()} onMouseDown={(event) => event.stopPropagation()} onClick={(event) => event.stopPropagation()} onKeyDown={(event) => {
            if (event.key !== "Tab") return;
            const controls = Array.from(event.currentTarget.querySelectorAll<HTMLElement>('button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), summary, [tabindex="0"]')).filter((element) => element.getClientRects().length > 0);
            const first = controls[0];
            const last = controls[controls.length - 1];
            if (event.shiftKey && (document.activeElement === first || document.activeElement === event.currentTarget)) { event.preventDefault(); last?.focus(); }
            else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
        }}>
            <div className="space-y-4">
                <div className="flex items-center justify-between gap-3">
                    <div id={`${panelId}-title`} className="text-lg font-semibold">音频设置</div>
                    <Button type="text" size="small" style={{ color: theme.node.text }} aria-label="关闭音频设置" icon={<X className="size-4" />} onClick={onClose} />
                </div>
                {isMimoVoiceCloneModel(model) ? (
                    <ResourceSinglePicker label="参考音频" value={cloneAudioNodeId} options={audioOptions} placeholder="请选择音频节点" emptyText={audioOptions.length ? "请选择已连接音频" : "暂无已连接音频节点"} theme={theme} onChange={(value) => onMetadataChange?.({ mimoVoiceCloneAudioNodeId: value || undefined })} />
                ) : null}
                <AudioSettingsPanel
                    config={config}
                    onConfigChange={(key, value) => {
                        if (key === "seedAudio" && typeof value !== "string" && value.referenceMode !== undefined) {
                            const currentMode = resolveSeedAudioConfig(config.seedAudio).referenceMode;
                            const nextMode = value.referenceMode;
                            if (nextMode !== currentMode) {
                                const drafts = { audio: metadata?.seedAudioReferenceDrafts?.audio || [], image: metadata?.seedAudioReferenceDrafts?.image || [] };
                                if (currentMode === "audio" || currentMode === "image") drafts[currentMode] = metadata?.seedAudioReferenceNodeIds || [];
                                onMetadataChange?.({
                                    seedAudioReferenceDrafts: drafts,
                                    seedAudioReferenceNodeIds: nextMode === "audio" || nextMode === "image" ? drafts[nextMode] : [],
                                });
                            }
                        }
                        onConfigChange(key, value);
                    }}
                    theme={theme}
                    showTitle={false}
                    className="space-y-4"
                    seedAudioReferenceSelector={<SeedAudioReferencePicker config={config} metadata={metadata} options={resourceOptions} theme={theme} onMetadataChange={onMetadataChange} onOrderChange={onSeedAudioReferenceOrderChange} />}
                />
            </div>
        </div>,
        document.querySelector<HTMLElement>(".canvas-surface") || document.body,
    );
}

function SeedAudioReferencePicker({ config, metadata, options, theme, onMetadataChange, onOrderChange }: {
    config: AiConfig;
    metadata?: CanvasNodeMetadata;
    options: CanvasVideoResourceOption[];
    theme: (typeof canvasThemes)[keyof typeof canvasThemes];
    onMetadataChange?: CanvasAudioSettingsPopoverProps["onMetadataChange"];
    onOrderChange?: CanvasAudioSettingsPopoverProps["onSeedAudioReferenceOrderChange"];
}) {
    const mode = resolveSeedAudioConfig(config.seedAudio).referenceMode;
    const kind = mode === "image" ? "image" : "audio";
    const limit = kind === "audio" ? 3 : 1;
    const candidates = options.filter((option) => option.kind === kind);
    const selected = metadata?.seedAudioReferenceNodeIds || [];
    const missing = selected.filter((id) => !candidates.some((option) => option.nodeId === id));
    const update = (next: string[]) => {
        if (kind === "audio") onOrderChange?.(selected, next);
        onMetadataChange?.({
            seedAudioReferenceNodeIds: next,
            seedAudioReferenceDrafts: {
                audio: metadata?.seedAudioReferenceDrafts?.audio || [],
                image: metadata?.seedAudioReferenceDrafts?.image || [],
                [kind]: next,
            },
        });
    };
    const move = (index: number, offset: number) => {
        const next = [...selected];
        [next[index], next[index + offset]] = [next[index + offset], next[index]];
        update(next);
    };

    return (
        <div className="space-y-2">
            <div className="text-xs font-medium" style={{ color: theme.node.muted }}>参考{kind === "audio" ? "音频" : "图片"} · {selected.length}/{limit}</div>
            <p className="text-xs leading-5" style={{ color: theme.node.muted }}>{kind === "audio" ? "选择 1–3 条已连接音频，每条不超过 30 秒、10 MB。列表顺序对应 @音频1、@音频2、@音频3。" : "选择 1 张已连接图片，不超过 10 MB；支持 JPEG、PNG、WebP。"}</p>
            {selected.length ? (
                <ol className="space-y-1.5" aria-label="参考提交顺序">
                    {selected.map((id, index) => (
                        <li key={id} className="flex min-w-0 items-center gap-1 rounded-lg border px-2 py-1" style={{ borderColor: theme.node.stroke }}>
                            <span className="shrink-0 text-xs" style={{ color: theme.node.muted }}>{kind === "audio" ? `@音频${index + 1}` : "图片"}</span>
                            <span className={`min-w-0 flex-1 truncate text-xs${missing.includes(id) ? " text-[var(--ant-color-error)]" : ""}`} title={candidates.find((option) => option.nodeId === id)?.label || id}>{candidates.find((option) => option.nodeId === id)?.label || `失效参考：${id}`}</span>
                            {kind === "audio" ? <>
                                <Button type="text" size="small" disabled={!onMetadataChange || index === 0} aria-label={`上移参考音频 ${index + 1}`} icon={<ArrowUp className="size-3.5" />} onClick={() => move(index, -1)} />
                                <Button type="text" size="small" disabled={!onMetadataChange || index === selected.length - 1} aria-label={`下移参考音频 ${index + 1}`} icon={<ArrowDown className="size-3.5" />} onClick={() => move(index, 1)} />
                            </> : null}
                            <Button type="text" size="small" disabled={!onMetadataChange} aria-label={`移除参考${kind === "audio" ? "音频" : "图片"} ${index + 1}`} icon={<X className="size-3.5" />} onClick={() => update(selected.filter((value) => value !== id))} />
                        </li>
                    ))}
                </ol>
            ) : <p role="alert" className="text-xs text-[var(--ant-color-error)]">请选择参考{kind === "audio" ? "音频" : "图片"}后再生成。</p>}
            {selected.length > limit ? <p role="alert" className="text-xs text-[var(--ant-color-error)]">参考数量超过上限，请移除多余选择。</p> : null}
            {missing.length ? <p role="alert" className="text-xs leading-5 text-[var(--ant-color-error)]">已选参考已断开、删除或尚未完成。编号和顺序已保留，请重新连接，或移除失效选择。</p> : null}
            {candidates.length ? <div className="max-h-40 space-y-1 overflow-y-auto overscroll-contain" aria-label="已连接参考资源">
                {candidates.map((option) => {
                    const active = selected.includes(option.nodeId);
                    return <label key={option.nodeId} className="flex min-h-9 cursor-pointer items-center gap-2 rounded-lg px-2 text-xs hover:bg-[var(--surface-hover)] has-[:disabled]:cursor-not-allowed has-[:disabled]:opacity-50" style={{ background: active ? theme.toolbar.activeBg : undefined }}>
                        <input type="checkbox" className="size-4 shrink-0 accent-[var(--ring)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--ring)]" checked={active} disabled={!onMetadataChange || (!active && selected.length >= limit)} onChange={() => update(active ? selected.filter((id) => id !== option.nodeId) : [...selected, option.nodeId])} />
                        <span className="min-w-0 truncate" title={option.label}>{option.label}</span>
                    </label>;
                })}
            </div> : <p className="text-xs leading-5" style={{ color: theme.node.muted }}>暂无可用参考，请先连接已完成的{kind === "audio" ? "音频" : "图片"}节点。</p>}
        </div>
    );
}


function validCloneAudioNodeId(value: string | undefined, options: CanvasVideoResourceOption[]) {
    if (value && options.some((item) => item.nodeId === value)) return value;
    return options.length === 1 ? options[0].nodeId : "";
}

function audioSettingsSummary(config: AiConfig, cloneAudioNodeId: string, audioOptions: CanvasVideoResourceOption[], metadata?: CanvasNodeMetadata) {
    const model = config.model || config.audioModel || "";
    if (isSeedAudioModel(model)) {
        const seed = resolveSeedAudioConfig(config.seedAudio);
        const mode = seedAudioReferenceModeOptions.find((option) => option.value === seed.referenceMode)?.label || seed.referenceMode;
        const voice = seedAudioVoiceOptions.find((option) => option.value === seed.speaker)?.label || seed.speaker || "未选音色";
        const reference = seed.referenceMode === "voice" ? voice : seed.referenceMode === "audio" || seed.referenceMode === "image" ? `${mode} ${metadata?.seedAudioReferenceNodeIds?.length || 0}/${seed.referenceMode === "audio" ? 3 : 1}` : mode;
        const format = seedAudioFormatOptions.find((option) => option.value === seed.format)?.label || seed.format.toUpperCase();
        return `${reference} · ${format} · 语速 ${seed.speechRate > 0 ? "+" : ""}${seed.speechRate}`;
    }
    if (isGeminiTtsModel(model) && isGeminiConfig(config, model)) return normalizeGeminiTtsVoice(config.geminiTtsVoice);
    if (isGlmTtsModel(model)) return `${glmTtsVoiceLabel(config.glmTtsVoice)} · ${normalizeGlmTtsFormat(config.glmTtsFormat).toUpperCase()} · ${normalizeGlmTtsSpeed(config.glmTtsSpeed)}x`;
    if (isGrokTtsConfig(config, model)) return `${config.grokTtsVoice || "eve"} · ${normalizeGrokTtsLanguage(config.grokTtsLanguage)} · ${normalizeGrokTtsFormat(config.grokTtsFormat).toUpperCase()} · ${normalizeGrokTtsSpeed(config.grokTtsSpeed)}x`;
    if (!isMimoTtsModel(model)) return `${audioVoiceLabel(config.audioVoice)} · ${audioFormatLabel(config.audioFormat)} · ${audioSpeedLabel(config.audioSpeed)}`;
    const format = normalizeMimoTtsFormat(config.mimoTtsFormat).toUpperCase();
    if (isMimoPresetTtsModel(model)) return `${mimoTtsVoiceLabel(config.mimoTtsVoice)} · ${format}`;
    if (isMimoVoiceDesignModel(model)) return `音色设计 · ${format}`;
    if (isMimoVoiceCloneModel(model)) return `${audioOptions.find((item) => item.nodeId === cloneAudioNodeId)?.label || "参考音频"} · ${format}`;
    return format;
}
