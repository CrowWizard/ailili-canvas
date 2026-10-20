"use client";

import { useEffect, useRef, useState } from "react";
import { Alert, Button, Input, Modal } from "antd";
import { RotateCcw, WandSparkles } from "lucide-react";
import { ControlledImage } from "@/components/controlled-media";
import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import type { ImageCamera } from "../image-operation";
import { CAMERA_DEFAULT, CAMERA_PRESETS, clamp, modelsForOperation, wrapAzimuth } from "../utils/image-editor-utils";
import { EditorModelSelect, EditorSlider, useEditorModel, type ImageEditorProps } from "./image-editor-controls";

export function CanvasNodeAngleDialog({ dataUrl, storageKey, open, models, onClose, onConfirm }: ImageEditorProps & { onConfirm: (params: ImageCamera, model: string) => Promise<void> }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const [params, setParams] = useState<ImageCamera>(CAMERA_DEFAULT);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");
    const preview = useRef<HTMLDivElement>(null);
    const drag = useRef<{ pointer: number; x: number; y: number; azimuth: number; elevation: number } | null>(null);
    const available = modelsForOperation(models, "camera_reframe");
    const { model, setModel } = useEditorModel(available);
    useEffect(() => { if (open) { setParams(CAMERA_DEFAULT); setError(""); setBusy(false); } }, [open, dataUrl]);
    useEffect(() => {
        const element = preview.current;
        if (!open || !element) return;
        const wheel = (event: WheelEvent) => {
            event.preventDefault(); event.stopPropagation();
            setParams((current) => ({ ...current, distance: Math.round(clamp(current.distance + event.deltaY * 0.002, 0.7, 3.8) * 100) / 100 }));
        };
        element.addEventListener("wheel", wheel, { passive: false });
        return () => element.removeEventListener("wheel", wheel);
    }, [open]);
    const submit = async () => {
        if (!model || busy) return;
        setBusy(true); setError("");
        try { await onConfirm({ ...params, prompt: params.prompt.trim() }, model); }
        catch (cause) { setError(cause instanceof Error ? cause.message : "机位任务提交失败"); }
        finally { setBusy(false); }
    };
    const relativeAzimuth = params.azimuthDeg > 180 ? params.azimuthDeg - 360 : params.azimuthDeg;
    return <Modal title="AI 多角度" open={open && Boolean(dataUrl)} onCancel={busy ? undefined : onClose} closable={!busy} maskClosable={!busy} keyboard={!busy} footer={null} width={920} centered destroyOnHidden>
        <div className="grid gap-6 md:grid-cols-[minmax(0,1fr)_330px]" onPointerDown={(event) => event.stopPropagation()}>
            <div className="space-y-3">
                <div ref={preview} className="relative grid min-h-[330px] touch-none place-items-center overflow-hidden rounded-xl border p-8 select-none" style={{ background: theme.node.fill, borderColor: theme.node.stroke, cursor: busy ? "wait" : "grab" }}
                    onPointerDown={(event) => { if (busy || event.button !== 0) return; event.preventDefault(); event.stopPropagation(); event.currentTarget.setPointerCapture(event.pointerId); drag.current = { pointer: event.pointerId, x: event.clientX, y: event.clientY, azimuth: params.azimuthDeg, elevation: params.elevationDeg }; }}
                    onPointerMove={(event) => { const start = drag.current; if (!start || start.pointer !== event.pointerId) return; event.preventDefault(); event.stopPropagation(); setParams((current) => ({ ...current, azimuthDeg: wrapAzimuth(Math.round(start.azimuth + (event.clientX - start.x) * 0.65)), elevationDeg: Math.round(clamp(start.elevation - (event.clientY - start.y) * 0.3, -45, 45)) })); }}
                    onPointerUp={() => { drag.current = null; }} onPointerCancel={() => { drag.current = null; }} onLostPointerCapture={() => { drag.current = null; }}>
                    <div className="pointer-events-none absolute inset-x-8 bottom-12 h-24 rounded-[50%] border opacity-20" />
                    <ControlledImage src={dataUrl} storageKey={storageKey} alt="源图机位意图预览" draggable={false} className="pointer-events-none max-h-[300px] max-w-full rounded-lg object-contain shadow-xl" style={{ transform: `perspective(${600 - (params.fovDeg - 28) * 3}px) rotateY(${-relativeAzimuth * 0.32}deg) rotateX(${params.elevationDeg * 0.45}deg) scale(${clamp(1.4 / params.distance, 0.5, 1.3)})` }} />
                    <span className="absolute top-3 left-3 rounded border px-2 py-1 font-mono text-xs" style={{ background: theme.node.panel, color: theme.node.text, borderColor: theme.node.stroke }}>{params.azimuthDeg}° / {params.elevationDeg}°</span>
                    <span className="absolute inset-x-0 bottom-3 text-center text-xs opacity-60">拖拽环绕 / 俯仰 · 滚轮调远近</span>
                </div>
                <p className="text-xs opacity-65">预览不代表实际生成结果，仅展示机位意图。使用真实原图重构；大角度与背面不可见部分可能由模型臆造。</p>
                <div className="flex flex-wrap gap-2">{CAMERA_PRESETS.map((preset) => <Button key={preset.label} size="small" disabled={busy} onClick={() => setParams((current) => ({ ...current, azimuthDeg: preset.azimuthDeg, elevationDeg: preset.elevationDeg }))}>{preset.label}</Button>)}</div>
            </div>
            <div className="space-y-3">
                <EditorSlider label="环绕方位" value={params.azimuthDeg} min={0} max={359} suffix="°" disabled={busy} onChange={(azimuthDeg) => setParams((current) => ({ ...current, azimuthDeg }))} />
                <EditorSlider label="俯仰" value={params.elevationDeg} min={-45} max={45} suffix="°" disabled={busy} onChange={(elevationDeg) => setParams((current) => ({ ...current, elevationDeg }))} />
                <EditorSlider label="视野 FOV" value={params.fovDeg} min={28} max={110} suffix="°" disabled={busy} onChange={(fovDeg) => setParams((current) => ({ ...current, fovDeg }))} />
                <EditorSlider label="相对距离" value={params.distance} min={0.7} max={3.8} step={0.05} suffix="×" disabled={busy} onChange={(distance) => setParams((current) => ({ ...current, distance }))} />
                <Input.TextArea aria-label="补充机位说明" rows={2} maxLength={2000} value={params.prompt} disabled={busy} placeholder="补充机位说明；保持人物、服装与空间布局" onChange={(event) => setParams((current) => ({ ...current, prompt: event.target.value }))} />
                <EditorModelSelect models={available} value={model} onChange={setModel} disabled={busy} />
            </div>
        </div>
        {error ? <Alert className="mt-4" type="error" showIcon title={error} /> : null}
        <div className="mt-5 flex justify-between gap-2"><Button icon={<RotateCcw size={16} />} disabled={busy} onClick={() => setParams(CAMERA_DEFAULT)}>重置机位</Button><Button type="primary" icon={<WandSparkles size={16} />} loading={busy} disabled={!model} onClick={submit}>确认生成</Button></div>
    </Modal>;
}
