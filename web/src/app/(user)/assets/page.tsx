"use client";
import { ControlledAudio, ControlledImage, ControlledPreviewImage, ControlledVideo } from "@/components/controlled-media";

import { Copy, Download, FileDown, FileUp, PencilLine, Plus, Search, Trash2, X } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { App, Button, Card, Drawer, Input, Modal, Pagination, Space, Tag, Typography } from "antd";
import { FocusScope } from "@radix-ui/react-focus-scope";
import { saveAs } from "file-saver";

import { useCopyText } from "@/hooks/use-copy-text";
import { formatBytes } from "@/lib/image-utils";
import { getWorkspacePopupContainer, PageHeader } from "@/components/layout/workspace-page";
import { WorkspaceState } from "@/components/layout/workspace-state";
import { useAssetStore, type Asset, type AssetKind } from "@/stores/use-asset-store";
import { exportAssets, readAssetPackage } from "./asset-transfer";
import { AssetFormModal } from "@/components/assets/asset-form-modal";
import { downloadRemoteMedia, resolveMediaUrl } from "@/services/file-storage";
import { resolveImageUrl } from "@/services/image-storage";
import { downloadAudioSubtitle } from "@/services/api/audio";
import { getErrorMessage } from "@/lib/error-message";
import { useUserStore } from "@/stores/use-user-store";
import { isBusinessConflict } from "@/services/api/request";

const kindOptions = [
    { label: "全部", value: "all" },
    { label: "文本", value: "text" },
    { label: "图片", value: "image" },
    { label: "视频", value: "video" },
    { label: "音频", value: "audio" },
];

