"use client";
import { ControlledImage } from "@/components/controlled-media";

import { getErrorMessage } from "@/lib/error-message";
import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { useQuery } from "@tanstack/react-query";
import { App, Button, Empty, Input, Modal, Pagination, Segmented, Spin, Tabs, Tag } from "antd";
import { ImagePlus, Plus, Search } from "lucide-react";

import { canvasThemes, type CanvasTheme } from "@/lib/canvas-theme";
import { cn } from "@/lib/utils";
import { useAssetStore, type Asset } from "@/stores/use-asset-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { fetchAssetLibrary, type AssetLibraryItem } from "@/services/api/assets";
import { uploadAssetMediaFile } from "@/services/file-storage";
import { uploadImage } from "@/services/image-storage";
import type { InsertAssetPayload } from "../types";

export type { InsertAssetPayload } from "../types";

export type AssetPickerTab = "my-assets" | "library";

type Props = {
    open: boolean;
    defaultTab?: AssetPickerTab;
    onInsert: (payload: InsertAssetPayload) => void;
    onClose: () => void;
};

export function AssetPickerModal({ open, defaultTab = "my-assets", onInsert, onClose }: Props) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const [activeTab, setActiveTab] = useState<AssetPickerTab>(defaultTab);

    useEffect(() => {
        if (open) setActiveTab(defaultTab);
    }, [open, defaultTab]);

    return (
        <Modal title="选择素材" open={open} onCancel={onClose} footer={null} width={860} destroyOnHidden styles={{ body: { padding: "0 24px 24px", minHeight: 480 } }}>
            <Tabs
                activeKey={activeTab}
                onChange={(key) => setActiveTab(key as AssetPickerTab)}
                items={[
                    { key: "my-assets", label: "我的素材", children: <MyAssetsTab theme={theme} onInsert={onInsert} /> },
                    { key: "library", label: "素材库", children: <LibraryTab theme={theme} onInsert={onInsert} /> },
                ]}
            />
        </Modal>
    );
}

const PAGE_SIZE = 8;

const kindOptions = [
    { label: "全部", value: "all" },
    { label: "文本", value: "text" },
    { label: "图片", value: "image" },
    { label: "视频", value: "video" },
    { label: "音频", value: "audio" },
];

function LibraryTab({ theme, onInsert }: { theme: CanvasTheme; onInsert: (payload: InsertAssetPayload) => void }) {
    const { message } = App.useApp();
    const [keyword, setKeyword] = useState("");
    const [kindFilter, setKindFilter] = useState("");
    const [page, setPage] = useState(1);
    const [inserting, setInserting] = useState<string | null>(null);

    const query = useQuery({
        queryKey: ["asset-picker-library", keyword, kindFilter, page],
        queryFn: () => fetchAssetLibrary({ keyword, type: kindFilter, page, pageSize: PAGE_SIZE }),
        retry: false,
    });

    const items = query.data?.items || [];
    const total = query.data?.total || 0;

    const handleInsert = async (asset: AssetLibraryItem) => {
        try {
            setInserting(asset.id);
            if (asset.type === "text") {
                onInsert({ kind: "text", content: asset.content, title: asset.title, source: "library" });
            } else if (asset.type === "video") {
                onInsert({ kind: "video", url: asset.url, title: asset.title, source: "library" });
            } else if (asset.type === "audio") {
                onInsert({ kind: "audio", url: asset.url, title: asset.title, source: "library" });
            } else {
                onInsert({ kind: "image", dataUrl: asset.url || asset.coverUrl, title: asset.title, source: "library" });
            }
        } catch {
            message.error("插入失败");
        } finally {
            setInserting(null);
        }
    };

    return (
        <div className="space-y-4">
            <div className="flex flex-wrap items-center gap-3">
                <Input
                    className="w-56"
                    size="small"
                    prefix={<Search className="size-3.5" style={{ color: theme.node.faint }} />}
                    placeholder="搜索素材"
                    value={keyword}
                    allowClear
                    onChange={(e) => {
                        setPage(1);
                        setKeyword(e.target.value);
                    }}
                />
                <div className="flex gap-1.5">
                    {[
                        { label: "全部", value: "" },
                        { label: "文本", value: "text" },
                        { label: "图片", value: "image" },
                        { label: "视频", value: "video" },
                        { label: "音频", value: "audio" },
                    ].map((opt) => (
                        <Tag.CheckableTag
                            key={opt.value || "all"}
                            checked={kindFilter === opt.value}
                            className={cn("prompt-filter-tag", kindFilter === opt.value && "is-active")}
                            onChange={() => {
                                setPage(1);
                                setKindFilter(opt.value);
                            }}
                        >
                            {opt.label}
                        </Tag.CheckableTag>
                    ))}
                </div>
            </div>

            {query.isLoading ? (
                <div className="flex justify-center py-16">
                    <Spin />
                </div>
            ) : items.length ? (
                <div className="grid grid-cols-4 gap-3">
                    {items.map((asset) => (
                        <PickerCard key={asset.id} theme={theme} title={asset.title} kind={asset.type} cover={asset.coverUrl} loading={inserting === asset.id} onClick={() => void handleInsert(asset)} />
                    ))}
                </div>
            ) : (
                <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="没有素材" className="py-12" />
            )}

            {total > PAGE_SIZE && (
                <div className="flex justify-center">
                    <Pagination size="small" current={page} pageSize={PAGE_SIZE} total={total} onChange={setPage} showSizeChanger={false} />
                </div>
            )}
        </div>
    );
}

