"use client";

import { useEffect, useRef, useState } from "react";
import { Alert, Button, Input, Modal, Switch } from "antd";
import { ControlledImage } from "@/components/controlled-media";
import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import type { ImageLight, ImageLighting } from "../image-operation";
import { LIGHTING_DEFAULT, LIGHTING_PRESETS, lightGradient, lightIntensityLabel, modelsForOperation, normalizeReference } from "../utils/image-editor-utils";
import { EditorModelSelect, EditorSlider, useEditorModel, type ImageEditorProps } from "./image-editor-controls";

function LightControls({ title, light, disabled, onChange }: { title: string; light: ImageLight; disabled: boolean; onChange: (light: ImageLight) => void }) {
    return <fieldset className="space-y-1 rounded-lg border p-3" disabled={disabled}>
        <legend className="px-1 text-sm font-semibold">{title}</legend>
        <div className="mb-2 flex items-center justify-between"><span className="text-xs opacity-60">{light.enabled ? lightIntensityLabel(light.intensity) : "关闭"}</span><Switch aria-label={`${title}开关`} checked={light.enabled} onChange={(enabled) => onChange({ ...light, enabled })} disabled={disabled} /></div>
        <EditorSlider label="方位" value={light.azimuthDeg} min={0} max={359} suffix="°" disabled={disabled || !light.enabled} onChange={(azimuthDeg) => onChange({ ...light, azimuthDeg })} />
        <EditorSlider label="高度" value={light.elevationDeg} min={-45} max={90} suffix="°" disabled={disabled || !light.enabled} onChange={(elevationDeg) => onChange({ ...light, elevationDeg })} />
        <EditorSlider label={`强度 · ${lightIntensityLabel(light.intensity)}`} value={light.intensity} min={0} max={1} step={0.25} disabled={disabled || !light.enabled} onChange={(intensity) => onChange({ ...light, intensity })} />
        <label className="flex items-center justify-between text-sm"><span>光源颜色</span><input aria-label={`${title}颜色`} type="color" value={light.colorHex} disabled={disabled || !light.enabled} onChange={(event) => onChange({ ...light, colorHex: event.target.value })} className="h-7 w-14 cursor-pointer rounded border bg-transparent" /></label>
    </fieldset>;
}

