"use client";
import { ControlledImage } from "@/components/controlled-media";

import { useEffect, useMemo, useRef, useState, type PointerEvent as ReactPointerEvent } from "react";
import { Button, Checkbox, InputNumber, Modal } from "antd";
import { Grid2x2, ListRestart, PanelTop, Rows3, Trash2 } from "lucide-react";
import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import { useEffectiveConfig } from "@/stores/use-config-store";

import { allSplitCells, getImageSplitBounds, MAX_SPLIT_GRID_SIZE, remapSplitSelection, type ImageSplitParams } from "../utils/canvas-image-split";

export type CanvasImageSplitParams = ImageSplitParams;
export type CanvasImageSplitOptions = { enhance: boolean; group: boolean };

export type CanvasNodeSplitDialogProps = {
    dataUrl: string;
    open: boolean;
    onClose: () => void;
    onApply: (params: ImageSplitParams, options: CanvasImageSplitOptions) => Promise<void>;
};

const defaultParams: CanvasImageSplitParams = { horizontalLines: [0.5], verticalLines: [0.5], selectedCells: [0, 1, 2, 3] };
const maxGridSize = MAX_SPLIT_GRID_SIZE;
type SplitAxis = "horizontal" | "vertical";
type ActiveLine = { axis: SplitAxis; index: number } | null;

