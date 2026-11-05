"use client";
import { ControlledAudio, ControlledImage, ControlledVideo } from "@/components/controlled-media";

import { getErrorMessage } from "@/lib/error-message";
import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { App, Button, Modal, Pagination, Popconfirm, Spin, Table, Tabs } from "antd";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useUserStore } from "@/stores/use-user-store";
import { Film, File, Music2 } from "lucide-react";

import { useCanvasStore } from "@/app/(user)/canvas/stores/use-canvas-store";
import { canvasThemes } from "@/lib/canvas-theme";
import { formatBytes } from "@/lib/image-utils";
import { getStorageCategories, getStorageFiles, getStorageProjects, type StorageCategory, type StorageFileItem, type StorageProjectUsage } from "@/services/api/storage";
import { resolveStorageMediaUrl } from "@/services/media-access";
import { useStorageUsageStore } from "@/stores/use-storage-usage-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { useUserSettingsStore } from "@/stores/use-user-settings-store";
const emptyFiles: StorageFileItem[] = [];

function sizeLabel(bytes: number) {
    return formatBytes(bytes) || "0 B";
}
function fileKind(mimeType: string) {
    if (mimeType.startsWith("image/")) return "图片";
    if (mimeType.startsWith("video/")) return "视频";
    if (mimeType.startsWith("audio/")) return "音频";
    return "文件";
}

function fileHref(file: StorageFileItem) {
    if (!file.refId) return "";
    if (file.refType === "project") return `/canvas?id=${encodeURIComponent(file.refId)}`;
    if (file.refType === "asset") return `/assets?id=${encodeURIComponent(file.refId)}`;
    if (file.refType === "image_log") return `/image?id=${encodeURIComponent(file.refId)}`;
    if (file.refType === "video_log") return `/video?id=${encodeURIComponent(file.refId)}`;
    return "";
}

