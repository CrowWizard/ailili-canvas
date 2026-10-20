"use client";

import { useEffect, useState } from "react";
import { Alert, Button, Modal } from "antd";
import { ControlledImage } from "@/components/controlled-media";
import { useEffectiveConfig } from "@/stores/use-config-store";
import { decodeEditorImage } from "../utils/image-editor-utils";
import type { ImageEditorProps } from "./image-editor-controls";

export function CanvasNodeImageEnhanceDialog({ dataUrl, storageKey, open, onClose, onConfirm }: Omit<ImageEditorProps, "models"> & { onConfirm: (model: string) => Promise<void> }) {
    const { imageModel } = useEffectiveConfig();
    const [size, setSize] = useState<{ width: number; height: number } | null>(null);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");
    useEffect(() => {
        if (!open) return;
        let active = true;
        setSize(null); setError(""); setBusy(false);
        void decodeEditorImage(dataUrl, storageKey).then((canvas) => {
            if (active) setSize({ width: canvas.width, height: canvas.height });
            canvas.width = 0; canvas.height = 0;
        }).catch((cause) => { if (active) setError(cause instanceof Error ? cause.message : "源图读取失败"); });
        return () => { active = false; };
    }, [open, dataUrl, storageKey]);
    const submit = async () => {
        if (!imageModel || !size || busy) return;
        setBusy(true); setError("");
        try { await onConfirm(imageModel); }
        catch (cause) { setError(cause instanceof Error ? cause.message : "高清增强提交失败"); }
        finally { setBusy(false); }
    };
    return <Modal title="高清增强" open={open && Boolean(dataUrl)} onCancel={busy ? undefined : onClose} closable={!busy} maskClosable={!busy} keyboard={!busy} footer={null} width={760} centered destroyOnHidden>
        <div className="grid gap-5 sm:grid-cols-2" onPointerDown={(event) => event.stopPropagation()}>
            <ControlledImage src={dataUrl} storageKey={storageKey} alt="高清增强源图" draggable={false} className="max-h-[400px] w-full rounded-xl border object-contain" />
            <div className="space-y-4"><p className="text-sm opacity-65">使用用户默认图片模型改善清晰度、细节与压缩噪点，生成一张衍生图片，原图保持不变。</p><p className="text-sm">源图：{size ? `${size.width} × ${size.height}` : "读取中…"}</p><p className="text-sm">默认图片模型：<strong>{imageModel || "尚未设置"}</strong></p>{!imageModel ? <Alert type="warning" showIcon title="请先在用户设置中配置默认图片模型" /> : null}<p className="text-xs opacity-60">这是生成式增强，不是严格 2×／4× 超分；输出尺寸由模型决定，文字和细节可能变化。费用以实际模型计费为准。</p></div>
        </div>
        {error ? <Alert className="mt-4" type="error" showIcon title={error} /> : null}
        <div className="mt-5 flex justify-end gap-2"><Button disabled={busy} onClick={onClose}>取消</Button><Button type="primary" loading={busy} disabled={!imageModel || !size} onClick={submit}>确认增强</Button></div>
    </Modal>;
}