export function CanvasNodeSplitDialog({ dataUrl, open, onClose, onApply }: CanvasNodeSplitDialogProps) {
    const { imageModel } = useEffectiveConfig();
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const [params, setParams] = useState(defaultParams);
    const [image, setImage] = useState<{ width: number; height: number } | null>(null);
    const [imageError, setImageError] = useState("");
    const [active, setActive] = useState<ActiveLine>(null);
    const [group, setGroup] = useState(false);
    const [busy, setBusy] = useState(false);
    const [submitError, setSubmitError] = useState("");
    const busyRef = useRef(false);
    const previewRef = useRef<HTMLDivElement>(null);
    const imageRef = useRef<HTMLImageElement>(null);
    const dragRef = useRef<{ pointerId: number; box: DOMRect } | null>(null);
    const horizontalLines = params.horizontalLines;
    const verticalLines = params.verticalLines;
    const rows = horizontalLines.length + 1;
    const columns = verticalLines.length + 1;
    const total = rows * columns;
    const selectedCells = new Set(params.selectedCells);
    const split = useMemo(() => {
        if (!image) return { bounds: [], error: "" };
        try {
            return { bounds: getImageSplitBounds(image.width, image.height, params), error: "" };
        } catch (error) {
            return { bounds: [], error: error instanceof Error ? error.message : "当前分隔线无法生成有效切片" };
        }
    }, [image, params]);
    const canApply = Boolean(!busy && image && !imageError && !split.error && split.bounds.length > 0);

    useEffect(() => {
        if (!open) return;
        setParams(defaultParams);
        setActive(null);
        setGroup(false);
        setImageError("");
        setSubmitError("");
        const loaded = imageRef.current;
        setImage(loaded?.complete && loaded.naturalWidth > 0 && loaded.naturalHeight > 0 ? { width: loaded.naturalWidth, height: loaded.naturalHeight } : null);
        dragRef.current = null;
        return () => { dragRef.current = null; };
    }, [dataUrl, open]);

    const updateCount = (axis: SplitAxis, value: string | number | null) => {
        if (busyRef.current) return;
        const currentCount = axis === "horizontal" ? rows : columns;
        const count = clampGrid(value ?? currentCount);
        setActive(null);
        setParams((current) => replaceLayout(current,
            axis === "horizontal" ? buildGridLines(count) : current.horizontalLines,
            axis === "vertical" ? buildGridLines(count) : current.verticalLines));
    };

    const applyPreset = (count: number) => {
        setActive(null);
        setParams((current) => replaceLayout(current, buildGridLines(count), buildGridLines(count)));
    };

    const addLine = (axis: SplitAxis) => {
        const key = axis === "horizontal" ? "horizontalLines" : "verticalLines";
        setActive(null);
        setParams((current) => {
            const lines = current[key];
            if (lines.length >= maxGridSize - 1) return current;
            const nextLines = [...lines, findLineSpot(lines)].sort((a, b) => a - b);
            return replaceLayout(current, axis === "horizontal" ? nextLines : current.horizontalLines, axis === "vertical" ? nextLines : current.verticalLines);
        });
    };

    const deleteLine = () => {
        if (!active) return;
        const key = active.axis === "horizontal" ? "horizontalLines" : "verticalLines";
        setParams((current) => {
            const nextLines = current[key].filter((_, index) => index !== active.index);
            return replaceLayout(current, active.axis === "horizontal" ? nextLines : current.horizontalLines, active.axis === "vertical" ? nextLines : current.verticalLines);
        });
        setActive(null);
    };

    const setLine = (axis: SplitAxis, index: number, value: number) => {
        const key = axis === "horizontal" ? "horizontalLines" : "verticalLines";
        setParams((current) => {
            const lines = [...current[key]];
            lines[index] = clampLine(value, lines[index - 1] ?? 0, lines[index + 1] ?? 1);
            return { ...current, [key]: lines };
        });
    };

    const selectCell = (cellIndex: number, multiple: boolean) => {
        setActive(null);
        setParams((current) => {
            if (!multiple) return { ...current, selectedCells: [cellIndex] };
            const selected = new Set(current.selectedCells);
            if (selected.has(cellIndex)) selected.delete(cellIndex);
            else selected.add(cellIndex);
            return { ...current, selectedCells: [...selected].sort((a, b) => a - b) };
        });
    };

    const startDrag = (axis: SplitAxis, index: number, event: ReactPointerEvent<HTMLDivElement>) => {
        event.preventDefault();
        event.stopPropagation();
        if (dragRef.current) return;
        const box = previewRef.current?.getBoundingClientRect();
        if (!box || box.width <= 0 || box.height <= 0) return;
        event.currentTarget.setPointerCapture(event.pointerId);
        dragRef.current = { pointerId: event.pointerId, box };
        setActive({ axis, index });
    };

    const moveLine = (axis: SplitAxis, index: number, event: ReactPointerEvent<HTMLDivElement>) => {
        event.stopPropagation();
        const drag = dragRef.current;
        if (!drag || drag.pointerId !== event.pointerId || !event.currentTarget.hasPointerCapture(event.pointerId)) return;
        const value = axis === "horizontal" ? (event.clientY - drag.box.top) / drag.box.height : (event.clientX - drag.box.left) / drag.box.width;
        setLine(axis, index, value);
    };

    const endDrag = (event: ReactPointerEvent<HTMLDivElement>) => {
        event.stopPropagation();
        if (dragRef.current?.pointerId !== event.pointerId) return;
        dragRef.current = null;
        if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId);
    };

    const resetLines = () => {
        setActive(null);
        setParams((current) => ({ ...current,
            horizontalLines: buildGridLines(current.horizontalLines.length + 1),
            verticalLines: buildGridLines(current.verticalLines.length + 1),
        }));
    };

    const apply = async (enhance: boolean) => {
        if (!canApply || busyRef.current) return;
        busyRef.current = true;
        setBusy(true);
        setSubmitError("");
        try {
            await onApply(params, { enhance, group });
        } catch (error) {
            setSubmitError(error instanceof Error ? error.message : "切片保存失败，请重试；已记录的操作可在操作历史中查看");
        } finally {
            busyRef.current = false;
            setBusy(false);
        }
    };

    return (
        <Modal title={null} open={open && Boolean(dataUrl)} onCancel={() => { if (!busyRef.current) onClose(); }} closable={!busy} maskClosable={!busy} keyboard={!busy} footer={null} width={840} centered destroyOnHidden>
            <fieldset disabled={busy} className={`min-w-0 max-h-[80vh] space-y-5 overflow-y-auto overscroll-contain ${busy ? "pointer-events-none" : ""}`} onPointerDown={(event) => event.stopPropagation()} onClick={(event) => event.stopPropagation()} onWheel={(event) => event.stopPropagation()}>
                <div>
                    <h2 className="text-xl font-semibold">宫格切分</h2>
                    <p className="mt-1 text-sm opacity-60">单击选择一格，按住 Shift 增减选区。拖动分隔线调整实际切片范围。</p>
                </div>
                <div className="grid gap-6 md:grid-cols-[minmax(260px,1fr)_280px]">
                    <div className="min-w-0 rounded-xl border p-4">
                        <div className="grid min-h-[300px] place-items-center rounded-lg" style={{ background: theme.node.fill }}>
                            <div ref={previewRef} className="relative inline-block max-w-full overflow-hidden rounded-lg" style={{ background: theme.node.fill }}>
                                <ControlledImage key={`${dataUrl}:${open}`} ref={imageRef} src={dataUrl} alt="待切分原图" loading="eager" className="block max-h-[340px] max-w-full object-contain opacity-95" draggable={false}
                                    onLoad={(event) => {
                                        const { naturalWidth: width, naturalHeight: height } = event.currentTarget;
                                        if (width > 0 && height > 0) {
                                            setImage({ width, height });
                                            setImageError("");
                                        }
                                    }}
                                    onError={() => { setImage(null); setImageError("原图读取失败，请重新打开后重试"); }} />
                                <SplitGrid horizontalLines={horizontalLines} verticalLines={verticalLines} selectedCells={selectedCells} onSelect={selectCell} active={active} onPointerDown={startDrag} onPointerMove={moveLine} onPointerEnd={endDrag} />
                            </div>
                        </div>
                        <div className="mt-3 flex items-center justify-between gap-2 text-sm">
                            <span className="opacity-60">原图</span>
                            <span className="font-semibold">{image ? `${image.width} × ${image.height} px` : imageError ? "读取失败" : "读取中"}</span>
                        </div>
                        <div className="mt-3 flex items-center gap-2">
                            <Button size="small" onClick={() => setParams((current) => ({ ...current, selectedCells: allSplitCells(rows, columns) }))}>全选</Button>
                            <Button size="small" onClick={() => setParams((current) => ({ ...current, selectedCells: [] }))}>清空</Button>
                            <span className="ml-auto text-xs opacity-60">已选 {params.selectedCells.length} / {total} 格</span>
                        </div>
                    </div>
                    <div className="space-y-4 py-2">
                        <div className="grid grid-cols-4 gap-1">
                            {[2, 3, 4, 5].map((count) => <Button key={count} size="small" onClick={() => applyPreset(count)}>{count} × {count}</Button>)}
                        </div>
                        <div className="grid grid-cols-2 gap-3">
                            <NumberField label="行数" value={rows} onChange={(value) => updateCount("horizontal", value)} />
                            <NumberField label="列数" value={columns} onChange={(value) => updateCount("vertical", value)} />
                        </div>
                        <div className="grid grid-cols-2 gap-2">
                            <Button icon={<Rows3 className="size-4" />} disabled={rows >= maxGridSize} onClick={() => addLine("horizontal")}>横向线</Button>
                            <Button icon={<PanelTop className="size-4 rotate-90" />} disabled={columns >= maxGridSize} onClick={() => addLine("vertical")}>纵向线</Button>
                            <Button icon={<Trash2 className="size-4" />} disabled={!active} onClick={deleteLine}>删除线</Button>
                            <Button icon={<ListRestart className="size-4" />} onClick={resetLines}>重置线</Button>
                        </div>
                        <Checkbox checked={group} onChange={(event) => setGroup(event.target.checked)}>将切片组成图片组</Checkbox>
                        <div className="space-y-2 rounded-xl border px-4 py-3 text-sm">
                            <p>默认图片模型：{imageModel || "尚未设置"}</p>
                            <p className="text-xs opacity-60">先保存选中切片，再逐片发起高清增强；不承诺固定倍率或输出尺寸，文字与细节可能变化，费用以实际模型计费为准。</p>
                        </div>
                        {submitError || imageError || split.error ? <p role="alert" className="text-sm" style={{ color: theme.status.danger }}>{submitError || imageError || split.error}</p> : null}
                        {!params.selectedCells.length ? <p className="text-xs opacity-60">请至少选择一个切片</p> : null}
                        <div className="space-y-2">
                            <Button type="primary" size="large" className="w-full" icon={<Grid2x2 className="size-4" />} disabled={!canApply} loading={busy} onClick={() => apply(false)}>创建 {params.selectedCells.length} 个图片节点</Button>
                            <Button className="w-full" disabled={!canApply || !imageModel} onClick={() => apply(true)}>生成高清增强图片</Button>
                            <p className="text-center text-xs opacity-50">创建图片节点仅做像素切分，不产生 AI 费用</p>
                        </div>
                    </div>
                </div>
            </fieldset>
        </Modal>
    );
}

