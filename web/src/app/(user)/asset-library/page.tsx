"use client";
import { ControlledImage, ControlledPreviewImage } from "@/components/controlled-media";

import { getErrorMessage } from "@/lib/error-message";
import { ArrowUpRight, Copy, FolderPlus, Search, X } from "lucide-react";
import { useState } from "react";
import { useUserStore } from "@/stores/use-user-store";
import { useQuery } from "@tanstack/react-query";
import { App, Button, Drawer, Input, Pagination } from "antd";
import { FocusScope } from "@radix-ui/react-focus-scope";
import { useCopyText } from "@/hooks/use-copy-text";
import { getWorkspacePopupContainer, PageHeader } from "@/components/layout/workspace-page";
import { WorkspaceLoadingState, WorkspaceState } from "@/components/layout/workspace-state";
import { ApiRequestError } from "@/services/api/request";
import { useAssetStore } from "@/stores/use-asset-store";
import { fetchAssetLibrary } from "@/services/api/assets";
import type { AssetLibraryItem } from "@/services/api/assets";

const PAGE_SIZE = 12;
const typeOptions = [{ label: "全部", value: "" }, { label: "文本", value: "text" }, { label: "图片", value: "image" }, { label: "视频", value: "video" }, { label: "音频", value: "audio" }];

