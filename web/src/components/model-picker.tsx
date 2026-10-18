"use client";

import { useEffect, useId, useMemo, useState } from "react";
import { Cpu } from "lucide-react";

import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
import { cn } from "@/lib/utils";
import { filterModelsByCapability, useConfigStore, type AiConfig, type ModelCapability } from "@/stores/use-config-store";
import { describeModelPrice } from "@/lib/model-pricing";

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
                    "canvas-composer-model-picker h-8 w-fit max-w-full gap-2 rounded-lg border border-input bg-popover px-3 text-sm font-normal text-popover-foreground shadow-none transition-colors",
                    fullWidth ? "w-full min-w-0 justify-start" : "min-w-[9rem] justify-start",
                    "data-[state=open]:border-ring data-[state=open]:ring-2 data-[state=open]:ring-ring/20",
                    className,
                )}
                onMouseDown={(event) => event.stopPropagation()}
                onPointerDown={(event) => event.stopPropagation()}
                title={`${current || placeholder} · ${config.channelMode === "remote" ? describeModelPrice(modelCosts?.find((price) => price.model === current)) : "自有渠道，不扣平台算力点"}`}
            >
                <ModelIcon model={current} />
                <span className="canvas-model-picker-text min-w-0 flex-1 truncate text-left">{current || placeholder}</span>
                {current && config.channelMode === "remote" ? <span className="shrink-0 text-[10px] opacity-60">{describeModelPrice(modelCosts?.find((price) => price.model === current)) === "未定价" ? "未定价" : "按量计费"}</span> : null}
            </SelectTrigger>
            <SelectContent
                data-canvas-no-zoom
                className="z-[1200] w-80 max-w-[calc(100vw-24px)] rounded-xl border border-border bg-popover p-1 text-popover-foreground shadow-sm ring-0 data-open:animate-none data-closed:animate-none"
                position="popper"
                align="start"
                side="bottom"
                sideOffset={6}
                onPointerDown={(event) => event.stopPropagation()}
                onMouseDown={(event) => event.stopPropagation()}
            >
                {options.length ? (
                    options.map((option) => (
                        <SelectItem key={option.key} value={option.key} textValue={`${option.model} ${option.channelName}`}>
                            <ModelLabel model={option.model} channelName={option.channelName} price={config.channelMode === "remote" ? describeModelPrice(modelCosts?.find((price) => price.model === option.model)) : "自有渠道，不扣平台算力点"} />
                        </SelectItem>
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

function ModelLabel({ model, channelName, price }: { model: string; channelName?: string; price: string }) {
    return (
        <span className="flex min-w-0 flex-col gap-1 py-0.5">
            <span className="flex min-w-0 items-center gap-2"><ModelIcon model={model} /><span className="truncate">{model}</span>{channelName ? <span className="ml-auto max-w-24 shrink-0 truncate text-xs text-muted-foreground">{channelName}</span> : null}</span>
            <span className="whitespace-normal text-xs leading-relaxed text-muted-foreground">{price}</span>
        </span>
    );
}

function ModelIcon({ model }: { model: string }) {
    const icon = resolveModelIcon(model);
    return icon ? <img src={icon} alt="" className="size-4 shrink-0 dark:invert" /> : <Cpu className="size-4 shrink-0 opacity-70" />;
}

function resolveModelIcon(model: string) {
    const name = model.toLowerCase();
    if (name.includes("claude") || name.includes("anthropic")) return "/icons/claude.svg";
    if (name.includes("gemini") || name.includes("google")) return "/icons/gemini.svg";
    if (name.includes("gpt") || name.includes("openai")) return "/icons/openai.svg";
    if (name.includes("grok") || name.includes("grok")) return "/icons/grok.svg";
    if (name.includes("deepseek") || name.includes("deepseek")) return "/icons/deepseek.svg";
    if (name.includes("glm") || name.includes("glm")) return "/icons/glm.svg";
    return "";
}
