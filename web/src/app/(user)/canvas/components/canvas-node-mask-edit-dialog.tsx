"use client";

import { useEffect, useRef, useState, type PointerEvent } from "react";
import { Alert, Button, Input, Modal, Segmented, Slider } from "antd";
import { useEffectiveConfig } from "@/stores/use-config-store";
import type { ElementSelection, ImageElementEdit, NormalizedPoint } from "../image-operation";
import { buildEditMask, canvasPng, decodeEditorImage, normalizedCanvasPoint, selectionBounds } from "../utils/image-editor-utils";
import type { ImageEditorProps } from "./image-editor-controls";

type Tool = "rect" | "paint" | "erase" | "target";
export type CanvasImageMaskEditPayload = { parameters: ImageElementEdit; model: string; sourcePng: Blob; mask: Blob };

export function CanvasNodeMaskEditDialog({ dataUrl, storageKey, open, onClose, onConfirm }: Omit<ImageEditorProps, "models"> & { onConfirm: (payload: CanvasImageMaskEditPayload) => Promise<void> }) {
    const { imageModel } = useEffectiveConfig();
    const base = useRef<HTMLCanvasElement>(null);
    const selection = useRef<HTMLCanvasElement>(null);
    const original = useRef<HTMLCanvasElement | null>(null);
    const epoch = useRef(0);
    const drawing = useRef<{ start: NormalizedPoint; points: NormalizedPoint[]; before: ImageData } | null>(null);
    const [size, setSize] = useState({ width: 0, height: 0 });
    const [tool, setTool] = useState<Tool>("rect");
    const [brush, setBrush] = useState(0.04);
    const [selections, setSelections] = useState<ElementSelection[]>([]);
    const [action, setAction] = useState<"modify" | "move">("modify");
    const [target, setTarget] = useState<NormalizedPoint | null>(null);
    const [label, setLabel] = useState("");
    const [instruction, setInstruction] = useState("");
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");

    useEffect(() => {
        if (!open) return;
        const captured = ++epoch.current;
        setSelections([]); setTarget(null); setError(""); setTool("rect"); setAction("modify"); setInstruction(""); setLabel(""); setSize({ width: 0, height: 0 });
        void decodeEditorImage(dataUrl, storageKey).then((canvas) => {
            if (captured !== epoch.current) { canvas.width = 0; return; }
            if (canvas.width * canvas.height > 64_000_000) throw new Error("源图超过 6400 万像素，请先裁剪");
            original.current = canvas;
            for (const layer of [base.current, selection.current]) if (layer) { layer.width = canvas.width; layer.height = canvas.height; }
            base.current?.getContext("2d")?.drawImage(canvas, 0, 0);
            setSize({ width: canvas.width, height: canvas.height });
        }).catch((cause) => { if (captured === epoch.current) setError(cause instanceof Error ? cause.message : "原图解码失败"); });
        return () => {
            epoch.current++;
            if (original.current) original.current.width = 0;
            original.current = null; drawing.current = null;
        };
    }, [dataUrl, storageKey, open]);


    const paint = (event: PointerEvent<HTMLCanvasElement>, finishing = false) => {
        const current = drawing.current;
        const canvas = selection.current;
        if (!current || !canvas) return;
        const point = normalizedCanvasPoint(canvas, event.clientX, event.clientY);
        const context = canvas.getContext("2d")!;
        if (tool === "rect") {
            context.putImageData(current.before, 0, 0); context.fillStyle = "#fff";
            context.fillRect(Math.min(current.start.x, point.x) * size.width, Math.min(current.start.y, point.y) * size.height, Math.abs(point.x - current.start.x) * size.width, Math.abs(point.y - current.start.y) * size.height);
        } else {
            const previous = current.points.at(-1)!;
            context.globalCompositeOperation = tool === "erase" ? "destination-out" : "source-over";
            context.strokeStyle = "#fff"; context.fillStyle = "#fff"; context.lineWidth = brush * Math.min(size.width, size.height); context.lineCap = "round";
            context.beginPath(); context.moveTo(previous.x * size.width, previous.y * size.height); context.lineTo(point.x * size.width, point.y * size.height); context.stroke();
            context.beginPath(); context.arc(point.x * size.width, point.y * size.height, context.lineWidth / 2, 0, Math.PI * 2); context.fill();
            context.globalCompositeOperation = "source-over";
        }
        current.points.push(point);
        if (finishing) {
            const entry: ElementSelection = tool === "rect" ? { kind: "rect", start: current.start, end: point } : { kind: "stroke", points: current.points, width: brush, mode: tool === "erase" ? "erase" : "paint" };
            if (entry.kind !== "rect" || entry.start.x !== entry.end.x && entry.start.y !== entry.end.y) setSelections((items) => [...items, entry]);
            drawing.current = null;
        }
    };
    const submit = async () => {
        if (!original.current || !selection.current || !imageModel || busy) return;
        setError("");
        try {
            if (!selectionBounds(selection.current)) throw new Error("请先选择有效编辑区域");
            if (action === "modify" && !instruction.trim()) throw new Error("请填写修改指令");
            if (action === "move" && !target) throw new Error("请点击目标位置");
            setBusy(true);
            const maskCanvas = buildEditMask(selection.current, action === "move" ? target : null);
            try {
                const [sourcePng, mask] = await Promise.all([canvasPng(original.current), canvasPng(maskCanvas)]);
                await onConfirm({ model: imageModel, sourcePng, mask, parameters: { action, selections, label: label.trim(), instruction: instruction.trim(), moveTarget: action === "move" ? target : null } });
            } finally { maskCanvas.width = 0; }
        } catch (cause) { setError(cause instanceof Error ? cause.message : "元素编辑提交失败"); }
        finally { setBusy(false); }
    };
    return <Modal title="元素编辑" open={open} onCancel={busy ? undefined : onClose} closable={!busy} maskClosable={!busy} keyboard={!busy} footer={null} width={1000} centered destroyOnHidden>
        <div className="max-h-[78vh] space-y-4 overflow-auto overscroll-contain" onPointerDown={(event) => event.stopPropagation()} onWheel={(event) => event.stopPropagation()}>
            <div className="flex flex-wrap gap-2"><Segmented value={tool} disabled={busy} onChange={(value) => setTool(value as Tool)} options={[{ label: "框选", value: "rect" }, { label: "笔刷", value: "paint" }, { label: "橡皮擦", value: "erase" }, { label: "移动目标", value: "target", disabled: action !== "move" }]} /><Button disabled={busy} onClick={() => { selection.current?.getContext("2d")?.clearRect(0, 0, size.width, size.height); setSelections([]); setTarget(null); }}>清空选区</Button></div>
            <div className="relative mx-auto w-fit max-w-full touch-none" style={{ aspectRatio: size.width && size.height ? `${size.width}/${size.height}` : "4/3" }}>
                <canvas ref={base} className="block max-h-[400px] max-w-full" />
                <canvas ref={selection} aria-label="元素选区画布" className="absolute inset-0 h-full w-full cursor-crosshair opacity-50" style={{ touchAction: "none" }} onPointerDown={(event) => {
                    if (!size.width || busy || event.button !== 0) return;
                    event.preventDefault(); const point = normalizedCanvasPoint(event.currentTarget, event.clientX, event.clientY);
                    if (tool === "target") { setTarget(point); return; }
                    event.currentTarget.setPointerCapture(event.pointerId);
                    drawing.current = { start: point, points: [point], before: event.currentTarget.getContext("2d")!.getImageData(0, 0, size.width, size.height) };
                    if (tool !== "rect") paint(event);
                }} onPointerMove={(event) => { if (drawing.current) paint(event); }} onPointerUp={(event) => { if (drawing.current) paint(event, true); if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId); }} onPointerCancel={() => { if (drawing.current) selection.current?.getContext("2d")?.putImageData(drawing.current.before, 0, 0); drawing.current = null; }} />
                {target ? <span className="pointer-events-none absolute -translate-x-1/2 -translate-y-1/2 text-xl font-bold" style={{ left: `${target.x * 100}%`, top: `${target.y * 100}%`, color: "var(--canvas-danger)" }}>＋</span> : null}
            </div>
            {tool === "paint" || tool === "erase" ? <label className="block text-sm">笔宽（原图短边比例）<Slider min={0.005} max={0.2} step={0.005} value={brush} onChange={setBrush} disabled={busy} /></label> : null}
            <Segmented value={action} disabled={busy} options={[{ label: "修改", value: "modify" }, { label: "移动", value: "move" }]} onChange={(value) => { setAction(value as "modify" | "move"); if (value === "modify" && tool === "target") setTool("rect"); }} />
            <Input aria-label="元素名称" placeholder="元素名称（可选）" value={label} maxLength={500} disabled={busy} onChange={(event) => setLabel(event.target.value)} />
            <Input.TextArea aria-label="元素修改指令" placeholder={action === "modify" ? "描述如何修改所选元素" : "选择移动目标，可补充背景修复要求"} value={instruction} maxLength={4000} disabled={busy} onChange={(event) => setInstruction(event.target.value)} />
            <p className="text-sm">默认图片模型：<strong>{imageModel || "尚未设置"}</strong></p>
            {!imageModel ? <Alert type="warning" showIcon title="请先在用户设置中配置默认图片模型" /> : null}
            <p className="text-xs opacity-60">用框选或笔刷标出范围，再填写修改指令。原图 PNG 与独立蒙版提交给默认图片模型；不下载识别模型，也不做自动对象分割。默认渠道必须支持原生蒙版，否则明确报错，不退回整图重绘。未选区域并非像素锁定，输出 1 张衍生图片，费用以实际模型计费为准。</p>
            {error ? <Alert type="error" showIcon title={error} /> : null}
            <div className="flex justify-end"><Button type="primary" loading={busy} disabled={!size.width || !imageModel} onClick={submit}>确认生成新图片</Button></div>
        </div>
    </Modal>;
}