export default function AssetsPage() {
    const { message } = App.useApp();
    const copyText = useCopyText();
    const assetInputRef = useRef<HTMLInputElement>(null);
    const openedQueryIdRef = useRef("");
    const assets = useAssetStore((state) => state.assets);
    const addAsset = useAssetStore((state) => state.addAsset);
    const removeAsset = useAssetStore((state) => state.removeAsset);
    const [keyword, setKeyword] = useState("");
    const [kindFilter, setKindFilter] = useState<AssetKind | "all">("all");
    const [page, setPage] = useState(1);
    const [pageSize, setPageSize] = useState(10);
    const [editingAsset, setEditingAsset] = useState<Asset | null>(null);
    const [isAssetOpen, setIsAssetOpen] = useState(false);
    const [previewAsset, setPreviewAsset] = useState<Asset | null>(null);
    const [deletingAsset, setDeletingAsset] = useState<Asset | null>(null);
    const deleteRevisionRef = useRef<number | undefined>(undefined);
    const deleteSessionRef = useRef(-1);
    const importRevisionRef = useRef<number | undefined>(undefined);
    const [pendingImports, setPendingImports] = useState<Asset[]>([]);
    const [refreshing, setRefreshing] = useState(false);
    const sessionVersion = useUserStore((state) => state.sessionVersion);

    useEffect(() => {
        setPendingImports([]);
        importRevisionRef.current = undefined;
        setRefreshing(false);
        setDeletingAsset(null);
        setEditingAsset(null);
        setIsAssetOpen(false);
        setPreviewAsset(null);
    }, [sessionVersion]);

    const refreshAssets = async () => {
        const { token, user } = useUserStore.getState();
        if (!token || !user?.id) return;
        setRefreshing(true);
        try {
            await useAssetStore.getState().hydrateAccountAssets(token, user.id);
            if (useUserStore.getState().sessionVersion === sessionVersion) setDeletingAsset(null);
            if (useUserStore.getState().sessionVersion === sessionVersion) importRevisionRef.current = useAssetStore.getState().revision;
        } catch (error) {
            message.error(getErrorMessage(error, "刷新素材失败"));
        } finally {
            if (useUserStore.getState().sessionVersion === sessionVersion) setRefreshing(false);
        }
    };
    const validAssets = useMemo(() => assets.filter((asset) => asset.kind === "text" || asset.kind === "image" || asset.kind === "video" || asset.kind === "audio"), [assets]);

    const filteredAssets = useMemo(() => {
        const query = keyword.trim().toLowerCase();
        return validAssets.filter((asset) => {
            if (kindFilter !== "all" && asset.kind !== kindFilter) return false;
            if (!query) return true;
            return assetSearchText(asset).includes(query);
        });
    }, [validAssets, keyword, kindFilter]);

    const visibleAssets = useMemo(() => {
        const start = (page - 1) * pageSize;
        return filteredAssets.slice(start, start + pageSize);
    }, [filteredAssets, page, pageSize]);

    useEffect(() => {
        const id = new URLSearchParams(window.location.search).get("id")?.trim() || "";
        if (!id || openedQueryIdRef.current === id) return;
        const asset = validAssets.find((item) => item.id === id);
        if (!asset) return;
        openedQueryIdRef.current = id;
        setKindFilter("all");
        setKeyword("");
        setPreviewAsset(asset);
        const index = validAssets.findIndex((item) => item.id === id);
        if (index >= 0) setPage(Math.floor(index / pageSize) + 1);
    }, [validAssets, pageSize]);

    const openCreate = () => {
        setEditingAsset(null);
        setIsAssetOpen(true);
    };

    const openEdit = (asset: Asset) => {
        setEditingAsset(asset);
        setIsAssetOpen(true);
    };

    const copyAssetText = async (asset: Asset) => {
        if (asset.kind !== "text") return;
        copyText(asset.data.content, "文本已复制");
    };

    const downloadAsset = async (asset: Asset) => {
        if (asset.kind !== "image" && asset.kind !== "video" && asset.kind !== "audio") return;
        try {
            const original = asset.kind === "audio" && Boolean(asset.data.downloadStorageKey || asset.data.downloadUrl);
            const url = asset.kind === "image" ? await resolveImageUrl(asset.data.storageKey, asset.data.dataUrl) : await resolveMediaUrl(original && asset.kind === "audio" ? asset.data.downloadStorageKey : asset.data.storageKey, original && asset.kind === "audio" ? asset.data.downloadUrl || "" : asset.data.url);
            const mime = original && asset.kind === "audio" ? asset.data.downloadMimeType || "audio/pcm" : asset.data.mimeType;
            const extension = mime.includes("pcm") ? "pcm" : mime.includes("mpeg") ? "mp3" : mime.includes("ogg") ? "ogg" : mime.split("/")[1] || "bin";
            saveAs(await downloadRemoteMedia(url), `${asset.title || "asset"}.${extension}`);
        } catch (error) {
            message.error(getErrorMessage(error, "素材下载失败"));
        }
    };

    const exportAllAssets = async () => {
        if (!validAssets.length) {
            message.warning("暂无素材可导出");
            return;
        }
        await exportAssets(validAssets);
    };

    const importAssetZip = async (file?: File) => {
        if (!file && !pendingImports.length) return;
        const version = useUserStore.getState().sessionVersion;
        if (file) importRevisionRef.current = useAssetStore.getState().revision;
        try {
            let remaining = file ? await readAssetPackage(file) : pendingImports;
            if (useUserStore.getState().sessionVersion !== version) return;
            setPendingImports(remaining);
            const count = remaining.length;
            while (remaining.length) {
                const payload = { ...remaining[0] } as Record<string, unknown>;
                delete payload.id;
                delete payload.createdAt;
                delete payload.updatedAt;
                await addAsset(payload as Parameters<typeof addAsset>[0], importRevisionRef.current);
                if (useUserStore.getState().sessionVersion !== version) return;
                importRevisionRef.current = useAssetStore.getState().revision;
                remaining = remaining.slice(1);
                setPendingImports(remaining);
            }
            message.success(`已导入 ${count} 个素材`);
            if (assetInputRef.current) assetInputRef.current.value = "";
        } catch (error) {
            if (useUserStore.getState().sessionVersion !== version) return;
            message.error(isBusinessConflict(error) ? "素材已更新，未导入的素材已保留。请刷新后点击继续导入" : getErrorMessage(error, "导入失败，请选择有效的素材压缩包"));
        }
    };

    const confirmDelete = async () => {
        if (!deletingAsset) return;
        try {
            if (deleteSessionRef.current !== useUserStore.getState().sessionVersion) throw new Error("登录状态已变化，请重新操作");
            await removeAsset(deletingAsset.id, deleteRevisionRef.current);
            message.success("素材已删除");
            setDeletingAsset(null);
        } catch (error) { message.error(isBusinessConflict(error) ? "素材已更新，删除尚未执行，请刷新后重新选择" : getErrorMessage(error, "删除素材失败")); }
    };

    return (
        <>
            <PageHeader title="我的素材" meta={`共 ${filteredAssets.length} 项`} actions={<>
                <Button loading={refreshing} disabled={isAssetOpen} onClick={() => void refreshAssets()}>刷新</Button>
                {pendingImports.length ? <Button onClick={() => void importAssetZip()}>继续导入剩余 {pendingImports.length} 个素材</Button> : null}
                <Button icon={<FileDown className="size-4" aria-hidden />} onClick={() => void exportAllAssets()}>导出</Button>
                <Button icon={<FileUp className="size-4" aria-hidden />} onClick={() => assetInputRef.current?.click()}>导入</Button>
                <Button type="primary" icon={<Plus className="size-4" aria-hidden />} onClick={openCreate}>新增素材</Button>
            </>} />
            <section aria-label="素材搜索与筛选" className="space-y-4 border-b border-border pb-5">
                <Input.Search aria-label="搜索我的素材" className="w-full sm:max-w-96" allowClear prefix={<Search className="size-4 text-muted-foreground" aria-hidden />} value={keyword} placeholder="搜索标题、内容、标签或来源" onChange={(event) => { setPage(1); setKeyword(event.target.value); }} onSearch={(value) => { setPage(1); setKeyword(value); }} />
                <div role="group" aria-label="素材类型" className="flex items-start gap-3">
                    <span className="shrink-0 py-1.5 text-[13px] text-muted-foreground">类型</span>
                    <div className="flex min-w-0 flex-wrap gap-1">{kindOptions.map((option) => <button key={option.value} type="button" className="workspace-filter-button" aria-pressed={kindFilter === option.value} onClick={() => { setPage(1); setKindFilter(option.value as AssetKind | "all"); }}>{option.label}</button>)}</div>
                </div>
            </section>
            <section aria-label="我的素材列表" className="space-y-5">
                {visibleAssets.length ? <div className="workspace-collection-grid">{visibleAssets.map((asset) => <AssetCard key={asset.id} asset={asset} onOpen={() => setPreviewAsset(asset)} onEdit={() => openEdit(asset)} onCopy={copyAssetText} onDownload={downloadAsset} onDelete={() => { deleteRevisionRef.current = useAssetStore.getState().revision; deleteSessionRef.current = useUserStore.getState().sessionVersion; setDeletingAsset(asset); }} />)}</div> : <WorkspaceState variant={keyword || kindFilter !== "all" ? "no-results" : "empty"} title={keyword || kindFilter !== "all" ? "没有匹配的素材" : "还没有收藏素材"} description={keyword || kindFilter !== "all" ? "调整关键词或清除类型筛选。" : "新增素材，或从素材库、提示词中心收藏内容。"} action={keyword || kindFilter !== "all" ? <Button onClick={() => { setKeyword(""); setKindFilter("all"); setPage(1); }}>清除筛选</Button> : <Button onClick={openCreate}>新增素材</Button>} />}
                {filteredAssets.length ? <nav aria-label="我的素材分页" className="flex justify-center border-t border-border pt-5"><Pagination current={page} pageSize={pageSize} total={filteredAssets.length} showSizeChanger pageSizeOptions={[10, 20, 50, 100]} onChange={(nextPage, nextPageSize) => { setPage(nextPage); setPageSize(nextPageSize); }} /></nav> : null}
            </section>
            <AssetFormModal open={isAssetOpen} asset={editingAsset} onClose={() => setIsAssetOpen(false)} />
            <AssetDrawer asset={previewAsset} onClose={() => setPreviewAsset(null)} onCopy={copyAssetText} onDownload={downloadAsset} />
            <input ref={assetInputRef} type="file" accept="application/zip,.zip" className="hidden" onChange={(event) => void importAssetZip(event.target.files?.[0])} />
            <Modal title="删除素材" getContainer={getWorkspacePopupContainer} open={Boolean(deletingAsset)} onCancel={() => setDeletingAsset(null)} onOk={confirmDelete} okText="删除" okButtonProps={{ danger: true }} cancelText="取消">确定删除「{deletingAsset?.title}」吗？删除后会从我的素材中移除。</Modal>
        </>
    );
}

