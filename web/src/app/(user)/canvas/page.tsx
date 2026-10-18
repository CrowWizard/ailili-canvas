"use client";

import { Suspense, useEffect, useRef } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { App, Button } from "antd";
import { Download, FileUp, Plus } from "lucide-react";

import { PageHeader, WorkspacePage } from "@/components/layout/workspace-page";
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

export default function CanvasPage() {
    return (
        <Suspense fallback={<div className="h-full bg-background" />}>
            <CanvasRoute />
        </Suspense>
    );
}

function CanvasRoute() {
    const projectId = useSearchParams().get("id");
    return projectId ? <CanvasSurface><CanvasClientPage key={projectId} projectId={projectId} /></CanvasSurface> : <WorkspacePage><CanvasProjectList key="project-list" /></WorkspacePage>;
}

function CanvasProjectList() {
    const { message } = App.useApp();
    const router = useRouter();

    const inputRef = useRef<HTMLInputElement>(null);
    const hydrated = useCanvasStore((state) => state.hydrated);
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const loadUsage = useStorageUsageStore((state) => state.load);
    const projects = useCanvasStore((state) => state.projects);
    const createProject = useCanvasStore((state) => state.createProject);
    const importProject = useCanvasStore((state) => state.importProject);
    const selectedIds = useCanvasUiStore((state) => state.selectedProjectIds);
    const setDeleteIds = useCanvasUiStore((state) => state.setDeleteProjectIds);

    useEffect(() => {
        if (hydrated && token && userId) void loadUsage();
    }, [hydrated, token, userId, loadUsage]);

    const enterProject = (id: string) => router.push(`/canvas?id=${encodeURIComponent(id)}`);
    const createAndEnter = () => enterProject(createProject(`无限画布 ${projects.length + 1}`));
    const importCanvas = async (file?: File) => {
        if (!file) return;
        try {
            const zip = await readZip(file);
            const projectFile = zip.get("projects.json");
            if (!projectFile) throw new Error("missing projects.json");
            const data = JSON.parse(await projectFile.text()) as CanvasExportFile;
            const projects = await restoreCanvasArchiveMedia(data, zip);
            projects.forEach((project) => importProject(project));
            message.success(`已导入 ${data.projects.length} 个画布`);
        } catch (error) {
            message.error(getErrorMessage(error, "导入失败，请选择有效的画布压缩包"));
        } finally {
            if (inputRef.current) inputRef.current.value = "";
        }
    };

    return (
        <>
            <PageHeader title="我的画布" description="管理创作项目，继续编辑或开始新的画布。" meta={hydrated ? `共 ${projects.length} 个项目` : undefined} actions={<>
                {projects.length ? <Button type="text" danger disabled={!hydrated} onClick={() => setDeleteIds(projects.map((project) => project.id))}>删除全部</Button> : null}
                <Button disabled={!hydrated} icon={<FileUp className="size-4" aria-hidden />} onClick={() => inputRef.current?.click()}>导入画布</Button>
                <Button disabled={!hydrated} type="primary" icon={<Plus className="size-4" aria-hidden />} onClick={createAndEnter}>新建画布</Button>
            </>} />
            {selectedIds.length ? <section aria-label="选中画布的批量操作" className="flex flex-wrap items-center gap-3 rounded-xl bg-muted px-4 py-3 text-sm"><span className="mr-auto">已选择 {selectedIds.length} 个项目</span><Button size="small" disabled={!hydrated} icon={<Download className="size-4" aria-hidden />} onClick={() => void exportCanvasProjects(projects.filter((project) => selectedIds.includes(project.id)), `无限画布-${selectedIds.length}个项目`)}>导出选中</Button><Button size="small" danger disabled={!hydrated} onClick={() => setDeleteIds(selectedIds)}>删除选中</Button></section> : null}
            {!hydrated ? <WorkspaceLoadingState label="正在加载画布" /> : projects.length ? <section aria-label="画布项目" className="workspace-collection-grid">{projects.map((project) => <CanvasProjectCard key={project.id} project={project} />)}</section> : <WorkspaceState title="还没有画布" description="新建一个画布，独立保存节点、连线和画布外观。" action={<Button type="primary" icon={<Plus className="size-4" aria-hidden />} onClick={createAndEnter}>新建画布</Button>} />}
            <input ref={inputRef} type="file" accept="application/zip,.zip" className="hidden" onChange={(event) => void importCanvas(event.target.files?.[0])} />
            <CanvasDeleteProjectsDialog />
        </>
    );
}