export default function AssetLibraryPage() {
    const userId = useUserStore((state) => state.user?.id);
    const token = useUserStore((state) => state.token);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const authenticated = Boolean(token && userId);
    const { message } = App.useApp();
    const copyText = useCopyText();
    const [keyword, setKeyword] = useState("");
    const [selectedType, setSelectedType] = useState("");
    const [selectedTags, setSelectedTags] = useState<string[]>([]);
    const [page, setPage] = useState(1);
    const [selectedAsset, setSelectedAsset] = useState<AssetLibraryItem | null>(null);
    const addAsset = useAssetStore((state) => state.addAsset);

    const query = useQuery({
        queryKey: ["asset-library", userId, sessionVersion, keyword, selectedType, selectedTags, page],
        queryFn: () => fetchAssetLibrary({ keyword, type: selectedType, tag: selectedTags, page, pageSize: PAGE_SIZE }),
        retry: false,
        enabled: authenticated,
    });

    const items = query.data?.items || [];
    const availableTags = query.data?.tags || [];
    const total = query.data?.total || 0;
    const hasFilters = Boolean(keyword || selectedType || selectedTags.length);
    const denied = query.error instanceof ApiRequestError && query.error.status === 403;
    const visibleTags = Array.from(new Set([...selectedTags, ...availableTags]));
    const resetFilters = () => {
        setKeyword("");
        setSelectedType("");
        setSelectedTags([]);
        setPage(1);
    };

    const toggleTag = (tag: string) => {
        setSelectedTags((items) => (items.includes(tag) ? items.filter((item) => item !== tag) : [...items, tag]));
    };

    const saveToMyAssets = async (asset: AssetLibraryItem) => {
        try {
            const imageUrl = asset.url || asset.coverUrl;
            if (asset.type === "image") {
                await addAsset({
                    kind: "image",
                    title: asset.title,
                    coverUrl: asset.coverUrl,
                    tags: asset.tags,
                    source: asset.category,
                    note: asset.description,
                    data: { dataUrl: imageUrl, width: 0, height: 0, bytes: 0, mimeType: "image/*" },
                    metadata: { source: "asset-library", assetId: asset.id },
                });
            } else if (asset.type === "video") {
                await addAsset({
                    kind: "video",
                    title: asset.title,
                    coverUrl: asset.coverUrl,
                    tags: asset.tags,
                    source: asset.category,
                    note: asset.description,
                    data: { url: asset.url, width: 0, height: 0, bytes: 0, mimeType: "video/mp4" },
                    metadata: { source: "asset-library", assetId: asset.id },
                });
            } else if (asset.type === "audio") {
                await addAsset({
                    kind: "audio",
                    title: asset.title,
                    coverUrl: asset.coverUrl,
                    tags: asset.tags,
                    source: asset.category,
                    note: asset.description,
                    data: { url: asset.url, mimeType: "audio/mpeg" },
                    metadata: { source: "asset-library", assetId: asset.id },
                });
            } else {
                await addAsset({
                    kind: "text",
                    title: asset.title,
                    coverUrl: asset.coverUrl,
                    tags: asset.tags,
                    source: asset.category,
                    note: asset.description,
                    data: { content: asset.content },
                    metadata: { source: "asset-library", assetId: asset.id },
                });
            }
            message.success("已加入我的素材");
        } catch {
            message.error("加入失败");
        }
    };

    return (
        <>
            <PageHeader title="素材库" meta={query.data ? `共 ${total} 项${query.isFetching ? " · 正在更新" : ""}` : undefined} />

            <section aria-label="素材搜索与筛选" className="space-y-4 border-b border-[var(--workspace-border)] pb-5">
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <Input id="asset-library-search" aria-label="搜索素材" className="w-full sm:max-w-80" prefix={<Search className="size-4 text-[var(--workspace-muted)]" aria-hidden />} allowClear value={keyword} placeholder="按标题搜索素材" onChange={(event) => { setPage(1); setKeyword(event.target.value); }} />
                    {hasFilters ? <Button type="text" onClick={resetFilters}>清除筛选</Button> : null}
                </div>
                <div role="group" aria-label="素材类型" className="flex items-start gap-3">
                    <span className="shrink-0 py-1.5 text-[13px] text-[var(--workspace-muted)]">类型</span>
                    <div className="flex min-w-0 flex-wrap gap-1">
                        {typeOptions.map((item) => <button key={item.value} type="button" aria-pressed={selectedType === item.value} className="workspace-filter-button" onClick={() => { setPage(1); setSelectedType(item.value); }}>{item.label}</button>)}
                    </div>
                </div>
                {visibleTags.length ? (
                    <div role="group" aria-label="素材标签" className="flex items-start gap-3">
                        <span className="shrink-0 py-1.5 text-[13px] text-[var(--workspace-muted)]">标签</span>
                        <div className="flex min-w-0 flex-wrap gap-1">
                            <button type="button" aria-pressed={selectedTags.length === 0} className="workspace-filter-button" onClick={() => { setPage(1); setSelectedTags([]); }}>全部</button>
                            {visibleTags.map((tag) => <button key={tag} type="button" aria-pressed={selectedTags.includes(tag)} className="workspace-filter-button" onClick={() => { setPage(1); toggleTag(tag); }}>{tag}</button>)}
                        </div>
                    </div>
                ) : null}
            </section>

            {authenticated && query.isPending ? <WorkspaceLoadingState /> : query.isError && !query.data ? (
                <WorkspaceState variant="error" title={denied ? "暂无访问权限" : "素材加载失败"} description={denied ? "当前账号不能读取素材库，请联系管理员。" : getErrorMessage(query.error, "无法获取素材，请稍后重试。")} action={denied ? undefined : <Button onClick={() => void query.refetch()} loading={query.isFetching}>重新加载</Button>} />
            ) : (
                <section aria-label="素材列表" aria-busy={query.isFetching} className="space-y-5">
                    {query.isError ? <div role="alert" className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--workspace-border)] p-4 text-sm"><p>{denied ? "当前账号暂无访问权限。" : "更新失败，当前显示上次加载的素材。"}</p>{!denied ? <Button size="small" onClick={() => void query.refetch()} loading={query.isFetching}>重新加载</Button> : null}</div> : null}
                    {items.length ? (
                        <div className="workspace-collection-grid">
                            {items.map((asset) => <LibraryCard key={asset.id} asset={asset} onOpen={() => setSelectedAsset(asset)} onAdd={() => void saveToMyAssets(asset)} />)}
                        </div>
                    ) : (
                        <WorkspaceState variant={hasFilters ? "no-results" : "empty"} title={hasFilters ? "没有匹配的素材" : "素材库还没有内容"} description={hasFilters ? "试试其他关键词，或清除筛选查看全部素材。" : "团队发布素材后会显示在这里，你可以查看详情并加入我的素材。"} action={hasFilters ? <Button onClick={resetFilters}>清除筛选</Button> : undefined} />
                    )}
                    {total > 0 ? <nav aria-label="素材分页" className="flex justify-center border-t border-[var(--workspace-border)] pt-5"><Pagination current={page} pageSize={PAGE_SIZE} total={total} showSizeChanger={false} onChange={(nextPage) => setPage(nextPage)} /></nav> : null}
                </section>
            )}

            <Drawer
                title="素材详情" open={Boolean(selectedAsset)} size="large" getContainer={getWorkspacePopupContainer}
                closeIcon={<X className="size-4" aria-hidden />} closable={{ "aria-label": "关闭素材详情" }} onClose={() => setSelectedAsset(null)}
                // Drawer owns autofocus/restoration; FocusScope also wraps Tab at browser-chrome boundaries.
                drawerRender={(panel) => <FocusScope asChild loop onMountAutoFocus={(event) => event.preventDefault()} onUnmountAutoFocus={(event) => event.preventDefault()}>{panel}</FocusScope>}
            >
                {selectedAsset ? (
                    <div className="space-y-5">
                        {selectedAsset.coverUrl ? <ControlledPreviewImage src={selectedAsset.coverUrl} thumbnail={1600} alt={selectedAsset.title} className="rounded-xl" preview={{ getContainer: getWorkspacePopupContainer }} /> : <div className="rounded-xl bg-[var(--workspace-surface-muted)] p-5 text-sm leading-6">{selectedAsset.content || "暂无封面"}</div>}
                        <div className="space-y-3">
                            <h2 className="break-words text-lg font-semibold">{selectedAsset.title}</h2>
                            <div className="flex flex-wrap gap-2 text-[13px] text-[var(--workspace-muted)]"><span>{assetTypeLabel(selectedAsset.type)}</span>{selectedAsset.tags.map((tag) => <span key={tag} className="rounded-md bg-[var(--workspace-surface-muted)] px-2 py-0.5">{tag}</span>)}</div>
                        </div>
                        <section className="space-y-2 rounded-xl border border-[var(--workspace-border)] p-4">
                            <h3 className="text-[13px] text-[var(--workspace-muted)]">内容</h3>
                            <p className="whitespace-pre-wrap break-words text-sm leading-6">{selectedAsset.type === "text" ? selectedAsset.content : selectedAsset.url || "未提供链接"}</p>
                        </section>
                        {selectedAsset.description ? <p className="break-words text-sm leading-6 text-[var(--workspace-muted)]">{selectedAsset.description}</p> : null}
                        <div className="flex flex-wrap gap-2">
                            <Button type="primary" icon={<Copy className="size-4" aria-hidden />} onClick={() => copyText(selectedAsset.type === "text" ? selectedAsset.content : selectedAsset.url)}>{selectedAsset.type === "text" ? "复制文本" : "复制链接"}</Button>
                            <Button icon={<FolderPlus className="size-4" aria-hidden />} onClick={() => void saveToMyAssets(selectedAsset)}>加入我的素材</Button>
                        </div>
                    </div>
                ) : null}
            </Drawer>
        </>
    );
}