function AssetCard({ asset, onOpen, onEdit, onCopy, onDownload, onDelete }: { asset: Asset; onOpen: () => void; onEdit: () => void; onCopy: (asset: Asset) => void; onDownload: (asset: Asset) => void; onDelete: () => void }) {
    const cover = asset.coverUrl || (asset.kind === "image" ? asset.data.dataUrl : "");
    const summary = assetSummary(asset);
    return (
        <Card
            className="h-full overflow-hidden rounded-2xl"
            styles={{ body: { padding: 0 } }}
            cover={
                <button type="button" className="block w-full cursor-pointer text-left focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring" aria-label={`查看素材：${asset.title}`} onClick={onOpen}>
                    {cover ? (
                        <ControlledImage src={cover} thumbnail={640} alt={asset.title} className="aspect-[4/3] w-full object-cover" />
                    ) : asset.kind === "video" ? (
                        <ControlledImage src={asset.data.url} storageKey={asset.data.storageKey} thumbnail={640} alt={`${asset.title}首帧`} className="aspect-[4/3] w-full object-cover" />
                    ) : (
                        <div className="flex aspect-[4/3] items-center justify-center bg-muted p-5 text-center text-sm leading-6 text-muted-foreground"><p className="line-clamp-4">{asset.kind === "text" ? asset.data.content : "暂无封面"}</p></div>
                    )}
                </button>
            }
        >
            <button type="button" className="block w-full cursor-pointer text-left focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring" aria-label={`素材详情：${asset.title}`} onClick={onOpen}>
                <div className="p-4">
                    <div className="flex items-start justify-between gap-3">
                        <div className="min-w-0">
                            <h2 className="line-clamp-1 text-sm font-semibold text-foreground">{asset.title}</h2>
                            <Typography.Text type="secondary" className="mt-1 block text-xs">
                                {asset.source || "未标注来源"}
                            </Typography.Text>
                        </div>
                        <Tag className="m-0 shrink-0 text-[11px]">{assetKindLabel(asset.kind)}</Tag>
                    </div>
                    <Typography.Paragraph type="secondary" ellipsis={{ rows: 3 }} className="!mb-0 !mt-2 !text-xs !leading-5">
                        {summary}
                    </Typography.Paragraph>
                    <div className="mt-3 flex flex-wrap gap-1.5">
                        {(asset.tags || []).slice(0, 3).map((tag) => (
                            <Tag key={tag} className="m-0 text-[11px]">
                                {tag}
                            </Tag>
                        ))}
                        {!asset.tags?.length ? <Tag className="m-0 text-[11px]">无标签</Tag> : null}
                    </div>
                </div>
            </button>
            <div className="flex flex-wrap items-center gap-2 px-4 pb-4">
                <Button size="small" onClick={onOpen}>
                    查看
                </Button>
                <Button size="small" icon={<PencilLine className="size-3.5" />} onClick={onEdit}>
                    编辑
                </Button>
                {asset.kind === "text" ? (
                    <Button size="small" icon={<Copy className="size-3.5" />} onClick={() => void onCopy(asset)}>
                        复制
                    </Button>
                ) : null}
                {asset.kind === "image" || asset.kind === "video" || asset.kind === "audio" ? (
                    <Button size="small" icon={<Download className="size-3.5" />} onClick={() => onDownload(asset)}>
                        下载
                    </Button>
                ) : null}
                <Button size="small" danger icon={<Trash2 className="size-3.5" />} onClick={onDelete}>
                    删除
                </Button>
            </div>
        </Card>
    );
}

