"use client";
import { ControlledAudio, ControlledImage, ControlledVideo } from "@/components/controlled-media";

import { getErrorMessage } from "@/lib/error-message";
import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { App, Button, Modal, Popconfirm, Spin, Table } from "antd";
import { Film, File, Music2 } from "lucide-react";

import { useCanvasStore } from "@/app/(user)/canvas/stores/use-canvas-store";
import { canvasThemes } from "@/lib/canvas-theme";
import { formatBytes } from "@/lib/image-utils";
import type { StorageFileItem, StorageProjectUsage, StorageUsageBucket } from "@/services/api/storage";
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
            {kind === "图片" ? (
                <ControlledImage storageKey={`server:${file.id}`} src={file.url} alt="" className="size-full object-cover" />
            ) : kind === "视频" ? (
                <ControlledVideo storageKey={`server:${file.id}`} src={file.url} className="size-full object-cover" muted playsInline preload="metadata" />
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
}: {
    files?: StorageFileItem[];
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

function UsageBucketSection({ title, hint, href, onNavigate, bucket, empty }: { title: string; hint: string; href: string; onNavigate: () => void; bucket?: StorageUsageBucket; empty: string }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    return (
        <section className="min-w-0">
            <div className="mb-3">
                <Link href={href} onClick={onNavigate} className="m-0 text-sm font-medium text-current hover:underline">
                    {title}
                </Link>
                <p className="m-0 mt-1 text-xs" style={{ color: theme.node.muted }}>
                    {hint} · {sizeLabel(bucket?.bytes || 0)} · {bucket?.objectCount || 0} 个文件
                </p>
            </div>
            <StorageFileTable files={bucket?.files} empty={empty} onNavigate={onNavigate} />
        </section>
    );
}

export function UserStorageSettings() {
    const { message } = App.useApp();
    const router = useRouter();
    const onClose = useUserSettingsStore((state) => state.close);
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const usage = useStorageUsageStore((state) => state.usage);
    const loading = useStorageUsageStore((state) => state.loading);
    const error = useStorageUsageStore((state) => state.error);
    const load = useStorageUsageStore((state) => state.load);
    const cleanupOrphans = useStorageUsageStore((state) => state.cleanupOrphans);
    const projects = useCanvasStore((state) => state.projects);
    const createProject = useCanvasStore((state) => state.createProject);
    const setPendingRestore = useCanvasStore((state) => state.setPendingRestore);
    const [preview, setPreview] = useState<StorageFileItem | null>(null);

    useEffect(() => {
        void load();
    }, [load]);

    const orphanCount = usage?.orphans.objectCount || 0;
    const projectRows = (usage?.projects || []).map((project) => ({
        ...project,
        title: projects.find((item) => item.id === project.id)?.title || project.id,
    }));

    const restoreFile = async (file: StorageFileItem) => {
        try {
        const existing = file.projectId ? projects.find((item) => item.id === file.projectId) : undefined;
        const projectId = existing?.id || await createProject(file.projectTitle ? `还原：${file.projectTitle}` : "还原的媒体");
        setPendingRestore({
            projectId,
            storageKey: `server:${file.id}`,
            url: file.url,
            mimeType: file.mimeType,
            prompt: file.prompt || "",
            bytes: file.bytes,
            title: file.title,
            width: file.width,
            height: file.height,
            settings: file.settings,
            references: file.references || [],
        });
        onClose();
        router.push(`/canvas?id=${encodeURIComponent(projectId)}`);
        } catch (error) { message.error(getErrorMessage(error, "还原媒体失败")); }
    };

    return (
        <>
            <div className="h-full min-h-0 w-full min-w-0 space-y-5 overflow-x-hidden overflow-y-auto p-5 sm:p-6" style={{ color: theme.node.text }}>
                <header>
                    <h2 className="m-0 text-lg font-semibold">云存储</h2>
                    <p className="m-0 mt-1 text-xs leading-5" style={{ color: theme.node.muted }}>
                        仅统计当前账号的云端文件，不包含其他账号或浏览器本地文件
                    </p>
                </header>
                    {error ? (
                        <div role="alert" className="flex flex-col items-center gap-3 py-12 text-center">
                            <p className="m-0 text-sm">云存储用量加载失败：{error}</p>
                            <Button onClick={() => void load()}>重新加载</Button>
                        </div>
                    ) : loading || !usage ? (
                        <div role="status" className="flex flex-col items-center gap-3 py-12" style={{ color: theme.node.muted }}>
                            <Spin />
                            <span className="text-sm">正在加载云存储用量…</span>
                        </div>
                    ) : (
                        <>
                    <div className="rounded-2xl px-5 py-4" style={{ background: theme.node.fill }}>
                        <p className="m-0 text-xs" style={{ color: theme.node.muted }}>
                            已用空间
                        </p>
                        <p className="m-0 mt-1 text-3xl font-semibold tabular-nums tracking-tight">{sizeLabel(usage?.usedBytes || 0)}</p>
                        <p className="m-0 mt-1 text-xs" style={{ color: theme.node.muted }}>
                            {usage?.objectCount || 0} 个文件 · 下方分类互斥，合计等于已用空间
                        </p>
                    </div>

                    <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                        {[
                            { label: "画布", bytes: usage?.canvas?.bytes || 0, count: usage?.canvas?.objectCount || 0, href: "/canvas" },
                            { label: "我的素材", bytes: usage?.assets?.bytes || 0, count: usage?.assets?.objectCount || 0, href: "/assets" },
                            { label: "生图工作台", bytes: usage?.images?.bytes || 0, count: usage?.images?.objectCount || 0, href: "/image" },
                            { label: "视频工作台", bytes: usage?.videos?.bytes || 0, count: usage?.videos?.objectCount || 0, href: "/video" },
                            { label: "可清理", bytes: usage?.orphans?.bytes || 0, count: orphanCount },
                        ].map((item) => {
                            const body = (
                                <>
                                    <p className="m-0 text-[11px]" style={{ color: theme.node.muted }}>
                                        {item.label}
                                    </p>
                                    <p className="m-0 mt-1 text-sm font-medium tabular-nums">{sizeLabel(item.bytes)}</p>
                                    <p className="m-0 mt-0.5 text-[11px]" style={{ color: theme.node.muted }}>
                                        {item.count} 个文件
                                    </p>
                                </>
                            );
                            return item.href ? (
                                <Link key={item.label} href={item.href} onClick={onClose} className="rounded-2xl px-3 py-3 text-current no-underline transition hover:opacity-80" style={{ background: theme.node.fill }}>
                                    {body}
                                </Link>
                            ) : (
                                <div key={item.label} className="rounded-2xl px-3 py-3" style={{ background: theme.node.fill }}>
                                    {body}
                                </div>
                            );
                        })}
                    </div>

                    <section className="min-w-0">
                        <div className="mb-3 flex flex-wrap items-end justify-between gap-3">
                            <div>
                                <p className="m-0 text-sm font-medium">可清理文件</p>
                                <p className="m-0 mt-1 text-xs" style={{ color: theme.node.muted }}>
                                    没有被画布、素材或工作台引用的文件。可单独观看，还原会把提示词和媒体作为两个节点放回原画布；原画布不在时新建画布。
                                </p>
                            </div>
                            <Popconfirm
                                title={`清理 ${orphanCount} 个文件？`}
                                description={`将释放 ${sizeLabel(usage?.orphans.bytes || 0)}`}
                                okText="清理"
                                cancelText="取消"
                                okButtonProps={{ danger: true }}
                                disabled={!orphanCount || loading}
                                onConfirm={() =>
                                    cleanupOrphans()
                                        .then((result) => message.success(`已清理 ${sizeLabel(result.deletedBytes)}`))
                                        .catch((error) => message.error(getErrorMessage(error, "清理失败")))
                                }
                            >
                                <Button danger size="small" disabled={!orphanCount || loading}>
                                    清理未使用文件
                                </Button>
                            </Popconfirm>
                        </div>
                        <StorageFileTable files={usage?.orphans.files} empty="没有可清理的文件" onPreview={setPreview} onRestore={restoreFile} />
                    </section>

                    <section className="min-w-0">
                        <div className="mb-3">
                            <Link href="/canvas" onClick={onClose} className="text-sm font-medium text-current hover:underline">
                                画布项目
                            </Link>
                            <p className="m-0 mt-1 text-xs" style={{ color: theme.node.muted }}>
                                展开看该画布占用的全部文件；可释放为删除画布时能收回的部分
                            </p>
                        </div>
                        <Table
                            className="min-w-0 max-w-full overflow-hidden"
                            scroll={{ x: 560 }}
                            size="small"
                            rowKey="id"
                            pagination={false}
                            dataSource={projectRows}
                            locale={{ emptyText: "没有画布占用" }}
                            expandable={{
                                expandedRowRender: (project: StorageProjectUsage) => <StorageFileTable files={project.referencedFiles || project.exclusiveFiles} empty="没有画布文件" onNavigate={onClose} onPreview={setPreview} />,
                                rowExpandable: (project: StorageProjectUsage) => Boolean((project.referencedFiles || project.exclusiveFiles)?.length),
                            }}
                            columns={[
                                {
                                    title: "画布",
                                    dataIndex: "title",
                                    ellipsis: true,
                                    render: (title: string, project: StorageProjectUsage) => (
                                        <Link
                                            href={`/canvas?id=${encodeURIComponent(project.id)}`}
                                            onClick={(event) => {
                                                event.stopPropagation();
                                                onClose();
                                            }}
                                            className="text-current hover:underline"
                                        >
                                            {title}
                                        </Link>
                                    ),
                                },
                                { title: "占用", dataIndex: "referencedBytes", width: 100, render: (bytes: number) => <span className="tabular-nums">{sizeLabel(bytes)}</span> },
                                { title: "可释放", dataIndex: "exclusiveBytes", width: 100, render: (bytes: number) => <span className="tabular-nums">{sizeLabel(bytes)}</span> },
                                { title: "文件", dataIndex: "objectCount", width: 72, render: (count: number) => count || 0 },
                            ]}
                        />
                    </section>

                    <UsageBucketSection title="我的素材" hint="点击标题打开素材库" href="/assets" onNavigate={onClose} bucket={usage?.assets} empty="没有素材占用" />
                    <UsageBucketSection title="生图工作台" hint="点击标题打开生图工作台" href="/image" onNavigate={onClose} bucket={usage?.images} empty="没有生图占用" />
                    <UsageBucketSection title="视频工作台" hint="点击标题打开视频创作台" href="/video" onNavigate={onClose} bucket={usage?.videos} empty="没有视频占用" />
                        </>
                    )}
            </div>
            <Modal
                title={preview ? fileKind(preview.mimeType) : "观看"}
                open={Boolean(preview)}
                onCancel={() => setPreview(null)}
                footer={
                    preview
                        ? [
                              <Button key="close" onClick={() => setPreview(null)}>
                                  关闭
                              </Button>,
                              <Button key="restore" type="primary" onClick={() => restoreFile(preview)}>
                                  还原到画布
                              </Button>,
                          ]
                        : null
                }
                width={720}
                centered
                destroyOnHidden
            >
                {preview ? <StorageFilePreview file={preview} /> : null}
            </Modal>
        </>
    );
}

function StorageFilePreview({ file }: { file: StorageFileItem }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const kind = fileKind(file.mimeType);
    return (
        <div className="flex flex-col gap-3" style={{ color: theme.node.text }}>
            {file.projectTitle ? <p className="m-0 text-sm">原画布：{file.projectTitle}</p> : null}
            {file.prompt ? (
                <p className="m-0 max-h-28 overflow-auto whitespace-pre-wrap text-xs leading-6" style={{ color: theme.node.muted }}>
                    {file.prompt}
                </p>
            ) : null}
            {kind === "视频" ? (
                <ControlledVideo storageKey={`server:${file.id}`} src={file.url} controls playsInline className="w-full rounded-xl bg-black" style={{ maxHeight: "60vh" }} />
            ) : kind === "图片" ? (
                <ControlledImage storageKey={`server:${file.id}`} src={file.url} alt="" className="w-full rounded-xl object-contain" style={{ maxHeight: "60vh" }} />
            ) : kind === "音频" ? (
                <ControlledAudio storageKey={`server:${file.id}`} src={file.url} controls className="w-full" />
            ) : (
                <button type="button" className="text-left hover:underline" onClick={() => { const popup = window.open("about:blank", "_blank"); if (popup) popup.opener = null; void resolveStorageMediaUrl(`server:${file.id}`, file.url).then((url) => { if (popup) popup.location.href = url; }).catch(() => popup?.close()); }}>
                    打开文件
                </button>
            )}
        </div>
    );
}
