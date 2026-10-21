"use client";

import { useEffect, useId, useMemo, useState, type CSSProperties } from "react";
import { Gem } from "lucide-react";
import { Grid, Tooltip } from "antd";

import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
import { cn } from "@/lib/utils";
import { filterModelsByCapability, useConfigStore, type AiConfig, type ModelCapability } from "@/stores/use-config-store";
import { describeModelPrice, modelTypeLabels } from "@/lib/model-pricing";
import type { ModelPrice } from "@/services/api/billing";
import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";

type ModelPickerProps = {
    config: AiConfig;
    value?: string;
    channelId?: string;
    capability?: ModelCapability;
    onChange: (model: string, channelId?: string) => void;
    className?: string;
    fullWidth?: boolean;
    placeholder?: string;
    disabled?: boolean;
    onMissingConfig?: () => void;
};

export function ModelPicker({ config, value, channelId, capability, onChange, className, fullWidth = false, placeholder = "选择模型", disabled = false, onMissingConfig }: ModelPickerProps) {
    const pickerId = useId();
    const [open, setOpen] = useState(false);
    const [previewKey, setPreviewKey] = useState<string | null>(null);
    const screens = Grid.useBreakpoint();
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const modelCosts = useConfigStore((state) => state.publicSettings?.modelChannel.modelCosts);
    const channelOptions = useMemo(() => {
        const baseModels = capability === "image" ? config.imageModels : capability === "video" ? config.videoModels : capability === "audio" ? config.audioModels : capability === "text" ? config.textModels : config.models;
        const remoteModels = value && !baseModels.includes(value) ? [...baseModels, value] : baseModels;
        const remoteOptions = remoteModels.map((model) => ({ key: model, channelId: "", channelName: "后台私有渠道", protocol: "openai" as const, model }));
        const channelOptions = (config.publicChannels ?? []).flatMap((channel) =>
            (channel.models ?? []).map((model) => ({ key: `${channel.id}::${model}`, channelId: channel.id, channelName: channel.name || "云端渠道", protocol: channel.protocol, model })),
        );
        const localOptions = channelOptions.filter((item) => baseModels.includes(item.model) && (!capability || filterModelsByCapability([item.model], capability, item.protocol || "").length > 0));
        const options = config.channelMode === "remote" ? remoteOptions : localOptions;
        const seen = new Set<string>();
        return options.filter((item) => {
            if (seen.has(item.key)) return false;
            seen.add(item.key);
            return true;
        });
    }, [capability, config, value]);
    const currentOption = useMemo(() => {
        if (!value) return undefined;
        return channelOptions.find((item) => item.model === value && item.channelId === channelId) || channelOptions.find((item) => item.model === value);
    }, [channelId, channelOptions, value]);
    const options = channelOptions;
    const current = value || "";
    const currentValue = current && currentOption ? currentOption.key : "";

    useEffect(() => {
        if (!disabled && value && currentOption?.channelId && channelId !== currentOption.channelId) onChange(value, currentOption.channelId);
    }, [channelId, currentOption?.channelId, disabled, onChange, value]);

    useEffect(() => {
        if (disabled) setOpen(false);
    }, [disabled]);

    useEffect(() => {
        const closeOtherPicker = (event: Event) => {
            if ((event as CustomEvent<string>).detail !== pickerId) setOpen(false);
        };
        window.addEventListener("model-picker-open", closeOtherPicker);
        return () => window.removeEventListener("model-picker-open", closeOtherPicker);
    }, [pickerId]);

    return (
        <Select
            disabled={disabled}
            open={open}
            value={current ? currentValue : ""}
            onOpenChange={(nextOpen) => {
                if (disabled) return;
                if (nextOpen && !options.length) {
                    onMissingConfig?.();
                    return;
                }
                if (nextOpen) window.dispatchEvent(new CustomEvent("model-picker-open", { detail: pickerId }));
                setOpen(nextOpen);
            }}
            onValueChange={(nextValue) => {
                const option = options.find((item) => item.key === nextValue);
                if (!disabled && option) onChange(option.model, option.channelId);
            }}
        >
            <SelectTrigger
                aria-label={placeholder}
                className={cn(
                    "canvas-composer-model-picker h-8 w-fit max-w-full gap-1.5 rounded-md border-0 bg-transparent px-2 text-sm font-medium text-popover-foreground shadow-none transition-colors hover:bg-accent focus-visible:ring-0 dark:bg-transparent dark:hover:bg-accent [&[data-state=open]_.canvas-select-chevron]:rotate-180",
                    fullWidth ? "w-full min-w-0 justify-start" : "min-w-0 justify-start",
                    className,
                )}
                onMouseDown={(event) => event.stopPropagation()}
                onPointerDown={(event) => event.stopPropagation()}
                title={`${current || placeholder} · ${config.channelMode === "remote" ? describeModelPrice(modelCosts?.find((price) => price.model === current)) : "自有渠道，不扣平台算力点"}`}
            >
                <span className="canvas-model-picker-text min-w-0 flex-1 truncate text-left">{current || placeholder}</span>
            </SelectTrigger>
            <SelectContent
                data-canvas-no-zoom
                className="z-[1200] w-64 max-w-[calc(100vw-24px)] rounded-xl border-0 bg-popover p-1.5 text-popover-foreground shadow-lg ring-0 data-open:animate-none data-closed:animate-none"
                style={{ background: theme.node.panel, color: theme.node.text, "--accent": theme.toolbar.itemHover, "--accent-foreground": theme.node.text, "--muted-foreground": theme.node.muted, "--model-picker-accent": theme.status.info, "--model-picker-selected": `color-mix(in srgb, ${theme.status.info} 14%, ${theme.node.panel})` } as CSSProperties}
                position="popper"
                align="start"
                side="bottom"
                sideOffset={6}
                onPointerDown={(event) => event.stopPropagation()}
                onMouseDown={(event) => event.stopPropagation()}
            >
                {options.length ? (
                    options.map((option) => (
                        <Tooltip
                            key={option.key}
                            title={<ModelPriceDetails model={option.model} channelName={option.channelName} price={modelCosts?.find((price) => price.model === option.model)} platform={config.channelMode === "remote"} />}
                            open={open && previewKey === option.key}
                            onOpenChange={(nextOpen) => setPreviewKey((current) => nextOpen ? option.key : current === option.key ? null : current)}
                            placement={screens.md ? "left" : "top"}
                            trigger={["hover", "focus"]}
                            arrow={false}
                            mouseEnterDelay={0.15}
                            styles={{ root: { zIndex: 1400, maxWidth: "min(320px, calc(100vw - 24px))" }, container: { background: theme.node.panel, color: theme.node.text, border: `1px solid ${theme.node.stroke}`, borderRadius: 12, padding: "12px 14px", maxHeight: "min(420px, calc(100vh - 24px))", overflowY: "auto" } }}
                        >
                            <SelectItem value={option.key} textValue={`${option.model} ${option.channelName}`} className="my-0.5 min-h-9 cursor-pointer rounded-lg border-l-2 border-transparent py-2 pl-2.5 pr-8 font-medium data-[state=checked]:border-l-[var(--model-picker-accent)] data-[state=checked]:bg-[var(--model-picker-selected)] data-[highlighted]:bg-accent">
                                <span className="min-w-0 truncate">{option.model}</span>
                                {config.channelMode !== "remote" ? <span className="ml-auto truncate text-xs text-muted-foreground">{option.channelName}</span> : null}
                            </SelectItem>
                        </Tooltip>
                    ))
                ) : (
                    <SelectItem value="__empty__" disabled>
                        {config.channelMode === "remote" ? "暂无可用模型" : "请先到配置里拉取模型列表"}
                    </SelectItem>
                )}
            </SelectContent>
        </Select>
    );
}

