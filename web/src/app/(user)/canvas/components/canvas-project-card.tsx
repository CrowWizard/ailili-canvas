"use client";

import { useState } from "react";
import { Check, Download, Ellipsis, ImageIcon, Pencil, Trash2, X } from "lucide-react";
import { App, Button, Dropdown, Input } from "antd";
import Link from "next/link";

import { getErrorMessage } from "@/lib/error-message";
import { useCanvasStore, type CanvasProject } from "../stores/use-canvas-store";
import { useCanvasUiStore } from "../stores/use-canvas-ui-store";
import { CanvasProjectPreview } from "./canvas-project-preview";
import { exportCanvasProjects } from "../utils/canvas-export";
import { CanvasProjectCoverDialog } from "./canvas-project-cover-dialog";
import styles from "../canvas-library.module.css";

export function CanvasProjectCard({ project }: { project: CanvasProject }) {
    const { message } = App.useApp();
    const [coverOpen, setCoverOpen] = useState(false);
    const [metadataRevision, setMetadataRevision] = useState(project.metadataRevision ?? 0);
    const [saving, setSaving] = useState(false);
    const renameProject = useCanvasStore((state) => state.renameProject);
    const selectionMode = useCanvasUiStore((state) => state.projectSelectionMode);
    const selected = useCanvasUiStore((state) => state.selectedProjectIds.includes(project.id));
    const editingId = useCanvasUiStore((state) => state.editingProjectId);
    const editingTitle = useCanvasUiStore((state) => state.editingProjectTitle);
    const startEditing = useCanvasUiStore((state) => state.startEditingProject);
    const setEditingTitle = useCanvasUiStore((state) => state.setEditingProjectTitle);
    const stopEditing = useCanvasUiStore((state) => state.stopEditingProject);
    const toggleSelected = useCanvasUiStore((state) => state.toggleSelectedProjectId);
    const setDeleteIds = useCanvasUiStore((state) => state.setDeleteProjectIds);
    const editing = editingId === project.id;
    const saveTitle = async () => {
        if (saving) return;
        setSaving(true);
        try { await renameProject(project.id, editingTitle, metadataRevision); stopEditing(); }
        catch (error) { message.error(getErrorMessage(error, "重命名失败")); }
        finally { setSaving(false); }
    };
    const content = <>
        <span className={styles.cardPreview}><CanvasProjectPreview project={project} /></span>
        <div className={styles.cardCopy}>
            {editing ? <div className={styles.editRow}>
                <Input aria-label="画布名称" value={editingTitle} disabled={saving} onChange={(event) => setEditingTitle(event.target.value)} onKeyDown={(event) => { if (event.key === "Enter") void saveTitle(); if (event.key === "Escape") stopEditing(); }} autoFocus />
                <Button type="text" size="small" loading={saving} icon={<Check className="size-4" />} onClick={saveTitle} aria-label="保存名称" />
                <Button type="text" size="small" disabled={saving} icon={<X className="size-4" />} onClick={stopEditing} aria-label="取消重命名" />
            </div> : <h2 title={project.title}>{project.title}</h2>}
            <time dateTime={project.updatedAt} title={new Date(project.updatedAt).toLocaleString("zh-CN")}>{new Date(project.updatedAt).toLocaleString("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })}</time>
        </div>
    </>;

    return (
        <article className={styles.card} data-selected={selectionMode && selected}>
            {selectionMode ? <>
                <button type="button" className={styles.cardLink} onClick={() => toggleSelected(project.id, !selected)} aria-label={`选择或取消 ${project.title}`} aria-pressed={selected}>{content}</button>
                <input type="checkbox" className={styles.cardCheckbox} checked={selected} onChange={(event) => toggleSelected(project.id, event.target.checked)} aria-label={`选择 ${project.title}`} />
            </> : editing ? <div className={styles.cardLink}>{content}</div> : <Link href={`/canvas?id=${encodeURIComponent(project.id)}`} className={styles.cardLink} aria-label={`打开 ${project.title}`}>{content}</Link>}
            {!selectionMode && !editing ? <Dropdown trigger={["click"]} menu={{ items: [
                { key: "cover", label: "设置封面", icon: <ImageIcon className="size-4" /> },
                { key: "rename", label: "重命名", icon: <Pencil className="size-4" /> },
                { key: "export", label: "导出画布", icon: <Download className="size-4" /> },
                { key: "delete", label: "删除画布", icon: <Trash2 className="size-4" />, danger: true },
            ], onClick: ({ key }) => {
                if (key === "cover") setCoverOpen(true);
                if (key === "rename") { setMetadataRevision(project.metadataRevision ?? 0); startEditing(project.id, project.title); }
                if (key === "export") void exportCanvasProjects([project], project.title || "无限画布");
                if (key === "delete") setDeleteIds([project.id]);
            } }}><Button type="text" size="small" shape="circle" className={styles.cardMore} icon={<Ellipsis className="size-4" />} aria-label={`${project.title}的更多操作`} /></Dropdown> : null}
            {coverOpen ? <CanvasProjectCoverDialog project={project} onClose={() => setCoverOpen(false)} /> : null}
        </article>
    );
}