function LibraryCard({ asset, onOpen, onAdd }: { asset: AssetLibraryItem; onOpen: () => void; onAdd: () => void }) {
    return (
        <article className="flex min-w-0 flex-col overflow-hidden rounded-2xl border border-[var(--workspace-border)] bg-[var(--workspace-surface)]">
            <button type="button" aria-label={`查看素材：${asset.title}`} className="group flex flex-1 cursor-pointer flex-col text-left focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-[var(--workspace-ring)]" onClick={onOpen}>
                {asset.coverUrl ? <ControlledImage src={asset.coverUrl} thumbnail={640} alt={asset.title} className="aspect-[4/3] w-full object-cover" /> : <div className="flex aspect-[4/3] w-full items-center justify-center bg-[var(--workspace-surface-muted)] p-6 text-center text-sm leading-6 text-[var(--workspace-muted)]"><p className="line-clamp-4">{asset.content || "暂无封面"}</p></div>}
                <div className="w-full space-y-3 p-4">
                    <div className="flex items-start justify-between gap-3">
                        <h2 className="line-clamp-1 min-w-0 text-sm font-semibold group-hover:underline group-hover:underline-offset-4">{asset.title}</h2>
                        <span className="shrink-0 rounded-md bg-[var(--workspace-surface-muted)] px-2 py-0.5 text-xs text-[var(--workspace-muted)]">{assetTypeLabel(asset.type)}</span>
                    </div>
                    <p className="line-clamp-2 min-h-10 break-words text-[13px] leading-5 text-[var(--workspace-muted)]">{asset.type === "text" ? asset.content : asset.description || asset.category || "查看素材详情"}</p>
                    <div className="flex flex-wrap gap-2 text-xs text-[var(--workspace-muted)]">{asset.tags.slice(0, 3).map((tag) => <span key={tag}>#{tag}</span>)}{!asset.tags.length ? <span>无标签</span> : null}</div>
                </div>
            </button>
            <div className="flex flex-wrap items-center justify-between gap-2 px-4 pb-4">
                <span className="inline-flex items-center gap-1 text-xs text-[var(--workspace-muted)]" aria-hidden>查看详情 <ArrowUpRight className="size-3.5" /></span>
                <Button size="small" icon={<FolderPlus className="size-3.5" aria-hidden />} onClick={onAdd}>加入我的素材</Button>
            </div>
        </article>
    );
}

function assetTypeLabel(type: AssetLibraryItem["type"]) {
    if (type === "image") return "图片";
    if (type === "video") return "视频";
    if (type === "audio") return "音频";
    return "文本";
}