function ModelPriceDetails({ model, channelName, price, platform }: { model: string; channelName: string; price?: ModelPrice; platform: boolean }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const description = platform ? describeModelPrice(price) : "自有渠道，不扣平台算力点";
    return (
        <div className="space-y-2 text-xs leading-5">
            <div className="break-words text-sm font-semibold">{model}</div>
            <div style={{ color: theme.node.muted }}>{price ? modelTypeLabels[price.type] : "模型"} · {channelName}</div>
            {platform && description !== "未定价" && price?.type === "text" && price.text ? (
                <>
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                        {[
                            { label: "输入", credits: price.text.inputCredits },
                            { label: "输出", credits: price.text.outputCredits },
                        ].map((item) => <span key={item.label} className="inline-flex items-center gap-1"><span style={{ color: theme.node.muted }}>{item.label}</span><Gem aria-hidden className="size-3" style={{ color: theme.status.warning }} /><strong>{item.credits.toLocaleString("zh-CN")}</strong></span>)}
                        <span style={{ color: theme.node.muted }}>点／百万 Token</span>
                    </div>
                    <div style={{ color: theme.node.muted }}>缓存输入 {price.text.cachedInputCredits.toLocaleString("zh-CN")} 点／百万 Token</div>
                    <div className="text-[11px]" style={{ color: theme.node.muted }}>按预计输入费用预冻结</div>
                </>
            ) : <div className="whitespace-pre-wrap break-words">{description}</div>}
        </div>
    );
}