function PickerCard({ theme, title, kind, cover, loading, onClick }: { theme: CanvasTheme; title: string; kind: string; cover: string; loading?: boolean; onClick: () => void }) {
    return (
        <button
            type="button"
            className="group relative cursor-pointer overflow-hidden rounded-lg border border-[var(--canvas-border)] bg-[var(--canvas-panel)] text-left transition hover:border-[var(--canvas-hover)] hover:shadow-md"
            style={
                {
                    "--canvas-panel": theme.node.panel,
                    "--canvas-border": theme.toolbar.border,
                    "--canvas-hover": theme.node.activeStroke,
                    "--canvas-text": theme.node.text,
                    "--canvas-muted": theme.node.muted,
                    "--canvas-fill": theme.node.fill,
                } as CSSProperties
            }
            onClick={onClick}
            disabled={loading}
        >
            {cover ? (
                <ControlledImage src={cover} thumbnail={640} alt={title} className="aspect-[4/3] w-full object-cover" />
            ) : (
                <div className="flex aspect-[4/3] items-center justify-center bg-[var(--canvas-fill)] p-3 text-center text-xs leading-5 text-[var(--canvas-muted)]">{title}</div>
            )}
            <div className="p-2.5">
                <div className="flex items-center justify-between gap-2">
                    <span className="line-clamp-1 text-xs font-medium text-[var(--canvas-text)]">{title}</span>
                    <Tag className="m-0 shrink-0 text-[10px]">{kind === "image" ? "图片" : kind === "video" ? "视频" : kind === "audio" ? "音频" : "文本"}</Tag>
                </div>
            </div>
            {loading && (
                <div className="absolute inset-0 flex items-center justify-center" style={{ background: theme.canvas.selectionFill }}>
                    <Spin size="small" />
                </div>
            )}
            <div className="pointer-events-none absolute inset-0 flex items-center justify-center text-sm font-medium opacity-0 transition group-hover:opacity-100" style={{ background: theme.canvas.selectionStroke, color: theme.node.panel }}>
                插入
            </div>
        </button>
    );
}