function AssetDrawer({ asset, onClose, onCopy, onDownload }: { asset: Asset | null; onClose: () => void; onCopy: (asset: Asset) => void; onDownload: (asset: Asset) => void }) {
    const { message } = App.useApp();
    const cover = asset ? asset.coverUrl || (asset.kind === "image" ? asset.data.dataUrl : "") : "";
    return (
        <Drawer title="素材详情" open={Boolean(asset)} size="large" getContainer={getWorkspacePopupContainer} closeIcon={<X className="size-4" aria-hidden />} closable={{ "aria-label": "关闭素材详情" }} drawerRender={(panel) => <FocusScope asChild loop onMountAutoFocus={(event) => event.preventDefault()} onUnmountAutoFocus={(event) => event.preventDefault()}>{panel}</FocusScope>} onClose={onClose}>
            {asset ? (
                <div className="space-y-5">
                    {cover ? (
                        <ControlledPreviewImage src={cover} thumbnail={1600} alt={asset.title} className="rounded-xl" preview={{ getContainer: getWorkspacePopupContainer }} />
                    ) : (
                        <div className="rounded-xl bg-muted p-5 text-sm leading-6 text-foreground">{asset.kind === "text" ? asset.data.content : "暂无封面"}</div>
                    )}
                    <div>
                        <h2 className="mb-3 break-words text-lg font-semibold">{asset.title}</h2>
                        <Space size={[4, 4]} wrap>
                            <Tag>{assetKindLabel(asset.kind)}</Tag>
                            {(asset.tags || []).map((tag) => (
                                <Tag key={tag}>{tag}</Tag>
                            ))}
                        </Space>
                    </div>
                    <div className="rounded-xl border border-border p-4">
                        <Typography.Text type="secondary" className="block text-xs">
                            内容
                        </Typography.Text>
                        {asset.kind === "text" ? (
                            <Typography.Paragraph className="mt-2 whitespace-pre-wrap break-words">{asset.data.content}</Typography.Paragraph>
                        ) : asset.kind === "video" ? (
                            <ControlledVideo src={asset.data.url} controls className="mt-2 aspect-video w-full rounded-lg bg-black" />
                        ) : asset.kind === "audio" ? (
                            <ControlledAudio src={asset.data.url} controls className="mt-2 w-full" />
                        ) : (
                            <Typography.Text className="mt-2 block">
                                {asset.data.width}x{asset.data.height} · {formatBytes(asset.data.bytes)} · {asset.data.mimeType}
                            </Typography.Text>
                        )}
                    </div>
                    {asset.note ? (
                        <div>
                            <Typography.Text type="secondary">备注</Typography.Text>
                            <Typography.Paragraph className="mt-1">{asset.note}</Typography.Paragraph>
                        </div>
                    ) : null}
                    <Space wrap>
                        {asset.kind === "text" ? (
                            <Button type="primary" icon={<Copy className="size-4" />} onClick={() => onCopy(asset)}>
                                复制文本
                            </Button>
                        ) : null}
                        {asset.kind === "image" || asset.kind === "video" || asset.kind === "audio" ? (
                            <Button type="primary" icon={<Download className="size-4" />} onClick={() => onDownload(asset)}>
                                {asset.kind === "video" ? "下载视频" : asset.kind === "audio" ? "下载音频" : "下载图片"}
                            </Button>
                        ) : null}
                        {asset.kind === "audio" && (asset.data.subtitleStorageKey || asset.data.subtitleUrl) ? <Button icon={<Download className="size-4" />} onClick={async () => {
                            try { saveAs(await downloadAudioSubtitle(asset.data.subtitleStorageKey, asset.data.subtitleUrl), `${asset.title || "audio"}-subtitles.json`); }
                            catch (error) { message.error(getErrorMessage(error, "字幕下载失败")); }
                        }}>下载字幕 JSON</Button> : null}
                    </Space>
                </div>
            ) : null}
        </Drawer>
    );
}

function assetSummary(asset: Asset) {
    if (asset.kind === "text") return asset.data.content;
    if (asset.kind === "audio") return `${formatBytes(asset.data.bytes || 0)} · ${asset.data.mimeType}`;
    return `${asset.data.width}x${asset.data.height} · ${formatBytes(asset.data.bytes)} · ${asset.data.mimeType}`;
}

function assetSearchText(asset: Asset) {
    return [asset.title, asset.source || "", asset.note || "", (asset.tags || []).join(" "), asset.kind === "text" ? asset.data.content : asset.data.mimeType].join(" ").toLowerCase();
}

function assetKindLabel(kind: AssetKind) {
    if (kind === "image") return "图片";
    if (kind === "video") return "视频";
    if (kind === "audio") return "音频";
    return "文本";
}
