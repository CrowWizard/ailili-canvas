"use client";

import { Suspense, useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { App, Button, Dropdown, Input } from "antd";
import { ArrowDownWideNarrow, ChevronDown, Download, FileUp, ListChecks, Plus, Search } from "lucide-react";

import { WorkspacePage } from "@/components/layout/workspace-page";
import { WorkspaceLoadingState, WorkspaceState } from "@/components/layout/workspace-state";
import { CanvasSurface } from "./components/canvas-surface";
import { getErrorMessage } from "@/lib/error-message";
import { readZip } from "@/lib/zip";
import { useStorageUsageStore } from "@/stores/use-storage-usage-store";
import { useUserStore } from "@/stores/use-user-store";
import { CanvasDeleteProjectsDialog } from "./components/canvas-delete-projects-dialog";
import { CanvasProjectCard } from "./components/canvas-project-card";
import type { CanvasExportFile } from "./export-types";
import { useCanvasStore } from "./stores/use-canvas-store";
import { useCanvasUiStore } from "./stores/use-canvas-ui-store";
import { exportCanvasProjects, restoreCanvasArchiveMedia } from "./utils/canvas-export";
import CanvasClientPage from "./[id]/canvas-client-page";
import { CanvasNodeType } from "./types";
import styles from "./canvas-library.module.css";

const projectSortOptions = [
    { key: "updated-desc", label: "最近更新" },
    { key: "updated-asc", label: "最早更新" },
    { key: "title-asc", label: "名称正序" },
    { key: "title-desc", label: "名称倒序" },
] as const;
type ProjectSort = typeof projectSortOptions[number]["key"];

export default function CanvasPage() {
    return (
        <Suspense fallback={<div className="h-full bg-background" />}>
            <CanvasRoute />
        </Suspense>
    );
}

function CanvasRoute() {
    const projectId = useSearchParams().get("id");
    const authenticated = useUserStore((state) => Boolean(state.token && state.user?.id));
    return projectId && authenticated ? <CanvasSurface><CanvasClientPage key={projectId} projectId={projectId} /></CanvasSurface> : <WorkspacePage><CanvasProjectList key="project-list" /></WorkspacePage>;
}

function CanvasProjectList() {
    const { message } = App.useApp();
    const router = useRouter();

    const inputRef = useRef<HTMLInputElement>(null);
    const [keyword, setKeyword] = useState("");
    const [sort, setSort] = useState<ProjectSort>("updated-desc");
    const searchTerm = useDeferredValue(keyword.trim().toLocaleLowerCase("zh-CN"));
    const accountHydrated = useCanvasStore((state) => state.hydrated);
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const loadUsage = useStorageUsageStore((state) => state.load);
    const storedProjects = useCanvasStore((state) => state.projects);
    const visitor = !token || !userId;
    const hydrated = visitor || accountHydrated;
    const projects = useMemo(() => visitor ? [] : storedProjects, [visitor, storedProjects]);
    const createProject = useCanvasStore((state) => state.createProject);
    const importProject = useCanvasStore((state) => state.importProject);
    const selectedIds = useCanvasUiStore((state) => state.selectedProjectIds);
    const selectionMode = useCanvasUiStore((state) => state.projectSelectionMode);
    const setSelectionMode = useCanvasUiStore((state) => state.setProjectSelectionMode);
    const setDeleteIds = useCanvasUiStore((state) => state.setDeleteProjectIds);
    const [creating, setCreating] = useState(false);
    const visibleProjects = useMemo(() => {
        const filtered = projects.filter((project) => !searchTerm
            || project.title.toLocaleLowerCase("zh-CN").includes(searchTerm)
            || project.nodes.some((node) => [node.title, node.type === CanvasNodeType.Text ? node.metadata?.content : undefined, node.metadata?.prompt, node.metadata?.composerContent, node.metadata?.sequencePrompt, node.metadata?.panoramaSourcePrompt, node.metadata?.panoramaFinalPrompt]
                .some((value) => value?.toLocaleLowerCase("zh-CN").includes(searchTerm))));
        return filtered.sort((a, b) => sort === "title-asc" ? a.title.localeCompare(b.title, "zh-CN")
            : sort === "title-desc" ? b.title.localeCompare(a.title, "zh-CN")
                : sort === "updated-asc" ? Date.parse(a.updatedAt) - Date.parse(b.updatedAt)
                    : Date.parse(b.updatedAt) - Date.parse(a.updatedAt));
    }, [projects, searchTerm, sort]);
    const sortLabel = projectSortOptions.find((option) => option.key === sort)?.label;

    useEffect(() => {
        if (hydrated && token && userId) void loadUsage();
    }, [hydrated, token, userId, loadUsage]);

    useEffect(() => () => useCanvasUiStore.getState().setProjectSelectionMode(false), [userId]);

    const enterProject = (id: string) => router.push(`/canvas?id=${encodeURIComponent(id)}`);
    const createAndEnter = async () => {
        if (creating) return;
        setCreating(true);
        try { enterProject(await createProject(`画布 ${projects.length + 1}`)); }
        catch (error) { message.error(getErrorMessage(error, "创建画布失败")); }
        finally { setCreating(false); }
    };
    const importCanvas = async (file?: File) => {
        if (!file) return;
        try {
            const zip = await readZip(file);
            const projectFile = zip.get("projects.json");
            if (!projectFile) throw new Error("missing projects.json");
            const data = JSON.parse(await projectFile.text()) as CanvasExportFile;
            const projects = await restoreCanvasArchiveMedia(data, zip);
            for (const project of projects) await importProject(project);
            message.success(`已导入 ${data.projects.length} 个画布`);
        } catch (error) {
            message.error(getErrorMessage(error, "导入失败，请选择有效的画布压缩包"));
        } finally {
            if (inputRef.current) inputRef.current.value = "";
        }
    };

    return (
        <>
            <header className={styles.toolbar} aria-label="画布项目工具栏">
                <div className={styles.heading}>
                    <h1>我的画布</h1>
                    <span className={styles.count} aria-live="polite">{hydrated ? searchTerm ? `${visibleProjects.length} / ${projects.length}` : projects.length : "…"}</span>
                </div>
                <div className={styles.filters}>
                    <Input aria-label="搜索我的画布" placeholder="搜索画布名称或节点内容" prefix={<Search className="size-3.5 text-muted-foreground" aria-hidden />} allowClear value={keyword} disabled={!hydrated} onChange={(event) => setKeyword(event.target.value)} className={styles.search} />
                    <Dropdown menu={{ items: [...projectSortOptions], selectable: true, selectedKeys: [sort], onClick: ({ key }) => setSort(key as ProjectSort) }} trigger={["click"]} disabled={!hydrated}>
                        <Button aria-label={`画布排序：${sortLabel}`} icon={<ArrowDownWideNarrow className="size-3.5" aria-hidden />}>{sortLabel}<ChevronDown className="size-3" aria-hidden /></Button>
                    </Dropdown>
                </div>
                <div className={styles.actions}>
                    <Button disabled={!hydrated || !projects.length} aria-pressed={selectionMode} icon={<ListChecks className="size-3.5" aria-hidden />} onClick={() => setSelectionMode(!selectionMode)}>{selectionMode ? "取消多选" : "多选"}</Button>
                    {projects.length ? <Button type="text" danger disabled={!hydrated} onClick={() => setDeleteIds(projects.map((project) => project.id))}>删除全部</Button> : null}
                    <Button disabled={!hydrated} icon={<FileUp className="size-3.5" aria-hidden />} onClick={() => inputRef.current?.click()}>导入画布</Button>
                    <Button disabled={!hydrated} loading={creating} type="primary" icon={<Plus className="size-3.5" aria-hidden />} onClick={createAndEnter}>新建画布</Button>
                </div>
                {selectionMode ? <section aria-label="选中画布的批量操作" className={styles.batchToolbar}><span aria-live="polite">已选择 {selectedIds.length} 个画布</span><Button size="small" disabled={!selectedIds.length} icon={<Download className="size-4" aria-hidden />} onClick={() => void exportCanvasProjects(projects.filter((project) => selectedIds.includes(project.id)), `无限画布-${selectedIds.length}个项目`)}>导出选中</Button><Button size="small" danger disabled={!selectedIds.length} onClick={() => setDeleteIds(selectedIds)}>删除选中</Button></section> : null}
            </header>
            {!hydrated ? <WorkspaceLoadingState label="正在加载画布" /> : <>
                <section aria-label="画布项目" className={`workspace-collection-grid ${styles.grid}`}>
                    <button type="button" className={styles.newCard} onClick={createAndEnter} disabled={creating} aria-busy={creating} aria-label="新建画布">
                        <span className={styles.newCardIcon} aria-hidden><Plus /></span>
                        <strong>新建画布</strong>
                    </button>
                    {visibleProjects.map((project) => <CanvasProjectCard key={project.id} project={project} />)}
                </section>
                {searchTerm && !visibleProjects.length ? <WorkspaceState variant="no-results" title="没有匹配的画布" description="试试其他画布名称、节点标题或内容关键词。" action={<Button onClick={() => setKeyword("")}>清除搜索</Button>} /> : null}
            </>}
            <input ref={inputRef} type="file" accept="application/zip,.zip" className="hidden" onChange={(event) => void importCanvas(event.target.files?.[0])} />
            <CanvasDeleteProjectsDialog />
        </>
    );
}