export function CanvasNodeLightingDialog({ dataUrl, storageKey, open, models, onClose, onConfirm }: ImageEditorProps & { onConfirm: (payload: { parameters: ImageLighting; model: string; reference?: Blob }) => Promise<void> }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const [parameters, setParameters] = useState<ImageLighting>(LIGHTING_DEFAULT);
    const [reference, setReference] = useState<Blob>();
    const [referenceUrl, setReferenceUrl] = useState("");
    const [busy, setBusy] = useState(false);
    const [readingReference, setReadingReference] = useState(false);
    const [error, setError] = useState("");
    const fileInput = useRef<HTMLInputElement>(null);
    const revision = useRef(0);
    const available = modelsForOperation(models, "lighting_edit");
    const { model, setModel } = useEditorModel(available);
    useEffect(() => {
        revision.current += 1;
        if (open) { setParameters(LIGHTING_DEFAULT); setReference(undefined); setError(""); setBusy(false); setReadingReference(false); }
        return () => { revision.current += 1; };
    }, [open, dataUrl]);
    useEffect(() => {
        if (!reference) { setReferenceUrl(""); return; }
        const url = URL.createObjectURL(reference); setReferenceUrl(url);
        return () => URL.revokeObjectURL(url);
    }, [reference]);
    const readReference = async (file: File) => {
        const captured = revision.current;
        setReadingReference(true); setError("");
        try { const blob = await normalizeReference(file); if (captured === revision.current) setReference(blob); }
        catch (cause) { if (captured === revision.current) setError(cause instanceof Error ? cause.message : "参考图读取失败"); }
        finally { if (captured === revision.current) setReadingReference(false); }
    };
    const hasEffectiveLight = (parameters.main.enabled && parameters.main.intensity > 0) || (parameters.fill.enabled && parameters.fill.intensity > 0);
    const hasRequest = hasEffectiveLight || Boolean(reference) || Boolean(parameters.smartPrompt.trim());
    const submit = async () => {
        if (!hasRequest || !model || busy || readingReference) return;
        setBusy(true); setError("");
        try { await onConfirm({ parameters: { ...parameters, smartPrompt: parameters.smartPrompt.trim() }, model, reference }); }
        catch (cause) { setError(cause instanceof Error ? cause.message : "打光任务提交失败"); }
        finally { setBusy(false); }
    };
    return <Modal title="AI 打光" open={open && Boolean(dataUrl)} onCancel={busy ? undefined : onClose} closable={!busy} maskClosable={!busy} keyboard={!busy} footer={null} width={1000} centered destroyOnHidden>
        <div className="grid gap-5 md:grid-cols-[minmax(0,1fr)_390px]" onPointerDown={(event) => event.stopPropagation()}>
            <div className="space-y-3">
                <div className="relative grid min-h-[340px] place-items-center overflow-hidden rounded-xl border" style={{ background: theme.node.fill, borderColor: theme.node.stroke }}>
                    <ControlledImage src={dataUrl} storageKey={storageKey} alt="打光源图" className="block max-h-[480px] max-w-full object-contain" draggable={false} />
                    {[parameters.main, parameters.fill].map((light, index) => light.enabled && light.intensity > 0 ? <div key={index} className="pointer-events-none absolute inset-0 mix-blend-soft-light" style={{ background: lightGradient(light), opacity: light.intensity }} /> : null)}
                    <span className="absolute top-3 left-3 rounded px-2 py-1 text-xs" style={{ background: theme.node.panel, color: theme.node.text }}>光照意图预览</span>
                </div>
                <p className="text-xs opacity-65">预览不代表实际生成结果，不会提交渐变合成图。模型使用原图与可选参考图，保持身份、构图、位置和机位不变。</p>
                <div className="flex flex-wrap gap-2">{LIGHTING_PRESETS.map((preset) => <Button key={preset.label} size="small" disabled={busy} onClick={() => setParameters((current) => ({ ...current, main: { ...current.main, enabled: true, azimuthDeg: preset.azimuthDeg, elevationDeg: preset.elevationDeg } }))}>{preset.label}</Button>)}</div>
                <div className="flex items-center gap-3 rounded-lg border p-3"><input ref={fileInput} type="file" accept="image/*" className="hidden" onChange={(event) => { const file = event.target.files?.[0]; event.target.value = ""; if (file) void readReference(file); }} />{referenceUrl ? <ControlledImage src={referenceUrl} alt="光照参考图" className="h-16 w-16 rounded object-cover" /> : null}<div className="flex-1"><p className="mb-2 text-sm">可选光照参考图</p><Button size="small" disabled={busy} loading={readingReference} onClick={() => fileInput.current?.click()}>选择图片</Button>{reference ? <Button type="text" size="small" disabled={busy || readingReference} onClick={() => setReference(undefined)}>移除</Button> : null}<p className="mt-1 text-xs opacity-60">确认后由画布受控上传，作为独立 reference 输入。</p></div></div>
            </div>
            <div className="space-y-3"><div className="grid grid-cols-2 gap-3"><LightControls title="主光" light={parameters.main} disabled={busy} onChange={(main) => setParameters((current) => ({ ...current, main }))} /><LightControls title="补光" light={parameters.fill} disabled={busy} onChange={(fill) => setParameters((current) => ({ ...current, fill }))} /></div>
                <Input.TextArea aria-label="补充光影说明" rows={2} maxLength={2000} placeholder="补充光影说明，例如柔化阴影、保留背景" value={parameters.smartPrompt} disabled={busy} onChange={(event) => setParameters((current) => ({ ...current, smartPrompt: event.target.value }))} />
                <EditorModelSelect models={available} value={model} onChange={setModel} disabled={busy} />
                {!hasRequest ? <Alert type="info" title="请启用至少一盏灯、添加参考图或填写有效的光影说明。" /> : null}
            </div>
        </div>
        {error ? <Alert className="mt-4" type="error" showIcon title={error} /> : null}
        <div className="mt-5 flex justify-end gap-2"><Button disabled={busy} onClick={onClose}>取消</Button><Button type="primary" loading={busy} disabled={!hasRequest || !model || readingReference} onClick={submit}>确认打光</Button></div>
    </Modal>;
}