function MyAssetsTab({ theme, onInsert }: { theme: CanvasTheme; onInsert: (payload: InsertAssetPayload) => void }) {
    const { message } = App.useApp();
    const assets = useAssetStore((state) => state.assets);
    const addAsset = useAssetStore((state) => state.addAsset);
    const [keyword, setKeyword] = useState("");
    const [kindFilter, setKindFilter] = useState("all");
    const [page, setPage] = useState(1);
    const [createOpen, setCreateOpen] = useState(false);
    const [createKind, setCreateKind] = useState<"text" | "image" | "video" | "audio">("image");
    const [createTitle, setCreateTitle] = useState("");
    const [createText, setCreateText] = useState("");
    const [createUrl, setCreateUrl] = useState("");
    const [saving, setSaving] = useState(false);
    const fileInputRef = useRef<HTMLInputElement>(null);
    const [selectedFile, setSelectedFile] = useState<File | null>(null);

    const filtered = useMemo(() => {
        const query = keyword.trim().toLowerCase();
        return assets
            .filter((a) => a.kind === "text" || a.kind === "image" || a.kind === "video" || a.kind === "audio")
            .filter((a) => kindFilter === "all" || a.kind === kindFilter)
            .filter((a) => !query || [a.title, ...(a.tags || [])].join(" ").toLowerCase().includes(query));
    }, [assets, keyword, kindFilter]);

    const visible = useMemo(() => filtered.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE), [filtered, page]);

    useEffect(() => {
        const maxPage = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE));
        setPage((v) => Math.min(v, maxPage));
    }, [filtered.length]);

    const handleInsert = async (asset: Asset) => {
        try {
            if (asset.kind === "text") {
                onInsert({ kind: "text", content: asset.data.content, title: asset.title, assetId: asset.id, source: "asset" });
            } else if (asset.kind === "image") {
                onInsert({
                    kind: "image",
                    dataUrl: asset.data.dataUrl,
                    storageKey: asset.data.storageKey,
                    title: asset.title,
                    assetId: asset.id,
                    width: asset.data.width,
                    height: asset.data.height,
                    bytes: asset.data.bytes,
                    mimeType: asset.data.mimeType,
                    source: "asset",
                });
            } else if (asset.kind === "video") {
                onInsert({
                    kind: "video",
                    url: asset.data.url,
                    storageKey: asset.data.storageKey,
                    title: asset.title,
                    assetId: asset.id,
                    width: asset.data.width,
                    height: asset.data.height,
                    bytes: asset.data.bytes,
                    mimeType: asset.data.mimeType,
                    source: "asset",
                });
            } else {
                onInsert({
                    kind: "audio",
                    url: asset.data.url,
                    storageKey: asset.data.storageKey,
                    title: asset.title,
                    assetId: asset.id,
                    bytes: asset.data.bytes,
                    mimeType: asset.data.mimeType,
                    durationMs: asset.data.durationMs,
                    source: "asset",
                });
            }
        } catch (error) {
            message.error(getErrorMessage(error, "读取素材失败"));
        }
    };

    const resetCreateForm = () => {
        setCreateTitle("");
        setCreateText("");
        setCreateUrl("");
        setSelectedFile(null);
        if (fileInputRef.current) fileInputRef.current.value = "";
    };

    const createAsset = async () => {
        const title = createTitle.trim();
        if (!title) {
            message.error("请输入素材名称");
            return;
        }
        setSaving(true);
        try {
            if (createKind === "text") {
                const content = createText.trim();
                if (!content) {
                    message.error("请输入文本内容");
                    return;
                }
                await addAsset({ kind: "text", title, coverUrl: "", tags: [], source: "素材选择器", data: { content } });
            } else if (createKind === "image") {
                if (!selectedFile && !createUrl.trim()) {
                    message.error("请选择图片或填写图片 URL");
                    return;
                }
                const stored = selectedFile ? await uploadImage(selectedFile) : null;
                await addAsset({
                    kind: "image",
                    title,
                    coverUrl: stored?.url || createUrl.trim(),
                    tags: [],
                    source: "素材选择器",
                    data: stored
                        ? { dataUrl: stored.url, storageKey: stored.storageKey, width: stored.width, height: stored.height, bytes: stored.bytes, mimeType: stored.mimeType }
                        : { dataUrl: createUrl.trim(), width: 0, height: 0, bytes: 0, mimeType: "image/*" },
                });
            } else if (createKind === "video") {
                if (!selectedFile && !createUrl.trim()) {
                    message.error("请选择视频或填写视频 URL");
                    return;
                }
                const stored = selectedFile ? await uploadAssetMediaFile(selectedFile, "asset-video") : null;
                await addAsset({
                    kind: "video",
                    title,
                    coverUrl: "",
                    tags: [],
                    source: "素材选择器",
                    data: stored
                        ? { url: stored.url, storageKey: stored.storageKey, width: stored.width || 0, height: stored.height || 0, bytes: stored.bytes, mimeType: stored.mimeType }
                        : { url: createUrl.trim(), width: 0, height: 0, bytes: 0, mimeType: "video/mp4" },
                });
            } else {
                if (!selectedFile && !createUrl.trim()) {
                    message.error("请选择音频或填写音频 URL");
                    return;
                }
                const stored = selectedFile ? await uploadAssetMediaFile(selectedFile, "asset-audio") : null;
                await addAsset({
                    kind: "audio",
                    title,
                    coverUrl: "",
                    tags: [],
                    source: "素材选择器",
                    data: stored ? { url: stored.url, storageKey: stored.storageKey, bytes: stored.bytes, mimeType: stored.mimeType, durationMs: stored.durationMs } : { url: createUrl.trim(), mimeType: "audio/mpeg" },
                });
            }
            message.success("素材已新增");
            setCreateOpen(false);
            resetCreateForm();
        } catch (error) {
            message.error(getErrorMessage(error, "新增素材失败"));
        } finally {
            setSaving(false);
        }
    };

    return (
        <div className="space-y-4">
            <div className="flex flex-wrap items-center gap-3">
                <Input
                    className="w-56"
                    size="small"
                    prefix={<Search className="size-3.5" style={{ color: theme.node.faint }} />}
                    placeholder="搜索素材"
                    value={keyword}
                    allowClear
                    onChange={(e) => {
                        setPage(1);
                        setKeyword(e.target.value);
                    }}
                />
                <div className="flex gap-1.5">
                    {kindOptions.map((opt) => (
                        <Tag.CheckableTag
                            key={opt.value}
                            checked={kindFilter === opt.value}
                            className={cn("prompt-filter-tag", kindFilter === opt.value && "is-active")}
                            onChange={() => {
                                setPage(1);
                                setKindFilter(opt.value);
                            }}
                        >
                            {opt.label}
                        </Tag.CheckableTag>
                    ))}
                </div>
                <Button size="small" icon={<Plus className="size-3.5" />} onClick={() => setCreateOpen(true)}>
                    新增素材
                </Button>
            </div>

            {visible.length ? (
                <div className="grid grid-cols-4 gap-3">
                    {visible.map((asset) => (
                        <PickerCard key={asset.id} theme={theme} title={asset.title} kind={asset.kind} cover={asset.coverUrl || (asset.kind === "image" ? asset.data.dataUrl : "")} onClick={() => void handleInsert(asset)} />
                    ))}
                </div>
            ) : (
                <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="没有素材" className="py-12" />
            )}

            {filtered.length > PAGE_SIZE && (
                <div className="flex justify-center">
                    <Pagination size="small" current={page} pageSize={PAGE_SIZE} total={filtered.length} onChange={setPage} showSizeChanger={false} />
                </div>
            )}
            <Modal
                title="新增素材"
                open={createOpen}
                onCancel={() => {
                    setCreateOpen(false);
                    resetCreateForm();
                }}
                onOk={() => void createAsset()}
                okText="保存素材"
                cancelText="取消"
                centered
                width={560}
                okButtonProps={{ className: "!h-10 !rounded-lg !px-5" }}
                cancelButtonProps={{ type: "text", className: "!h-10 !rounded-lg !px-4" }}
                styles={{ body: { paddingTop: 16, maxHeight: "calc(100dvh - 240px)", overflowY: "auto" }, footer: { marginTop: 24, paddingTop: 16, borderTop: "1px solid var(--border)" } }}
                confirmLoading={saving}
                destroyOnHidden
            >
                <div className="space-y-5">
                    <div className="space-y-2">
                        <div className="text-sm font-medium">素材类型</div>
                        <Segmented block size="large" aria-label="素材类型" value={createKind} options={[
                            { value: "image", label: "图片" },
                            { value: "text", label: "文本" },
                            { value: "video", label: "视频" },
                            { value: "audio", label: "音频" },
                        ]} onChange={(value) => setCreateKind(value as Asset["kind"])} />
                    </div>
                    <label className="block space-y-2" htmlFor="picker-asset-title"><span className="block text-sm font-medium">素材名称</span><Input id="picker-asset-title" size="large" value={createTitle} placeholder="给素材起一个容易检索的名字" onChange={(event) => setCreateTitle(event.target.value)} /></label>
                    {createKind === "text" ? (
                        <label className="block space-y-2" htmlFor="picker-asset-text"><span className="block text-sm font-medium">文本内容</span><Input.TextArea id="picker-asset-text" value={createText} autoSize={{ minRows: 5, maxRows: 10 }} placeholder="输入提示词、说明文案或参考描述" onChange={(event) => setCreateText(event.target.value)} /></label>
                    ) : (
                        <div className="space-y-3">
                            <div className="text-sm font-medium">{createKind === "image" ? "图片内容" : createKind === "video" ? "视频内容" : "音频内容"}</div>
                            <input
                                ref={fileInputRef}
                                type="file"
                                accept={createKind === "image" ? "image/*" : createKind === "video" ? "video/*" : "audio/mpeg,audio/wav,audio/x-wav,.mp3,.wav"}
                                className="hidden"
                                onChange={(event) => setSelectedFile(event.target.files?.[0] || null)}
                            />
                            <Button block className="!h-12 !justify-center !rounded-lg !shadow-none" icon={<ImagePlus className="size-4 shrink-0" />} onClick={() => fileInputRef.current?.click()}>
                                <span className="min-w-0 truncate">{selectedFile ? selectedFile.name : createKind === "image" ? "选择图片" : createKind === "video" ? "选择视频" : "选择音频"}</span>
                            </Button>
                            <label className="block space-y-2" htmlFor="picker-asset-url"><span className="block text-xs text-muted-foreground">或使用链接</span><Input id="picker-asset-url" size="large" value={createUrl} placeholder={createKind === "image" ? "粘贴图片 URL" : createKind === "video" ? "粘贴视频 URL" : "粘贴音频 URL"} onChange={(event) => setCreateUrl(event.target.value)} /></label>
                        </div>
                    )}
                </div>
            </Modal>
        </div>
    );
}
