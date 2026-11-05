"use client";

import { useState } from "react";
import { App, Button, Modal, Pagination } from "antd";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import { formatBytes } from "@/lib/image-utils";
import { StorageFileTable } from "@/components/layout/user-storage-settings";
import { deleteCanvasTasks } from "@/services/api/canvas-tasks";
import { useAssetStore } from "@/stores/use-asset-store";
import { useStorageUsageStore } from "@/stores/use-storage-usage-store";
import { useUserStore } from "@/stores/use-user-store";
import { getStorageDeletePreview } from "@/services/api/storage";
import { useCanvasStore } from "../stores/use-canvas-store";
import { useCanvasUiStore } from "../stores/use-canvas-ui-store";

import { getErrorMessage } from "@/lib/error-message";
export function CanvasDeleteProjectsDialog() {
    const { message } = App.useApp();
    const ids = useCanvasUiStore((state) => state.deleteProjectIds);
    const setDeleteIds = useCanvasUiStore((state) => state.setDeleteProjectIds);
    const removeSelectedIds = useCanvasUiStore((state) => state.removeSelectedProjectIds);
    const deleteProjects = useCanvasStore((state) => state.deleteProjects);
    const loadUsage = useStorageUsageStore((state) => state.load);
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const queryClient = useQueryClient();
    const [pagination, setPagination] = useState({ selection: "", page: 1 });
    const selection = [...ids].sort().join(",");
    const page = pagination.selection === selection ? pagination.page : 1;
    const preview = useQuery({
        queryKey: ["storage-delete-preview", userId, sessionVersion, selection, page],
        queryFn: () => getStorageDeletePreview(token, ids, page),
        enabled: Boolean(token && userId && ids.length), staleTime: 0,
    });
    const [deleting, setDeleting] = useState(false);
    const cleanupImages = useAssetStore((state) => state.cleanupImages);
    const confirm = async () => {
        if (deleting) return;
        setDeleting(true);
        try {
            await Promise.all(ids.map((id) => deleteCanvasTasks(id)));
            await deleteProjects(ids);
            cleanupImages();
            removeSelectedIds(ids);
            setDeleteIds([]);
            void loadUsage();
            void queryClient.invalidateQueries({ queryKey: ["storage-categories", userId, sessionVersion] });
            void queryClient.invalidateQueries({ queryKey: ["storage-details", userId, sessionVersion] });
        } catch (error) { message.error(getErrorMessage(error, "删除画布失败")); }
        finally { setDeleting(false); }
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
                    <Button danger type="primary" loading={deleting} onClick={confirm}>
                        删除
                    </Button>
                </>
            }
        >
            <p className="text-sm leading-6 text-muted-foreground">将删除 {ids.length} 个画布。{preview.data ? `预计释放约 ${formatBytes(preview.data.bytes) || "0 B"} 云存储空间。` : preview.isError ? "释放空间预估失败。" : "正在估算释放空间。"}仍被素材、其他画布或任务历史引用的文件会保留。</p>
            {preview.isError ? <Button size="small" onClick={() => void preview.refetch()}>重新估算</Button> : null}
            {preview.data?.items.length ? (
                <div className="mt-4">
                    <StorageFileTable files={preview.data.items} loading={preview.isFetching} />
                    <Pagination current={page} pageSize={20} total={preview.data.total} showSizeChanger={false}
                        hideOnSinglePage onChange={(page) => setPagination({ selection, page })} />
                </div>
            ) : null}
        </Modal>
    );
}