function StorageFileThumb({ file, onOpen }: { file: StorageFileItem; onOpen?: (file: StorageFileItem) => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const kind = fileKind(file.mimeType);
    return (
        <button type="button" className="relative size-12 overflow-hidden rounded-lg" style={{ background: theme.node.fill, color: theme.node.muted }} onClick={() => onOpen?.(file)} aria-label="观看文件">
            {kind === "图片" || kind === "视频" ? (
                <ControlledImage storageKey={`server:${file.id}`} src={file.url} thumbnail={160} alt={kind === "视频" ? "视频首帧" : ""} className="size-full object-cover" />
            ) : (
                <div className="flex size-full items-center justify-center">{kind === "音频" ? <Music2 className="size-4" /> : <File className="size-4" />}</div>
            )}
            {kind === "视频" ? <Film className="pointer-events-none absolute bottom-1 right-1 size-3 text-white drop-shadow" /> : null}
        </button>
    );
}
export function StorageFileTable({
    files,
    empty = "没有可释放的文件",
    onNavigate,
    onPreview,
    onRestore,
    loading,
}: {
    files?: StorageFileItem[];
    loading?: boolean;
    empty?: string;
    onNavigate?: () => void;
    onPreview?: (file: StorageFileItem) => void;
    onRestore?: (file: StorageFileItem) => void;
}) {
    return (
        <Table
            className="min-w-0 max-w-full overflow-hidden"
            scroll={{ x: 560 }}
            size="small"
            loading={loading}
            rowKey="id"
            pagination={false}
            dataSource={files?.length ? files : emptyFiles}
            columns={[
                { title: "预览", dataIndex: "url", width: 72, render: (_: string, file: StorageFileItem) => <StorageFileThumb file={file} onOpen={onPreview} /> },
                { title: "类型", dataIndex: "mimeType", width: 72, render: (mimeType: string) => fileKind(mimeType) },
                { title: "大小", dataIndex: "bytes", width: 88, align: "right" as const, render: (bytes: number) => <span className="tabular-nums">{sizeLabel(bytes)}</span> },
                {
                    title: "来源",
                    ellipsis: true,
                    render: (_: unknown, file: StorageFileItem) => file.projectTitle || file.prompt || "—",
                },
                {
                    title: "操作",
                    width: onRestore ? 148 : 72,
                    render: (_: unknown, file: StorageFileItem) => {
                        const href = fileHref(file);
                        return (
                            <div className="flex items-center gap-2">
                                {onPreview ? (
                                    <button type="button" className="text-current hover:underline" onClick={() => onPreview(file)}>
                                        观看
                                    </button>
                                ) : null}
                                {onRestore ? (
                                    <button type="button" className="text-current hover:underline" onClick={() => onRestore(file)}>
                                        还原
                                    </button>
                                ) : href ? (
                                    <Link href={href} onClick={onNavigate} className="text-current hover:underline">
                                        打开
                                    </Link>
                                ) : (
                                    "—"
                                )}
                            </div>
                        );
                    },
                },
            ]}
            locale={{ emptyText: empty }}
        />
    );
}

const storageTabs: { key: StorageCategory; label: string }[] = [
    { key: "canvas", label: "画布" }, { key: "assets", label: "我的素材" },
    { key: "images", label: "生图工作台" }, { key: "videos", label: "视频工作台" },
    { key: "showcase", label: "作品展示" }, { key: "other", label: "其他引用" },
    { key: "orphans", label: "可清理" },
];

function StorageFiles({ category, projectId, onPreview, onRestore, onNavigate }: {
    category?: StorageCategory; projectId?: string;
    onPreview: (file: StorageFileItem) => void; onRestore?: (file: StorageFileItem) => void;
    onNavigate: () => void;
}) {
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const [page, setPage] = useState(1);
    const query = useQuery({
        queryKey: ["storage-details", userId, sessionVersion, category, projectId, page],
        queryFn: () => getStorageFiles(token, { category, projectId, page }),
        enabled: Boolean(token && userId),
    });
    if (query.isError) return <div role="alert">{getErrorMessage(query.error, "文件加载失败")} <Button onClick={() => void query.refetch()}>重新加载</Button></div>;
    return <div aria-busy={query.isFetching}>
        <StorageFileTable files={query.data?.items} loading={query.isPending} onNavigate={onNavigate}
            onPreview={onPreview} onRestore={onRestore} empty="没有文件" />
        <Pagination current={page} pageSize={20} total={query.data?.total || 0} onChange={setPage}
            showSizeChanger={false} hideOnSinglePage className="mt-4" />
    </div>;
}

function StorageProjects({ onPreview, onNavigate }: {
    onPreview: (file: StorageFileItem) => void; onNavigate: () => void;
}) {
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const [page, setPage] = useState(1);
    const query = useQuery({
        queryKey: ["storage-details", userId, sessionVersion, "projects", page],
        queryFn: () => getStorageProjects(token, page), enabled: Boolean(token && userId),
    });
    if (query.isError) return <div role="alert">{getErrorMessage(query.error, "画布占用加载失败")} <Button onClick={() => void query.refetch()}>重新加载</Button></div>;
    return <Table<StorageProjectUsage> size="small" rowKey="id" scroll={{ x: 560 }} loading={query.isPending}
        dataSource={query.data?.items || []} locale={{ emptyText: "没有画布占用" }}
        pagination={{ current: page, pageSize: 20, total: query.data?.total || 0, onChange: setPage, showSizeChanger: false, hideOnSinglePage: true }}
        expandable={{ expandedRowRender: (project, _index, _indent, expanded) => expanded
            ? <StorageFiles key={project.id} projectId={project.id} onPreview={onPreview} onNavigate={onNavigate} /> : null,
            rowExpandable: (project) => project.objectCount > 0 }}
        columns={[
            { title: "画布", dataIndex: "title", ellipsis: true,
                render: (title: string, project) => <Link href={`/canvas?id=${encodeURIComponent(project.id)}`} onClick={onNavigate}>{title || project.id}</Link> },
            { title: "占用", dataIndex: "referencedBytes", width: 100, render: sizeLabel },
            { title: "可释放", dataIndex: "exclusiveBytes", width: 100, render: sizeLabel },
            { title: "文件", dataIndex: "objectCount", width: 72 },
        ]} />;
}

export function UserStorageSettings() {
    const { message } = App.useApp();
    const router = useRouter();
    const queryClient = useQueryClient();
    const onClose = useUserSettingsStore((state) => state.close);
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const load = useStorageUsageStore((state) => state.load);
    const cleanupOrphans = useStorageUsageStore((state) => state.cleanupOrphans);
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const [active, setActive] = useState<StorageCategory>("canvas");
    const [preview, setPreview] = useState<StorageFileItem | null>(null);
    const [cleaning, setCleaning] = useState(false);
    const categories = useQuery({ queryKey: ["storage-categories", userId, sessionVersion],
        queryFn: () => getStorageCategories(token), enabled: Boolean(token && userId) });
    useEffect(() => { void load(); }, [load, userId, sessionVersion]);
    const refreshDetails = () => Promise.all([
        queryClient.invalidateQueries({ queryKey: ["storage-categories", userId, sessionVersion] }),
        queryClient.invalidateQueries({ queryKey: ["storage-details", userId, sessionVersion] }),
    ]);
    const restoreFile = async (file: StorageFileItem) => {
        try {
            const canvas = useCanvasStore.getState();
            const existing = canvas.projects.find((item) => item.id === file.projectId);
            const projectId = existing?.id || await canvas.createProject(file.projectTitle ? `还原：${file.projectTitle}` : "还原的媒体");
            canvas.setPendingRestore({ projectId, storageKey: `server:${file.id}`, url: file.url, mimeType: file.mimeType,
                prompt: file.prompt || "", bytes: file.bytes, title: file.title, width: file.width, height: file.height,
                settings: file.settings, references: file.references || [] });
            onClose();
            router.push(`/canvas?id=${encodeURIComponent(projectId)}`);
        } catch (error) { message.error(getErrorMessage(error, "还原媒体失败")); }
    };
    const orphan = categories.data?.find((item) => item.category === "orphans");
    const cleanup = async () => {
        setCleaning(true);
        try {
            const result = await cleanupOrphans();
            await refreshDetails();
            message.success(`已清理 ${sizeLabel(result.deletedBytes)}`);
        } catch (error) { message.error(getErrorMessage(error, "清理失败")); }
        finally { setCleaning(false); }
    };
    return <>
        <div className="h-full min-h-0 min-w-0 space-y-5 overflow-y-auto p-5 sm:p-6" style={{ color: theme.node.text }}>
            <header><h2 className="m-0 text-lg font-semibold">云存储</h2>
                <p className="mt-1 text-xs" style={{ color: theme.node.muted }}>仅统计当前账号的云端文件，切换分类加载明细。</p></header>
            <StorageTotal />
            <div className="flex justify-end"><Button size="small" onClick={() => { void load(); void refreshDetails(); }}>刷新用量</Button></div>
            {categories.isError ? <div role="alert">分类统计加载失败 <Button onClick={() => void categories.refetch()}>重新加载</Button></div> : null}
            <Tabs activeKey={active} onChange={(key) => setActive(key as StorageCategory)} items={storageTabs.map((tab) => {
                const bucket = categories.data?.find((item) => item.category === tab.key);
                return { key: tab.key, label: tab.label, children: active === tab.key ? <div className="space-y-4">
                    <p className="text-xs" style={{ color: theme.node.muted }}>{categories.isPending ? "统计加载中…" : `${sizeLabel(bucket?.bytes || 0)} · ${bucket?.objectCount || 0} 个文件`}</p>
                    {tab.key === "orphans" ? <div className="flex flex-wrap items-center justify-between gap-3">
                        <span className="text-xs">未被引用的文件可观看、还原或清理。</span>
                        <Popconfirm title={`清理 ${orphan?.objectCount || 0} 个文件？`} description={`预计释放 ${sizeLabel(orphan?.bytes || 0)}`}
                            onConfirm={cleanup} okText="清理" cancelText="取消" okButtonProps={{ danger: true }} disabled={!orphan?.objectCount || cleaning}>
                            <Button danger size="small" loading={cleaning} disabled={!orphan?.objectCount}>清理未使用文件</Button>
                        </Popconfirm></div> : null}
                    {tab.key === "canvas" ? <>
                        <p className="text-xs" style={{ color: theme.node.muted }}>展开项目查看文件。任务历史保留的文件不会计入可释放空间。</p>
                        <StorageProjects onPreview={setPreview} onNavigate={onClose} />
                        <CanvasStorageFiles onPreview={setPreview} onNavigate={onClose} />
                    </> : <StorageFiles key={tab.key} category={tab.key} onPreview={setPreview}
                        onRestore={tab.key === "orphans" ? restoreFile : undefined} onNavigate={onClose} />}
                </div> : null };
            })} />
        </div>
        <Modal title={preview ? fileKind(preview.mimeType) : "观看"} open={Boolean(preview)} onCancel={() => setPreview(null)}
            footer={preview ? [<Button key="close" onClick={() => setPreview(null)}>关闭</Button>,
                <Button key="restore" type="primary" onClick={() => void restoreFile(preview)}>还原到画布</Button>] : null}
            width={720} centered destroyOnHidden>{preview ? <StorageFilePreview file={preview} /> : null}</Modal>
    </>;
}

function StorageTotal() {
    const usage = useStorageUsageStore((state) => state.usage);
    const loading = useStorageUsageStore((state) => state.loading);
    const error = useStorageUsageStore((state) => state.error);
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    return <div className="rounded-2xl px-5 py-4" style={{ background: theme.node.fill }}>
        <p className="m-0 text-xs">已用空间</p>
        {error ? <p role="alert">{error}</p> : loading || !usage ? <Spin /> : <>
            <p className="m-0 mt-1 text-3xl font-semibold tabular-nums">{sizeLabel(usage.usedBytes)}</p>
            <p className="m-0 mt-1 text-xs">{usage.objectCount} 个文件</p></>}
    </div>;
}

function CanvasStorageFiles(props: { onPreview: (file: StorageFileItem) => void; onNavigate: () => void }) {
    const [open, setOpen] = useState(false);
    return <div><Button size="small" onClick={() => setOpen(!open)}>{open ? "收起明细" : "查看全部画布文件（含任务历史）"}</Button>
        {open ? <StorageFiles category="canvas" {...props} /> : null}</div>;
}

function StorageFilePreview({ file }: { file: StorageFileItem }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const kind = fileKind(file.mimeType);
    return <div className="flex flex-col gap-3" style={{ color: theme.node.text }}>
        {file.projectTitle ? <p className="m-0 text-sm">原画布：{file.projectTitle}</p> : null}
        {file.prompt ? <p className="m-0 max-h-28 overflow-auto whitespace-pre-wrap text-xs leading-6"
            style={{ color: theme.node.muted }}>{file.prompt}</p> : null}
        {kind === "视频" ? <ControlledVideo storageKey={`server:${file.id}`} src={file.url} controls playsInline
            className="w-full rounded-xl" style={{ maxHeight: "60vh" }} />
            : kind === "图片" ? <ControlledImage storageKey={`server:${file.id}`} src={file.url} thumbnail={1600}
                alt="" className="w-full rounded-xl object-contain" style={{ maxHeight: "60vh" }} />
            : kind === "音频" ? <ControlledAudio storageKey={`server:${file.id}`} src={file.url} controls className="w-full" />
            : <button type="button" className="text-left hover:underline" onClick={() => {
                const popup = window.open("about:blank", "_blank");
                if (popup) popup.opener = null;
                void resolveStorageMediaUrl(`server:${file.id}`, file.url)
                    .then((url) => { if (popup) popup.location.href = url; }).catch(() => popup?.close());
            }}>打开文件</button>}
    </div>;
}
