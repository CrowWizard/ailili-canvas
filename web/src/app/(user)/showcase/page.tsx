"use client";

import { Suspense, useState } from "react";
import dynamic from "next/dynamic";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Button } from "antd";
import { ArrowLeft, ArrowUpRight, Copy, Eye, Maximize2, Minimize2, Plus, ShieldCheck } from "lucide-react";
import { WorkspaceLoadingState, WorkspaceState } from "@/components/layout/workspace-state";
import { getErrorMessage } from "@/lib/error-message";
import { getShowcase } from "@/services/api/showcase";
import { useUserStore } from "@/stores/use-user-store";
import { ShowcaseGallery, showcaseTypeLabels } from "./components/ShowcaseGallery";
import { PublishShowcaseDialog } from "./components/PublishShowcaseDialog";
import { useShowcaseActions } from "./use-showcase-actions";
import styles from "./showcase.module.css";

// The interactive spatial viewer is browser-only and deliberately excluded from the gallery bundle.
const ReadOnlyCanvas = dynamic(() => import("@/app/(user)/canvas/components/read-only-canvas").then((module) => module.ReadOnlyCanvas), {
    ssr: false,
    loading: () => <div className={styles.viewerLoading} role="status">正在加载只读画布…</div>,
});

export default function ShowcasePage() {
    return <Suspense fallback={<div className={styles.page}><WorkspaceLoadingState label="正在加载作品演示" /></div>}><ShowcaseContent /></Suspense>;
}

function ShowcaseContent() {
    const searchParams = useSearchParams();
    const id = searchParams.get("id") || "";
    const expanded = Boolean(id) && searchParams.get("expanded") === "1";
    const router = useRouter();
    const queryClient = useQueryClient();
    const user = useUserStore((state) => state.user);
    const [publishOpen, setPublishOpen] = useState(false);
    const { clone, unpublish, busyId } = useShowcaseActions();
    const detail = useQuery({ queryKey: ["showcase-detail", id], queryFn: () => getShowcase(id), enabled: Boolean(id), retry: false });
    const work = detail.data;
    const canUnpublish = Boolean(work && user && (user.id === work.ownerUserId || user.role === "admin"));

    const openPublish = () => {
        const account = useUserStore.getState();
        if (!account.token || !account.user?.id) { account.requestLogin(); return; }
        setPublishOpen(true);
    };

    return <main className={styles.page} data-expanded={expanded && Boolean(work)}>
        <div className={styles.pageContent}>
            {id ? <>
                <Link href="/showcase" className={styles.backLink}><ArrowLeft size={15} aria-hidden /> 返回作品演示</Link>
                {detail.isPending ? <WorkspaceLoadingState label="正在加载作品详情" /> : detail.isError || !work ? <WorkspaceState variant="error" title="暂时无法查看这件作品" description={getErrorMessage(detail.error, "作品可能已下架，或暂时无法读取。")} action={<Button onClick={() => void detail.refetch()} loading={detail.isFetching}>重新加载</Button>} /> : <>
                    <header className={styles.detailHeader}>
                        <div><div className={styles.eyebrow}><Eye size={14} aria-hidden /> 只读作品 · {showcaseTypeLabels[work.type]}</div><h1>{work.title}</h1><p className={styles.author}>{work.authorName || "创作者"} · 发布于 {new Date(work.createdAt).toLocaleDateString("zh-CN")}</p></div>
                        <div className={styles.detailActions}>
                            {canUnpublish ? <Button danger onClick={() => unpublish(work, () => router.replace("/showcase"))}>下架作品</Button> : null}
                            <Button type="primary" icon={<Copy size={16} aria-hidden />} loading={busyId === work.id} onClick={() => void clone(work)}>克隆到我的画布</Button>
                        </div>
                    </header>
                    {work.description ? <p className={styles.description}>{work.description}</p> : null}
                    <section className={styles.viewerSection} aria-label="作品只读空间画布">
                        <div className={styles.viewerHeading}>
                            <span><ShieldCheck size={14} aria-hidden /> {expanded ? work.title : "公开快照 · 只读浏览"}</span>
                            <div className={styles.viewerActions}>
                                <span className={styles.viewerHint}>拖动平移 · Ctrl + 滚轮缩放 · 适应画布</span>
                                <button type="button" className={styles.viewerToggle} aria-pressed={expanded} onClick={() => {
                                    const url = new URL(window.location.href);
                                    if (expanded) url.searchParams.delete("expanded");
                                    else url.searchParams.set("expanded", "1");
                                    window.history.replaceState(null, "", `${url.pathname}${url.search}${url.hash}`);
                                }}>
                                    {expanded ? <Minimize2 size={16} aria-hidden /> : <Maximize2 size={16} aria-hidden />}
                                    {expanded ? "还原视图" : "展开画布"}
                                </button>
                            </div>
                        </div>
                        <div className={styles.viewer}><ReadOnlyCanvas key={work.id} project={work.project} /></div>
                    </section>
                    <p className={styles.detailFootnote}>当前浏览不会修改作者的原始作品。克隆后会在你的账号中创建独立的可编辑画布和媒体副本。</p>
                </>}
            </> : <>
                <header className={styles.hero}>
                    <div><div className={styles.eyebrow}><span className={styles.eyebrowLine} aria-hidden /> 灵感，正在发生</div><h1>作品演示<span>让创作被看见。</span></h1><p>走进创作者的画布，发现图片、影像与灵感之间的连接。<br className="hidden sm:block" />只读浏览，或克隆一份，继续你的创作。</p></div>
                    <div className={styles.heroActions}><Button type="primary" size="large" icon={<Plus size={17} aria-hidden />} onClick={openPublish}>发布作品</Button><span><ArrowUpRight size={13} aria-hidden /> 公开快照，不影响原作</span></div>
                </header>
                <ShowcaseGallery />
            </>}
        </div>
        {publishOpen ? <PublishShowcaseDialog onClose={() => setPublishOpen(false)} onPublished={(published) => { setPublishOpen(false); void queryClient.invalidateQueries({ queryKey: ["showcase"] }); router.push(`/showcase?id=${encodeURIComponent(published.id)}`); }} /> : null}
    </main>;
}
