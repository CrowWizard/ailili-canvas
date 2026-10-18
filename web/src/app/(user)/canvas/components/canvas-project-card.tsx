"use client";

import { Check, Download, Pencil, Trash2, X } from "lucide-react";

import { Button, Input } from "antd";

import { formatBytes } from "@/lib/image-utils";
import { useStorageUsageStore } from "@/stores/use-storage-usage-store";
import { useCanvasStore, type CanvasProject } from "../stores/use-canvas-store";
import { useCanvasUiStore } from "../stores/use-canvas-ui-store";
import { CanvasProjectPreview } from "./canvas-project-preview";
import { exportCanvasProjects } from "../utils/canvas-export";

export function CanvasProjectCard({ project }: { project: CanvasProject }) {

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
    const saveTitle = () => {
        renameProject(project.id, editingTitle);
        stopEditing();
    };

    return (
        <article className="group flex min-w-0 flex-col overflow-hidden rounded-2xl border border-border bg-card text-card-foreground data-[selected=true]:border-foreground" data-selected={selected}>
            <a href={`/canvas?id=${encodeURIComponent(project.id)}`} className="grid aspect-[16/10] place-items-center overflow-hidden bg-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring" aria-label={`打开 ${project.title}`}>
                <CanvasProjectPreview project={project} />
            </a>
            <div className="flex items-start gap-3 p-4 pb-0">
                <input
                    type="checkbox"
                    checked={selected}
                    onChange={(event) => toggleSelected(project.id, event.target.checked)}
                    className="mt-1 size-4"
                    style={{ accentColor: "var(--foreground)" }}
                    aria-label={`选择 ${project.title}`}
                />
                {editing ? (
                    <Input aria-label="画布名称" className="min-w-0" value={editingTitle} onChange={(event) => setEditingTitle(event.target.value)} onKeyDown={(event) => event.key === "Enter" && saveTitle()} autoFocus />
                ) : (
                    <a href={`/canvas?id=${encodeURIComponent(project.id)}`} className="min-w-0 flex-1 rounded-md text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
                        <h2 className="truncate text-base font-semibold">{project.title}</h2>
                        <p className="mt-2 text-[13px] leading-6 text-muted-foreground">
                            {project.nodes.length} 个节点 · {project.connections.length} 条连线 · {exclusiveBytes !== undefined ? formatBytes(exclusiveBytes) || "0 B" : storageError ? "云存储加载失败" : storageLoading ? "云存储加载中…" : "云存储未加载"}
                        </p>
                    </a>
                )}
            </div>
            <div className="mt-4 flex flex-wrap items-center justify-between gap-3 p-4 pt-0">
                <p className="text-xs text-muted-foreground">更新于 {new Date(project.updatedAt).toLocaleString("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })}</p>
                <div className="flex items-center gap-1">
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
