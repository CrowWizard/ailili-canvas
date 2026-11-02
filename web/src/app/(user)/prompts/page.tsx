"use client";

import { getErrorMessage } from "@/lib/error-message";
import { FolderPlus, Search, SlidersHorizontal } from "lucide-react";
import { useState } from "react";
import { useUserStore } from "@/stores/use-user-store";
import type { UIEvent } from "react";
import { App, Button, Input, Popover } from "antd";

import { PromptCard } from "@/components/prompts/prompt-card";
import { PromptDetailDialog } from "@/components/prompts/prompt-detail-dialog";
import { usePromptList } from "@/components/prompts/use-prompt-list";
import { useCopyText } from "@/hooks/use-copy-text";
import { PageHeader } from "@/components/layout/workspace-page";
import { WorkspaceLoadingState, WorkspaceState } from "@/components/layout/workspace-state";
import { ApiRequestError } from "@/services/api/request";
import { useAssetStore } from "@/stores/use-asset-store";
import { ALL_PROMPTS_OPTION, type Prompt } from "@/services/api/prompts";

export default function PromptsPage() {
    const authenticated = useUserStore((state) => Boolean(state.token && state.user?.id));
    const { message } = App.useApp();
    const [titleInput, setTitleInput] = useState("");
    const [titleKeyword, setTitleKeyword] = useState("");
    const [selectedTags, setSelectedTags] = useState<string[]>([]);
    const [selectedCategory, setSelectedCategory] = useState(ALL_PROMPTS_OPTION);
    const [selectedPrompt, setSelectedPrompt] = useState<Prompt | null>(null);
    const addAsset = useAssetStore((state) => state.addAsset);
    const copyText = useCopyText();
    const { query, items: promptItems, tags: promptTags, categories: promptCategoryOptions, total: totalPrompts } = usePromptList({ keyword: titleKeyword, tags: selectedTags, category: selectedCategory });
    const hasFilters = Boolean(titleKeyword || selectedTags.length || selectedCategory !== ALL_PROMPTS_OPTION);
    const activeFilterCount = selectedTags.length + (selectedCategory === ALL_PROMPTS_OPTION ? 0 : 1);
    const categoryOptions = Array.from(new Set([...promptCategoryOptions, selectedCategory]));
    const categoryButton = (category: string) => <button key={category} type="button" className="workspace-filter-button" aria-pressed={selectedCategory === category} onClick={() => setSelectedCategory(category)}>{category}</button>;
    const denied = query.error instanceof ApiRequestError && query.error.status === 403;
    const resetFilters = () => {
        setTitleInput("");
        setTitleKeyword("");
        setSelectedTags([]);
        setSelectedCategory(ALL_PROMPTS_OPTION);
    };


    const toggleTag = (tag: string) => {
        if (tag === ALL_PROMPTS_OPTION) return setSelectedTags([]);
        setSelectedTags((items) => (items.includes(tag) ? items.filter((item) => item !== tag) : [...items, tag]));
    };

    const savePromptAsset = async (item: Prompt) => {
        try {
            await addAsset({ kind: "text", title: item.title, coverUrl: item.coverUrl, tags: item.tags, source: item.category, data: { content: item.prompt }, metadata: { source: "prompt-library", promptId: item.id, githubUrl: item.githubUrl } });
            message.success("已加入我的素材");
        } catch (error) { message.error(getErrorMessage(error, "加入素材失败")); }
    };

    const searchByTitleInput = () => {
        setTitleKeyword(titleInput);
    };

    const handleListScroll = (event: UIEvent<HTMLElement>) => {
        const target = event.currentTarget;
        if (query.hasNextPage && !query.isFetchingNextPage && !query.isFetchNextPageError && target.scrollTop + target.clientHeight >= target.scrollHeight - 160) {
            void query.fetchNextPage();
        }
    };

    return (
        <main className="h-full min-h-0 overflow-y-auto" onScroll={handleListScroll}>
            <div className="w-full space-y-4 px-5 pb-10 min-[721px]:px-10">
                <PageHeader title="提示词中心" meta={query.data ? `共 ${totalPrompts} 条` : undefined} actions={<Input.Search aria-label="搜索提示词标题" style={{ width: 224, maxWidth: "100%" }} prefix={<Search className="size-4 text-muted-foreground" aria-hidden />} value={titleInput} placeholder="按标题查询" onChange={(event) => setTitleInput(event.target.value)} onSearch={searchByTitleInput} />} />
                <section aria-label="提示词筛选" className="flex items-center gap-3 border-b border-border pb-3">
                    {/* Chips that wrap are clipped and live in the 筛选 popover; keyboard focus expands the row so they stay reachable. */}
                    <div role="group" aria-label="提示词分类" className="flex h-8 min-w-0 flex-1 flex-wrap gap-1 overflow-hidden has-[:focus-visible]:h-auto has-[:focus-visible]:overflow-visible">{Array.from(new Set([ALL_PROMPTS_OPTION, selectedCategory, ...categoryOptions])).map(categoryButton)}</div>
                    {hasFilters ? <Button type="text" className="shrink-0" onClick={resetFilters}>清除筛选</Button> : null}
                    <Popover trigger="click" placement="bottomRight" arrow={false} content={<div className="max-h-[60dvh] w-[min(560px,calc(100vw-48px))] space-y-4 overflow-y-auto">
                        <div role="group" aria-label="全部提示词分类" className="space-y-2"><p className="text-[13px] text-muted-foreground">分类</p><div className="flex flex-wrap gap-1">{categoryOptions.map(categoryButton)}</div></div>
                        <div role="group" aria-label="提示词标签" className="space-y-2"><p className="text-[13px] text-muted-foreground">标签</p><div className="flex flex-wrap gap-1">{Array.from(new Set([...promptTags, ...selectedTags])).map((tag) => <button key={tag} type="button" className="workspace-filter-button" aria-pressed={tag === ALL_PROMPTS_OPTION ? selectedTags.length === 0 : selectedTags.includes(tag)} onClick={() => toggleTag(tag)}>{tag}</button>)}</div></div>
                    </div>}>
                        <Button className="shrink-0" icon={<SlidersHorizontal className="size-4" aria-hidden />}>筛选{activeFilterCount ? ` ${activeFilterCount}` : ""}</Button>
                    </Popover>
                </section>
                {authenticated && query.isPending ? <WorkspaceLoadingState label="正在加载提示词" /> : query.isError && !promptItems.length ? <WorkspaceState variant="error" title={denied ? "暂无访问权限" : "提示词加载失败"} description={denied ? "当前账号无法读取提示词，请联系管理员。" : getErrorMessage(query.error, "请稍后重新加载。")} action={denied ? undefined : <Button onClick={() => void query.refetch()}>重新加载</Button>} /> : <section aria-label="提示词列表" aria-busy={query.isFetching} className="space-y-5">
                    {query.isError ? <div role="alert" className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border p-4 text-sm"><p>{denied ? "当前账号暂无访问权限。" : query.isFetchNextPageError ? "加载更多失败，已加载的提示词仍然保留。" : "更新失败，当前显示上次加载的提示词。"}</p>{!denied ? <Button size="small" onClick={() => void (query.isFetchNextPageError ? query.fetchNextPage() : query.refetch())} loading={query.isFetching}>重新加载</Button> : null}</div> : null}
                    {promptItems.length ? <div className="workspace-collection-grid">{promptItems.map((item) => <PromptCard key={item.id} item={item} onOpen={() => setSelectedPrompt(item)} onCopy={() => copyText(item.prompt, "提示词已复制")} extraAction={<Button size="small" icon={<FolderPlus className="size-3.5" aria-hidden />} onClick={() => savePromptAsset(item)}>加入我的素材</Button>} />)}</div> : <WorkspaceState variant={hasFilters ? "no-results" : "empty"} title={hasFilters ? "没有匹配的提示词" : "还没有提示词"} description={hasFilters ? "调整关键词、分类或标签，再试一次。" : "发布的提示词会显示在这里。"} action={hasFilters ? <Button onClick={resetFilters}>清除筛选</Button> : undefined} />}
                    <div className="flex justify-center py-2 text-[13px] text-muted-foreground" aria-live="polite">{query.isFetchingNextPage ? "正在加载更多…" : query.hasNextPage && !query.isError ? <Button type="text" onClick={() => void query.fetchNextPage()}>加载更多</Button> : promptItems.length && !query.isError ? "已经到底了" : null}</div>
                </section>}
            </div>
            <PromptDetailDialog prompt={selectedPrompt} onClose={() => setSelectedPrompt(null)} onCopy={(prompt) => copyText(prompt, "提示词已复制")} onSaveAsset={savePromptAsset} />
        </main>
    );
}
