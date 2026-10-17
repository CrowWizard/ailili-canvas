"use client";

import { useMemo } from "react";
import { App, Button, Modal } from "antd";

import { canvasThemes } from "@/lib/canvas-theme";
import { formatBytes } from "@/lib/image-utils";
import { StorageFileTable } from "@/components/layout/storage-usage-modal";
import { deleteCanvasTasks } from "@/services/api/canvas-tasks";
import { useAssetStore } from "@/stores/use-asset-store";
import { useStorageUsageStore } from "@/stores/use-storage-usage-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { useCanvasStore } from "../stores/use-canvas-store";
import { useCanvasUiStore } from "../stores/use-canvas-ui-store";

import { getErrorMessage } from "@/lib/error-message";
export function CanvasDeleteProjectsDialog() {
    const { message } = App.useApp();
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const ids = useCanvasUiStore((state) => state.deleteProjectIds);
    const setDeleteIds = useCanvasUiStore((state) => state.setDeleteProjectIds);
    const removeSelectedIds = useCanvasUiStore((state) => state.removeSelectedProjectIds);
    const deleteProjects = useCanvasStore((state) => state.deleteProjects);
    const loadUsage = useStorageUsageStore((state) => state.load);
    const usageProjects = useStorageUsageStore((state) => state.usage?.projects);
    const storageError = useStorageUsageStore((state) => state.error);
    const storageLoading = useStorageUsageStore((state) => state.loading);
    const exclusiveBytes = usageProjects?.filter((project) => ids.includes(project.id)).reduce((sum, project) => sum + project.exclusiveBytes, 0) || 0;
    const exclusiveFiles = useMemo(() => (usageProjects ? usageProjects.filter((project) => ids.includes(project.id)).flatMap((project) => project.exclusiveFiles || project.referencedFiles || []) : []), [ids, usageProjects]);
    const cleanupImages = useAssetStore((state) => state.cleanupImages);
    const confirm = async () => {
        try {
            await Promise.all(ids.map((id) => deleteCanvasTasks(id)));
            await deleteProjects(ids);
            cleanupImages();
            removeSelectedIds(ids);
            setDeleteIds([]);
            void loadUsage();
        } catch (error) { message.error(getErrorMessage(error, "删除画布失败")); }
    };

    return (
        <Modal
            title="删除画布？"
            open={ids.length > 0}
            centered
            onCancel={() => setDeleteIds([])}
            footer={
                <>
                    <Button onClick={() => setDeleteIds([])}>取消</Button>
                    <Button danger type="primary" onClick={confirm}>
                        删除
                    </Button>
                </>
            }
        >
            <p className="text-sm" style={{ color: theme.node.muted }}>将删除 {ids.length} 个画布。{usageProjects ? `将释放约 ${formatBytes(exclusiveBytes) || "0 B"} 仅这些画布使用的云存储文件。` : storageError ? "云存储用量加载失败，暂无法估算释放空间。" : storageLoading ? "正在加载云存储用量，暂无法估算释放空间。" : "云存储用量尚未加载，暂无法估算释放空间。"}仍被素材或其他画布引用的文件会保留。</p>
            {exclusiveFiles.length ? (
                <div className="mt-4">
                    <StorageFileTable files={exclusiveFiles} />
                </div>
            ) : null}
        </Modal>
    );
}
