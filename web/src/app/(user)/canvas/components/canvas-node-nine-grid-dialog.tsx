"use client";

import { useEffect, useState } from "react";
import { Alert, Button, Modal } from "antd";
import { ControlledImage } from "@/components/controlled-media";
import { NINE_GRID_PRESET, modelsForOperation } from "../utils/image-editor-utils";
import { EditorModelSelect, useEditorModel, type ImageEditorProps } from "./image-editor-controls";

export function CanvasNodeNineGridDialog({ dataUrl, storageKey, open, models, onClose, onConfirm }: ImageEditorProps & { onConfirm: (model: string) => Promise<void> }) {
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");
    const available = modelsForOperation(models, "multi_camera_grid");
    const { model, setModel } = useEditorModel(available);
    useEffect(() => { if (open) { setBusy(false); setError(""); } }, [open, dataUrl]);
    const submit = async () => {
        if (!model || busy) return;
        setBusy(true); setError("");
        try { await onConfirm(model); }
        catch (cause) { setError(cause instanceof Error ? cause.message : "九宫格任务提交失败"); }
        finally { setBusy(false); }
    };
    return <Modal title="九宫格生成" open={open && Boolean(dataUrl)} onCancel={busy ? undefined : onClose} closable={!busy} maskClosable={!busy} keyboard={!busy} footer={null} width={760} centered destroyOnHidden>
        <div className="grid gap-5 sm:grid-cols-2" onPointerDown={(event) => event.stopPropagation()}>
            <div className="space-y-3"><ControlledImage src={dataUrl} storageKey={storageKey} alt="九宫格生成源图" draggable={false} className="max-h-[360px] w-full rounded-xl border object-contain" /><p className="text-xs opacity-60">源图保持不变，新结果可继续使用宫格切分。</p></div>
            <div className="space-y-4"><div><p className="font-semibold">{NINE_GRID_PRESET.label}</p><p className="mt-1 text-sm opacity-65">{NINE_GRID_PRESET.description}</p></div><div className="grid grid-cols-3 gap-1" aria-label="九个机位布局说明">{NINE_GRID_PRESET.views.map((view, index) => <div key={view} className="flex aspect-square flex-col justify-between rounded border bg-black/5 p-2"><span className="font-mono text-xs opacity-40">0{index + 1}</span><span className="text-xs">{view}</span></div>)}</div><p className="text-xs opacity-65">所有格保持相同身份、服装、道具、场景与光照，每格独立构图。布局示意不是预先生成的效果。</p><EditorModelSelect models={available} value={model} onChange={setModel} disabled={busy} /></div>
        </div>
        <Alert className="mt-4" type="info" showIcon title="输出是一张 3×3 图片，不是九次独立生成。" description="模型不保证严格几何或身份一致性；不可见机位可能包含模型臆造，请检查实际结果。" />
        {error ? <Alert className="mt-3" type="error" showIcon title={error} /> : null}
        <div className="mt-5 flex justify-end gap-2"><Button onClick={onClose} disabled={busy}>取消</Button><Button type="primary" onClick={submit} disabled={!model} loading={busy}>确认生成一张九宫格</Button></div>
    </Modal>;
}
