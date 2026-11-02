"use client";

import { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Button, Input, Pagination } from "antd";
import { ArrowUpRight, Copy, Film, ImageIcon, Layers, Search } from "lucide-react";
import { ControlledImage, ControlledVideo } from "@/components/controlled-media";
import { WorkspaceLoadingState, WorkspaceState } from "@/components/layout/workspace-state";
import { getErrorMessage } from "@/lib/error-message";
import { listShowcase, showcaseCloneLabel } from "@/services/api/showcase";
import type { ShowcaseType, ShowcaseWork } from "@/services/api/showcase";
import { useUserStore } from "@/stores/use-user-store";
import { useShowcaseActions } from "../use-showcase-actions";
import styles from "../showcase.module.css";

export const showcaseTypeLabels: Record<ShowcaseType, string> = { canvas: "画布", image: "图片", video: "短视频" };
const typeOptions = [{ value: "", label: "全部作品" }, { value: "canvas", label: "画布" }, { value: "image", label: "图片" }, { value: "video", label: "短视频" }] as const;

export function ShowcaseGallery({ preview = false }: { preview?: boolean }) {
    const [type, setType] = useState<ShowcaseType | "">("");
    const [search, setSearch] = useState("");
    const [keyword, setKeyword] = useState("");
    const [page, setPage] = useState(1);
    const user = useUserStore((state) => state.user);
    const token = useUserStore((state) => state.token);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const { clone, unpublish, busyId } = useShowcaseActions();
    const pageSize = preview ? 4 : 12;
    const query = useQuery({
        queryKey: ["showcase", user?.id, sessionVersion, type, keyword, page, pageSize],
        queryFn: () => listShowcase({ type, keyword, page, pageSize }, user ? token : undefined),
        retry: false,
    });
    const items = query.data?.items || [];
    const total = query.data?.total || 0;
    const filtered = Boolean(type || keyword);

    return <div className={styles.gallery}>
        {!preview ? <section className={styles.filters} aria-label="作品筛选">
            <div role="group" aria-label="作品类型" className={styles.tabs}>
                {typeOptions.map((option) => <button key={option.value} type="button" aria-pressed={type === option.value} onClick={() => { setType(option.value); setPage(1); }}>{option.label}</button>)}
            </div>
            <form role="search" className={styles.search} onSubmit={(event) => { event.preventDefault(); setKeyword(search.trim()); setPage(1); }}>
                <Input aria-label="搜索作品" placeholder="搜索作品或作者" value={search} allowClear prefix={<Search className="size-4" aria-hidden />} onChange={(event) => { setSearch(event.target.value); if (!event.target.value) { setKeyword(""); setPage(1); } }} />
                <Button htmlType="submit">搜索</Button>
            </form>
        </section> : null}
        {query.isPending ? <WorkspaceLoadingState label="正在加载作品" /> : query.isError ? <WorkspaceState variant="error" title="作品加载失败" description={getErrorMessage(query.error, "暂时无法读取公开作品，请稍后重试。")} action={<Button onClick={() => void query.refetch()} loading={query.isFetching}>重新加载</Button>} /> : items.length ? <>
            <div className={styles.grid} aria-label={preview ? "最新公开作品" : "公开作品列表"} aria-busy={query.isFetching}>
                {items.map((work) => <article key={work.id} className={styles.card}>
                    <Link href={`/showcase?id=${encodeURIComponent(work.id)}`} className={styles.cover} aria-label={`查看「${work.title}」只读画布`}>
                        <ShowcaseCover work={work} />
                        <span className={styles.coverType}>{work.type === "canvas" ? <Layers size={13} aria-hidden /> : work.type === "image" ? <ImageIcon size={13} aria-hidden /> : <Film size={13} aria-hidden />}{showcaseTypeLabels[work.type]}</span>
                        <span className={styles.coverOpen}><ArrowUpRight size={17} aria-hidden /></span>
                    </Link>
                    <div className={styles.cardBody}>
                        <h3><Link href={`/showcase?id=${encodeURIComponent(work.id)}`}>{work.title}</Link></h3>
                        <p className={styles.author}>{work.authorName || "创作者"}</p>
                        <div className={styles.cardActions}>
                            <Link href={`/showcase?id=${encodeURIComponent(work.id)}`} className={styles.viewLink}>查看 <ArrowUpRight size={14} aria-hidden /></Link>
                            {!preview ? <div className="flex items-center gap-1">
                                {user && (user.id === work.ownerUserId || user.role === "admin") ? <Button type="text" size="small" danger onClick={() => unpublish(work)}>下架</Button> : null}
                                <Button size="small" icon={<Copy size={13} aria-hidden />} loading={busyId === work.id} disabled={Boolean(busyId && busyId !== work.id)} onClick={() => void clone(work)}>{showcaseCloneLabel(work, user?.id)}</Button>
                            </div> : null}
                        </div>
                    </div>
                </article>)}
            </div>
        </> : <WorkspaceState variant={filtered || page > 1 ? "no-results" : "empty"} title={page > 1 ? "这一页已经没有作品" : filtered ? "没有找到匹配的作品" : "第一件作品，等你来发布"} description={filtered || page > 1 ? "换一个关键词或作品类型，或返回第一页浏览公开作品。" : "这里展示创作者主动发布的公开快照，画布、图片与短视频都可以成为灵感的起点。"} action={page > 1 ? <Button onClick={() => setPage(1)}>返回第一页</Button> : filtered ? <Button onClick={() => { setType(""); setSearch(""); setKeyword(""); setPage(1); }}>清除筛选</Button> : preview ? <Link href="/showcase" className={styles.viewLink}>前往作品演示 <ArrowUpRight size={14} aria-hidden /></Link> : undefined} />}
        {!preview && !query.isPending && !query.isError && total > 0 ? <footer className={styles.pagination}><span aria-live="polite">共 {total} 件作品{query.isFetching ? " · 正在更新" : ""}</span><Pagination current={page} pageSize={pageSize} total={total} showSizeChanger={false} onChange={setPage} /></footer> : null}
    </div>;
}

function ShowcaseCover({ work }: { work: ShowcaseWork }) {
    if (work.coverUrl || (work.type === "image" && work.mediaUrl)) return <ControlledImage src={work.coverUrl || work.mediaUrl} alt={work.title} loading="lazy" className={styles.coverMedia} />;
    if (work.type === "video" && work.mediaUrl) return <ControlledVideo src={work.mediaUrl} muted playsInline preload="metadata" className={styles.coverMedia} />;
    return <span className={styles.canvasCover}><Layers size={38} strokeWidth={1.25} aria-hidden /><span>无限画布 · 公开快照</span></span>;
}
