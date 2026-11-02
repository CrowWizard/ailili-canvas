"use client";
import { getErrorMessage } from "@/lib/error-message";
import { trackPointerGlow } from "@/lib/pointer-glow";
import { Aperture, ChevronRight, Film, ImageIcon, Layers, Plus } from "lucide-react";
import { type ChangeEvent, type CSSProperties, useEffect, useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { App, Grid } from "antd";
import { nanoid } from "nanoid";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { CanvasProjectPreview } from "./canvas/components/canvas-project-preview";
import styles from "./home.module.css";

import { ControlledImage, ControlledVideo } from "@/components/controlled-media";
import { ForceDarkTheme } from "@/components/layout/force-dark-theme";
import { listShowcase } from "@/services/api/showcase";
import { uploadAssetMediaFile } from "@/services/file-storage";
import { uploadImage } from "@/services/image-storage";
import { useEffectiveConfig } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";
import { useVisitorDraftStore } from "@/stores/use-visitor-draft-store";
import { AssetPickerModal } from "./canvas/components/asset-picker-modal";
import { CanvasAssistantComposer } from "./canvas/components/canvas-assistant-composer";
import { useCanvasStore } from "./canvas/stores/use-canvas-store";
import { canvasResourceLabel } from "./canvas/utils/canvas-resource-references";
import { useShowcaseActions } from "./showcase/use-showcase-actions";
import { CanvasNodeType, type CanvasAgentConfig, type CanvasAssistantReference, type InsertAssetPayload, type PendingAgentAsset } from "./canvas/types";
import { techniques } from "./techniques/techniques-data";

const WORK_TYPE_ICONS = { canvas: Layers, image: ImageIcon, video: Film };

const HOME_MODULES = [
    { href: "/canvas", label: "画布", art: "url('/home-modules/canvas.webp?v=ae140763')", shade: 0.82 },
    { href: "/canvas", label: "3D 导演工作台", art: "url('/home-modules/director.webp?v=93c96ef1')", shade: 0.46 },
    { href: "/canvas", label: "全景空间", art: "url('/home-modules/panorama.webp?v=2a92ab5b')", shade: 0.7 },
    { href: "/image", label: "生图工作台", art: "url('/home-modules/image.webp?v=350f628f')", shade: 0.8 },
    { href: "/video", label: "视频工作台", art: "url('/home-modules/video.webp?v=a876e7c0')", shade: 0.62 },
    { href: "/anatomy", label: "交互图解", art: "url('/home-modules/anatomy.webp?v=fe41a030')", shade: 0.46 },
    { href: "/workflows", label: "创作工作台", art: "url('/home-modules/workbench.webp?v=f422eb84')", shade: 0.8 },
];
function toPendingAgentAsset(payload: InsertAssetPayload, label: string): PendingAgentAsset {
    const nodeId = nanoid();
    let reference: CanvasAssistantReference;
    if (payload.kind === "text") {
        reference = { id: nodeId, type: CanvasNodeType.Text, title: payload.title, label, text: payload.content };
    } else {
        const common = { id: nodeId, title: payload.title, label, storageKey: payload.storageKey, mimeType: payload.mimeType };
        if (payload.kind === "image") reference = { ...common, type: CanvasNodeType.Image, dataUrl: payload.dataUrl };
        else if (payload.kind === "video") reference = { ...common, type: CanvasNodeType.Video, url: payload.url };
        else reference = { ...common, type: CanvasNodeType.Audio, url: payload.url };
    }
    return { nodeId, payload, reference };
}

export default function WorkspaceHomePage() {
    const { message } = App.useApp();
    const router = useRouter();
    const effectiveConfig = useEffectiveConfig();
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const createProject = useCanvasStore((state) => state.createProject);
    const hydrated = useCanvasStore((state) => state.hydrated);
    const projects = useCanvasStore((state) => state.projects);
    const recentProjects = useMemo(() => userId ? projects.slice().sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt)).slice(0, 4) : [], [projects, userId]);
    const [prompt, setPrompt] = useState(() => useVisitorDraftStore.getState().prompt);
    useEffect(() => useVisitorDraftStore.getState().setPrompt(""), []);
    const [pendingAssets, setPendingAssets] = useState<PendingAgentAsset[]>([]);
    const [assetPickerOpen, setAssetPickerOpen] = useState(false);
    const [submitting, setSubmitting] = useState(false);
    const screens = Grid.useBreakpoint();
    const { clone, busyId } = useShowcaseActions();
    const works = useQuery({ queryKey: ["showcase", "", "", 1, 20], queryFn: () => listShowcase({ pageSize: 20 }), retry: false, staleTime: 60_000 });
    const dockRef = useRef<HTMLElement>(null);
    const [agentConfig, setAgentConfig] = useState<CanvasAgentConfig>(() => ({
        imageQuality: effectiveConfig.quality,
        imageSize: "9:16",
        videoQuality: effectiveConfig.vquality,
        videoSize: "9:16",
        autoSubmitMedia: true,
        reasoningEnabled: false,
    }));
    const uploadInputRef = useRef<HTMLInputElement>(null);
    const pendingAssetCountsRef = useRef<Record<InsertAssetPayload["kind"], number>>({ text: 0, image: 0, video: 0, audio: 0 });

    // The dock floats over the feed, so the feed reserves whatever height the composer currently has.
    useEffect(() => {
        const dock = dockRef.current;
        if (!dock) return;
        const observer = new ResizeObserver(() => dock.parentElement?.style.setProperty("--dock-height", `${dock.offsetHeight}px`));
        observer.observe(dock);
        return () => observer.disconnect();
    }, []);



    const addPendingAsset = (payload: InsertAssetPayload) => {
        const asset = toPendingAgentAsset(payload, canvasResourceLabel(payload.kind, pendingAssetCountsRef.current[payload.kind]++));
        setPendingAssets((current) => [...current, asset]);
        setPrompt((current) => `${current}${current.endsWith(" ") ? "" : " "}${asset.reference.label} `);
    };

    const uploadFile = async (file: File) => {
        try {
            if (file.type.startsWith("image/")) {
                const uploaded = await uploadImage(file);
                addPendingAsset({ kind: "image", dataUrl: uploaded.url, title: file.name, ...uploaded });
            } else if (file.type.startsWith("video/") || file.type.startsWith("audio/")) {
                const uploaded = await uploadAssetMediaFile(file);
                if (file.type.startsWith("video/")) addPendingAsset({ kind: "video", title: file.name, ...uploaded });
                else addPendingAsset({ kind: "audio", title: file.name, ...uploaded });
            } else {
                throw new Error("仅支持图片、视频和音频文件");
            }
        } catch (error) {
            message.error(getErrorMessage(error, "素材上传失败"));
        }
    };

    const onUploadInputChange = (event: ChangeEvent<HTMLInputElement>) => {
        const file = event.target.files?.[0];
        event.target.value = "";
        if (file) void uploadFile(file);
    };

    const submit = async (nextPrompt = prompt, referenceIds = pendingAssets.map((asset) => asset.nodeId)) => {
        const text = nextPrompt.trim();
        if (!text || submitting) return;
        if (!useUserStore.getState().token || !useUserStore.getState().user?.id) { useUserStore.getState().requestLogin(); return; }
        if (!hydrated) {
            message.info("画布数据正在加载，请稍后再试");
            return;
        }
        setSubmitting(true);
        try {
        const titles = new Set(useCanvasStore.getState().projects.map(({ title }) => title));
        let title = "画布";
        for (let i = 1; titles.has(title); i++) title = `画布 ${i}`;
        const projectId = await createProject(title, {
            agentConfig,
            pendingAgentRequest: { prompt: text, assets: pendingAssets.filter((asset) => referenceIds.includes(asset.nodeId)) },
        });
        router.push(`/canvas?id=${encodeURIComponent(projectId)}`);
        } catch (error) { message.error(getErrorMessage(error, "创建画布失败")); }
        finally { setSubmitting(false); }
    };

    const createBlankCanvas = async () => {
        if (submitting) return;
        if (!useUserStore.getState().token || !useUserStore.getState().user?.id) { useUserStore.getState().requestLogin(); return; }
        if (!hydrated) { message.info("画布数据正在加载，请稍后再试"); return; }
        setSubmitting(true);
        try {
            const id = await createProject(`画布 ${projects.length + 1}`);
            router.push(`/canvas?id=${encodeURIComponent(id)}`);
        } catch (error) { message.error(getErrorMessage(error, "创建画布失败")); }
        finally { setSubmitting(false); }
    };

    const columnCount = screens.xl ? 5 : screens.md ? 3 : 2;
    const showcaseWorks = works.data?.items || [];
    const feed = [
        ...showcaseWorks.map((work) => {
            const TypeIcon = WORK_TYPE_ICONS[work.type];
            const href = `/showcase?id=${encodeURIComponent(work.id)}`;
            return <article key={work.id} className={styles.template}>
                <div className={styles.templateCover}>
                    <Link href={href} className={styles.templateLink} aria-label={`查看「${work.title}」`}>
                        {work.coverUrl || (work.type === "image" && work.mediaUrl) ? <ControlledImage src={work.coverUrl || work.mediaUrl} thumbnail={640} alt={work.title} />
                            : work.type === "video" && work.mediaUrl ? <ControlledVideo src={work.mediaUrl} muted playsInline preload="metadata" />
                            : <span className={styles.templatePlaceholder}><Layers size={34} strokeWidth={1.25} aria-hidden /></span>}
                    </Link>
                    <span className={styles.templateType}><TypeIcon size={14} aria-hidden /></span>
                    <span className={styles.templateActions}><button type="button" className={styles.useButton} disabled={Boolean(busyId)} onClick={() => void clone(work)}>{busyId === work.id ? "克隆中…" : "克隆"}</button></span>
                </div>
                <Link href={href} className={styles.templateTitle}>{work.title}</Link>
            </article>;
        }),
        ...techniques.slice(0, Math.max(0, 20 - showcaseWorks.length)).map((technique) => {
            const href = `/techniques?id=${encodeURIComponent(technique.id)}`;
            return <article key={`technique-${technique.id}`} className={styles.template}>
                <Link href={href} className={styles.templateCover} aria-label={`查看技法「${technique.title}」`}>
                    <img src={technique.thumbnail} alt={technique.title} loading="lazy" decoding="async" />
                    <span className={styles.templateType} title={technique.category}><Aperture size={14} aria-hidden /></span>
                    <span className={styles.templateActions}><span className={styles.useButton}>查看技法</span></span>
                </Link>
                <Link href={href} className={styles.templateTitle}>{technique.title} · 技法</Link>
            </article>;
        }),
    ];

    return (
        <main className={styles.page}>
            <video className={styles.backgroundVideo} poster="/visitor-home/hero-galaxy.webp" autoPlay muted loop playsInline aria-hidden="true">
                <source src="/visitor-home/hero-galaxy.webm" type="video/webm" />
                <source src="/visitor-home/hero-galaxy.mp4" type="video/mp4" />
            </video>
            <div className={styles.backgroundOverlay} aria-hidden />
            <div className={styles.scroller}>
                <div className={styles.pageContent}>
                    <h1 className={styles.title}>你好，今天要做点什么呢？</h1>

                    <section className={styles.firstSection} aria-labelledby="home-modules-title">
                        <header className={styles.sectionHeader}>
                            <div className={styles.sectionTitle}><h2 id="home-modules-title">选择创作方式</h2><span>选一个入口，马上开始</span></div>
                        </header>
                        <nav className={styles.typeRail} aria-label="创作入口" onPointerMove={trackPointerGlow}>
                            {HOME_MODULES.map(({ href, label, art, shade }) => (
                                <Link key={`${href}-${label}`} href={href} className={styles.typeCard} style={{ "--art": art, "--cover-shade": shade } as CSSProperties}>
                                    <span>{label}</span>
                                </Link>
                            ))}
                        </nav>
                    </section>

                    <section className={styles.section} aria-labelledby="home-recent-title">
                        <header className={styles.sectionHeader}>
                            <div className={styles.sectionTitle}><h2 id="home-recent-title">最近画布</h2><span>从上次停下的地方继续</span></div>
                            <Link href="/canvas" className={styles.sectionAction}>查看全部 <ChevronRight size={16} aria-hidden /></Link>
                        </header>
                        <div className={styles.recentGrid} aria-busy={!hydrated}>
                            <button type="button" className={styles.recentCard} onClick={createBlankCanvas} aria-label="新建画布">
                                <span className={styles.recentPreview}><Plus className="size-6" aria-hidden /></span>
                                <span className={styles.recentCopy}><strong>新建画布</strong></span>
                            </button>
                            {!hydrated ? <p className={styles.recentState}>正在加载画布…</p> : recentProjects.map((project) => <Link key={project.id} href={`/canvas?id=${encodeURIComponent(project.id)}`} className={styles.recentCard}>
                                <span className={styles.recentPreview}><CanvasProjectPreview project={project} /></span>
                                <span className={styles.recentCopy}><strong>{project.title}</strong><small>{new Date(project.updatedAt).toLocaleDateString("zh-CN")}</small></span>
                            </Link>)}
                            {!recentProjects.length && hydrated ? <p className={styles.recentState}>还没有画布，从新建画布开始创作。</p> : null}
                        </div>
                    </section>

                    <section className={styles.section} aria-labelledby="home-featured-title">
                        <header className={styles.sectionHeader}>
                            <div className={styles.sectionTitle}><h2 id="home-featured-title">作品演示</h2><span>公开作品优先，更多灵感来自技法库</span></div>
                            <Link href="/showcase" className={styles.sectionAction}>查看全部 <ChevronRight size={16} aria-hidden /></Link>
                        </header>
                        {works.isError ? <p className={styles.feedError}>公开作品加载失败 <button type="button" onClick={() => void works.refetch()}>重新加载</button></p> : null}
                        <div className={styles.templateColumns}>
                            {Array.from({ length: columnCount }, (_, column) => <div key={column} className={styles.templateColumn}>{feed.filter((_, index) => index % columnCount === column)}</div>)}
                        </div>
                    </section>
                </div>
            </div>

            <div className={styles.composerMask} aria-hidden />
            <section ref={dockRef} className={styles.composerDock} aria-label="画布助手">
                <ForceDarkTheme className={styles.composerInner} data-login-composer>
                    <CanvasAssistantComposer
                        variant="home"
                        prompt={prompt}
                        isRunning={false}
                        references={pendingAssets.map((asset) => asset.reference)}
                        agentConfig={agentConfig}
                        onAgentConfigChange={(patch) => setAgentConfig((current) => ({ ...current, ...patch }))}
                        onPromptChange={setPrompt}
                        onReferenceIdsChange={(ids) => setPendingAssets((current) => current.filter((asset) => ids.includes(asset.nodeId)))}
                        onSubmit={submit}
                        onOpenUpload={() => uploadInputRef.current?.click()}
                        onOpenAssets={() => setAssetPickerOpen(true)}
                        onPasteImage={(file) => void uploadFile(file)}
                    />
                </ForceDarkTheme>
                <p className={styles.disclaimer}>AI 生成内容可能有误，请注意核实。</p>
            </section>
            <input ref={uploadInputRef} hidden type="file" accept="image/*,video/*,audio/*" onChange={onUploadInputChange} />
            <AssetPickerModal
                open={assetPickerOpen}
                defaultTab="my-assets"
                onInsert={(payload) => {
                    addPendingAsset(payload);
                    setAssetPickerOpen(false);
                }}
                onClose={() => setAssetPickerOpen(false)}
            />
        </main>
    );
}
