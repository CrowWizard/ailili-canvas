"use client";

import { useState } from "react";
import { Alert, Select, Slider } from "antd";
import type { ImageOperationModel } from "../image-operation";

export type ImageEditorProps = { dataUrl: string; storageKey?: string; open: boolean; models: ImageOperationModel[]; onClose: () => void };
export function useEditorModel(models: ImageOperationModel[]) {
    const [selected, setSelected] = useState("");
    return { model: models.some((entry) => entry.model === selected) ? selected : models[0]?.model || "", setModel: setSelected };
}
export function EditorModelSelect({ models, value, onChange, disabled = false }: { models: ImageOperationModel[]; value: string; onChange: (value: string) => void; disabled?: boolean }) {
    return <div className="space-y-2"><label className="block text-sm font-medium">执行模型</label><Select aria-label="执行模型" className="w-full" value={value || undefined} options={models.map((entry) => ({ value: entry.model, label: entry.label || entry.model }))} onChange={onChange} disabled={disabled || !models.length} placeholder="暂无支持此操作的模型" />{!models.length ? <Alert type="warning" showIcon title="缺少已配置的专用模型能力" description="请先配置支持本操作的供应商与模型；不会退回普通参考图编辑或本地插值。" /> : null}<p className="text-xs opacity-60">输出 1 张衍生图片 · 费用以实际模型计费为准</p></div>;
}
export function EditorSlider({ label, value, min, max, step = 1, suffix = "", onChange, disabled = false }: { label: string; value: number; min: number; max: number; step?: number; suffix?: string; onChange: (value: number) => void; disabled?: boolean }) {
    return <label className="block"><span className="flex justify-between text-sm"><span>{label}</span><span className="font-mono tabular-nums opacity-70">{Number.isInteger(value) ? value : value.toFixed(2)}{suffix}</span></span><Slider min={min} max={max} step={step} value={value} onChange={onChange} disabled={disabled} /></label>;
}
