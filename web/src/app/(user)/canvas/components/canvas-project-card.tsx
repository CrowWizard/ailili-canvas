"use client";

import { Check, Download, Pencil, Trash2, X } from "lucide-react";

import type { CSSProperties } from "react";
import { App, Button, Input } from "antd";

import { canvasThemes } from "@/lib/canvas-theme";
import { formatBytes } from "@/lib/image-utils";
import { getErrorMessage } from "@/lib/error-message";
import { useStorageUsageStore } from "@/stores/use-storage-usage-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { useCanvasStore, type CanvasProject } from "../stores/use-canvas-store";
import { useCanvasUiStore } from "../stores/use-canvas-ui-store";
import { exportCanvasProjects } from "../utils/canvas-export";

export function CanvasProjectCard({ project }: { project: CanvasProject }) {
    const { message } = App.useApp();

    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const exclusiveBytes = useStorageUsageStore((state) => state.usage ? state.usage.projects.find((item) => item.id === project.id)?.exclusiveBytes || 0 : undefined);
    const storageError = useStorageUsageStore((state) => state.error);
    const storageLoading = useStorageUsageStore((state) => state.loading);
    const renameProject = useCanvasStore((state) => state.renameProject);
    const selectedIds = useCanvasUiStore((state) => state.selectedProjectIds);
    const editingId = useCanvasUiStore((state) => state.editingProjectId);
    const editingTitle = useCanvasUiStore((state) => state.editingProjectTitle);
    const startEditing = useCanvasUiStore((state) => state.startEditingProject);
    const setEditingTitle = useCanvasUiStore((state) => state.setEditingProjectTitle);
    const stopEditing = useCanvasUiStore((state) => state.stopEditingProject);
    const toggleSelected = useCanvasUiStore((state) => state.toggleSelectedProjectId);
    const setDeleteIds = useCanvasUiStore((state) => state.setDeleteProjectIds);
    const editing = editingId === project.id;
    const selected = selectedIds.includes(project.id);
    const open = () => window.location.assign(`/canvas?id=${encodeURIComponent(project.id)}`);
    const saveTitle = async () => {
        try { await renameProject(project.id, editingTitle); stopEditing(); }
        catch (error) { message.error(getErrorMessage(error, "重命名失败")); }
    };

    return (
        <article className="group flex min-h-44 cursor-pointer flex-col justify-between rounded-2xl bg-[var(--canvas-card-bg)] p-5 text-[var(--canvas-text)] transition hover:bg-[var(--canvas-card-hover)]" style={{ "--canvas-card-bg": theme.node.panel, "--canvas-card-hover": theme.toolbar.itemHover, "--canvas-text": theme.node.text } as CSSProperties} onClick={() => !editing && open()}>
            <div className="flex items-start gap-3">
                <input
                    type="checkbox"
                    checked={selected}
                    onClick={(event) => event.stopPropagation()}
                    onChange={(event) => toggleSelected(project.id, event.target.checked)}
                    className="mt-1 size-4"
                    style={{ accentColor: theme.toolbar.activeText }}
                    aria-label={`选择 ${project.title}`}
                />
                {editing ? (
                    <Input className="min-w-0" value={editingTitle} onClick={(event) => event.stopPropagation()} onChange={(event) => setEditingTitle(event.target.value)} onKeyDown={(event) => event.key === "Enter" && saveTitle()} autoFocus />
                ) : (
                    <button
                        type="button"
                        className="min-w-0 cursor-pointer text-left"
                        onClick={(event) => {
                            event.stopPropagation();
                            open();
                        }}
                    >
                        <h2 className="truncate text-xl font-semibold">{project.title}</h2>
                        <p className="mt-3 text-sm leading-6" style={{ color: theme.node.muted }}>
                            {project.nodes.length} 个节点 · {project.connections.length} 条连线 · {exclusiveBytes !== undefined ? formatBytes(exclusiveBytes) || "0 B" : storageError ? "云存储加载失败" : storageLoading ? "云存储加载中…" : "云存储未加载"}
                        </p>
                    </button>
                )}
            </div>
            <div className="mt-8 flex items-end justify-between gap-3">
                <p className="text-xs" style={{ color: theme.node.muted }}>更新于 {new Date(project.updatedAt).toLocaleString("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })}</p>
                <div className="flex items-center gap-1" onClick={(event) => event.stopPropagation()}>
                    {editing ? (
                        <>
                            <Button type="text" size="small" shape="circle" icon={<Check className="size-4" />} onClick={saveTitle} aria-label="保存名称" />
                            <Button type="text" size="small" shape="circle" icon={<X className="size-4" />} onClick={stopEditing} aria-label="取消重命名" />
                        </>
                    ) : (
                        <>
                            <Button type="text" size="small" shape="circle" icon={<Download className="size-4" />} onClick={() => void exportCanvasProjects([project], project.title || "无限画布")} aria-label="导出" />
                            <Button type="text" size="small" shape="circle" icon={<Pencil className="size-4" />} onClick={() => startEditing(project.id, project.title)} aria-label="重命名" />
                            <Button type="text" size="small" shape="circle" icon={<Trash2 className="size-4" />} onClick={() => setDeleteIds([project.id])} aria-label="删除" />
                        </>
                    )}
                </div>
            </div>
        </article>
    );
}