function NumberField({ label, value, onChange }: { label: string; value: number; onChange: (value: string | number | null) => void }) {
    return (
        <label className="block space-y-2">
            <span className="font-medium opacity-75">{label}</span>
            <InputNumber className="w-full" min={1} max={maxGridSize} precision={0} value={value} onChange={onChange} />
        </label>
    );
}

function SplitGrid({ horizontalLines, verticalLines, selectedCells, onSelect, active, onPointerDown, onPointerMove, onPointerEnd }: { horizontalLines: number[]; verticalLines: number[]; selectedCells: Set<number>; onSelect: (cellIndex: number, multiple: boolean) => void; active: ActiveLine; onPointerDown: (axis: SplitAxis, index: number, event: ReactPointerEvent<HTMLDivElement>) => void; onPointerMove: (axis: SplitAxis, index: number, event: ReactPointerEvent<HTMLDivElement>) => void; onPointerEnd: (event: ReactPointerEvent<HTMLDivElement>) => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const xCuts = [0, ...verticalLines, 1];
    const yCuts = [0, ...horizontalLines, 1];
    const columns = xCuts.length - 1;
    return (
        <div className="pointer-events-none absolute inset-0">
            {yCuts.slice(0, -1).flatMap((top, row) => xCuts.slice(0, -1).map((left, column) => {
                const cellIndex = row * columns + column;
                const selected = selectedCells.has(cellIndex);
                return <button key={cellIndex} type="button" aria-label={`第 ${row + 1} 行第 ${column + 1} 列`} aria-pressed={selected}
                    className="pointer-events-auto absolute flex items-center justify-center border text-[10px] font-semibold outline-none transition-colors focus-visible:ring-2 focus-visible:ring-inset"
                    style={{ left: `${left * 100}%`, top: `${top * 100}%`, width: `${(xCuts[column + 1] - left) * 100}%`, height: `${(yCuts[row + 1] - top) * 100}%`, borderColor: selected ? theme.canvas.selectionStroke : theme.node.stroke, background: selected ? theme.canvas.selectionFill : theme.overlay.mask, color: theme.node.text }}
                    onClick={(event) => { event.stopPropagation(); onSelect(cellIndex, event.shiftKey); }}>
                    <span className="rounded-sm px-1 leading-4" style={{ background: theme.node.panel }}>{cellIndex + 1}{selected ? " ✓" : ""}</span>
                </button>;
            }))}
            {verticalLines.map((line, index) => (
                <div key={`column-${index}`} className="pointer-events-auto absolute inset-y-0 z-10 -ml-2 w-4 touch-none cursor-ew-resize select-none" style={{ left: `${line * 100}%` }} onPointerDown={(event) => onPointerDown("vertical", index, event)} onPointerMove={(event) => onPointerMove("vertical", index, event)} onPointerUp={onPointerEnd} onPointerCancel={onPointerEnd} onLostPointerCapture={onPointerEnd}>
                    <div className="absolute left-1/2 top-0 h-full border-l" style={{ borderColor: active?.axis === "vertical" && active.index === index ? theme.status.info : theme.canvas.selectionStroke }} />
                </div>
            ))}
            {horizontalLines.map((line, index) => (
                <div key={`row-${index}`} className="pointer-events-auto absolute inset-x-0 z-10 -mt-2 h-4 touch-none cursor-ns-resize select-none" style={{ top: `${line * 100}%` }} onPointerDown={(event) => onPointerDown("horizontal", index, event)} onPointerMove={(event) => onPointerMove("horizontal", index, event)} onPointerUp={onPointerEnd} onPointerCancel={onPointerEnd} onLostPointerCapture={onPointerEnd}>
                    <div className="absolute left-0 top-1/2 w-full border-t" style={{ borderColor: active?.axis === "horizontal" && active.index === index ? theme.status.info : theme.canvas.selectionStroke }} />
                </div>
            ))}
        </div>
    );
}

function replaceLayout(current: ImageSplitParams, horizontalLines: number[], verticalLines: number[]): ImageSplitParams {
    return {
        horizontalLines,
        verticalLines,
        selectedCells: remapSplitSelection(current.selectedCells, current.horizontalLines.length + 1, current.verticalLines.length + 1, horizontalLines.length + 1, verticalLines.length + 1),
    };
}

function buildGridLines(count: number) {
    return Array.from({ length: Math.max(1, count) - 1 }, (_, index) => (index + 1) / count);
}

function findLineSpot(lines: number[]) {
    const cuts = [0, ...lines, 1].sort((a, b) => a - b);
    let spot = 0.5;
    let max = 0;
    for (let index = 0; index < cuts.length - 1; index += 1) {
        const gap = cuts[index + 1] - cuts[index];
        if (gap > max) {
            max = gap;
            spot = cuts[index] + gap / 2;
        }
    }
    return spot;
}

function clampLine(value: number, min: number, max: number) {
    const gap = Math.min(0.01, (max - min) / 3);
    return Math.min(max - gap, Math.max(min + gap, value));
}

function clampGrid(value: string | number) {
    const numberValue = Number(value);
    return Math.min(maxGridSize, Math.max(1, Math.round(Number.isFinite(numberValue) ? numberValue : 1)));
}
