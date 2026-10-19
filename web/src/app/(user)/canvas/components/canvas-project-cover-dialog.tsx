"use client";

import { useState } from "react";
import { App, Modal, Radio } from "antd";
import { ControlledImage } from "@/components/controlled-media";
import { getErrorMessage } from "@/lib/error-message";
import { useCanvasStore, type CanvasProject } from "../stores/use-canvas-store";
import { isCanvasImageNodeType } from "../utils/canvas-panorama";
import { CanvasProjectPreview } from "./canvas-project-preview";
import styles from "../canvas-library.module.css";

export function CanvasProjectCoverDialog({ project, onClose }: { project: CanvasProject; onClose: () => void }) {
    const { message } = App.useApp();
    const [saving, setSaving] = useState(false);
    const updateMetadata = useCanvasStore((state) => state.updateMetadata);
    const [metadataRevision] = useState(project.metadataRevision ?? 0);
    const images = project.nodes.filter((node) => isCanvasImageNodeType(node.type) && (node.metadata?.content || node.metadata?.storageKey));
    const [mode, setMode] = useState<"canvas" | "image">(project.cover?.mode || (images.length ? "image" : "canvas"));
    const [nodeId, setNodeId] = useState(project.cover?.mode === "image" ? project.cover.nodeId : images[0]?.id);
    const image = images.find((node) => node.id === nodeId);
    const cover: CanvasProject["cover"] = mode === "image" && image ? { mode: "image", nodeId: image.id } : { mode: "canvas" };
    const saveCover = async () => {
        if (saving) return;
        setSaving(true);
        try {
            await updateMetadata(project.id, { cover }, metadataRevision);
            onClose();
        } catch (error) { message.error(getErrorMessage(error, "保存封面失败")); }
        finally { setSaving(false); }
    };

    return (
        <Modal open title="设置画布封面" onCancel={onClose} okText="保存封面" cancelText="取消" confirmLoading={saving} okButtonProps={{ disabled: mode === "image" && !image }} onOk={saveCover} width={560}>
            <Radio.Group aria-label="封面样式" value={mode} onChange={(event) => setMode(event.target.value)} options={[{ value: "canvas", label: "画布缩略图" }, { value: "image", label: "图片封面", disabled: !images.length }]} optionType="button" buttonStyle="solid" />
            <div className={styles.coverPreview}><CanvasProjectPreview project={{ ...project, cover }} /></div>
            {mode === "image" ? (
                <Radio.Group className={styles.coverChoices} aria-label="选择封面图片" value={nodeId} onChange={(event) => setNodeId(event.target.value)}>
                    {images.map((node, index) => <Radio key={node.id} value={node.id} className={styles.coverChoice}>
                        <ControlledImage src={node.metadata?.content} storageKey={node.metadata?.storageKey} thumbnail={640} alt="" loading="lazy" className={styles.coverChoiceImage} />
                        <span>{node.title || `图片 ${index + 1}`}</span>
                    </Radio>)}
                </Radio.Group>
            ) : null}
            <p className="mt-3 text-xs leading-5 text-muted-foreground">{images.length ? "封面只引用项目中的图片；图片被删除后显示画布缩略图。" : "项目中暂无图片，可先在画布内添加图片再设置封面。"}</p>
        </Modal>
    );
}
