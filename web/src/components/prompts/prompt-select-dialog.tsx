"use client";

import { getErrorMessage } from "@/lib/error-message";
import { Check, Search } from "lucide-react";
import { useState } from "react";
import type { UIEvent } from "react";
import { Button, Input, Modal, Spin } from "antd";
import { FocusScope } from "@radix-ui/react-focus-scope";

import { ALL_PROMPTS_OPTION } from "@/services/api/prompts";
import { WorkspaceLoadingState, WorkspaceState } from "@/components/layout/workspace-state";
import { ApiRequestError } from "@/services/api/request";
import { PromptCard } from "./prompt-card";
import { usePromptList } from "./use-prompt-list";

export function PromptSelectDialog({ open, onOpenChange, onSelect }: { open: boolean; onOpenChange: (open: boolean) => void; onSelect: (prompt: string) => void }) {
    const [keyword, setKeyword] = useState("");
    const [selectedTags, setSelectedTags] = useState<string[]>([]);
    const [selectedCategory, setSelectedCategory] = useState(ALL_PROMPTS_OPTION);
    const { query, items, tags: promptTags, categories: promptCategories } = usePromptList({ keyword, tags: selectedTags, category: selectedCategory, enabled: open });
    const denied = query.error instanceof ApiRequestError && query.error.status === 403;
    const hasFilters = Boolean(keyword || selectedTags.length || selectedCategory !== ALL_PROMPTS_OPTION);
    const clearFilters = () => { setKeyword(""); setSelectedTags([]); setSelectedCategory(ALL_PROMPTS_OPTION); };
    const toggleTag = (tag: string) => {
        if (tag === ALL_PROMPTS_OPTION) return setSelectedTags([]);
        setSelectedTags((items) => (items.includes(tag) ? items.filter((item) => item !== tag) : [...items, tag]));
    };
    const selectPrompt = (prompt: string) => {
        onSelect(prompt);
        onOpenChange(false);
    };


    const handleListScroll = (event: UIEvent<HTMLDivElement>) => {
        const target = event.currentTarget;
        if (query.hasNextPage && !query.isFetchingNextPage && !query.isFetchNextPageError && target.scrollTop + target.clientHeight >= target.scrollHeight - 160) void query.fetchNextPage();
    };

    return (
        <Modal title="提示词库" open={open} onCancel={() => onOpenChange(false)} footer={null} width={1040} centered modalRender={(panel) => <FocusScope asChild loop onMountAutoFocus={(event) => event.preventDefault()} onUnmountAutoFocus={(event) => event.preventDefault()}>{panel}</FocusScope>}>
            <div className="flex h-[min(720px,75dvh)] min-h-0 flex-col" data-canvas-no-zoom onWheelCapture={(event) => event.stopPropagation()}>
                <Input aria-label="搜索可用提示词" className="shrink-0" prefix={<Search className="size-4 text-muted-foreground" aria-hidden />} value={keyword} onChange={(event) => setKeyword(event.target.value)} placeholder="按标题查询" />
                <section aria-label="提示词筛选" className="mt-4 grid max-h-44 shrink-0 gap-3 overflow-y-auto">
                    <div role="group" aria-label="分类" className="grid gap-2 sm:grid-cols-[40px_minmax(0,1fr)]">
                        <span className="py-1.5 text-[13px] text-muted-foreground">分类</span>
                        <div className="flex flex-wrap gap-1">{promptCategories.map((category) => <button key={category} type="button" className="workspace-filter-button" aria-pressed={selectedCategory === category} onClick={() => setSelectedCategory(category)}>{category}</button>)}</div>
                    </div>
                    <div role="group" aria-label="标签" className="grid gap-2 sm:grid-cols-[40px_minmax(0,1fr)]">
                        <span className="py-1.5 text-[13px] text-muted-foreground">标签</span>
                        <div className="flex flex-wrap gap-1">{Array.from(new Set([...promptTags, ...selectedTags])).map((tag) => <button key={tag} type="button" className="workspace-filter-button" aria-pressed={tag === ALL_PROMPTS_OPTION ? selectedTags.length === 0 : selectedTags.includes(tag)} onClick={() => toggleTag(tag)}>{tag}</button>)}</div>
                    </div>
                </section>
                <div className="thin-scrollbar mt-5 min-h-0 flex-1 overflow-y-auto pr-1" data-canvas-no-zoom onScroll={handleListScroll} onWheelCapture={(event) => event.stopPropagation()}>
                    {query.isPending ? <WorkspaceLoadingState label="正在加载提示词" /> : query.isError && !items.length ? <WorkspaceState variant="error" title={denied ? "暂无访问权限" : "提示词加载失败"} description={getErrorMessage(query.error, "无法获取提示词，请稍后重试。")} action={denied ? undefined : <Button onClick={() => void query.refetch()}>重新加载</Button>} /> : <>
                        {query.isError ? <div role="alert" className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border p-3 text-sm"><span>{denied ? "当前账号暂无访问权限。" : "加载失败，已加载的提示词仍然保留。"}</span>{!denied ? <Button size="small" onClick={() => void (query.isFetchNextPageError ? query.fetchNextPage() : query.refetch())}>重新加载</Button> : null}</div> : null}
                        <div className="workspace-collection-grid">{items.map((item) => <PromptCard key={item.id} item={item} onOpen={() => selectPrompt(item.prompt)} onCopy={() => selectPrompt(item.prompt)} actionLabel="使用此提示词" actionIcon={<Check className="size-3.5" aria-hidden />} actionType="primary" />)}</div>
                        {!items.length ? <WorkspaceState variant={hasFilters ? "no-results" : "empty"} title={hasFilters ? "没有匹配的提示词" : "还没有提示词"} description={hasFilters ? "清除筛选或试试其他关键词。" : "发布后的提示词会显示在这里。"} action={hasFilters ? <Button onClick={clearFilters}>清除筛选</Button> : undefined} /> : null}
                        {query.isFetchingNextPage ? <div className="py-4 text-center"><Spin size="small" /></div> : query.hasNextPage && !query.isError ? <div className="pt-4 text-center"><Button type="text" onClick={() => void query.fetchNextPage()}>加载更多</Button></div> : null}
                    </>}
                </div>
            </div>
        </Modal>
    );
}
