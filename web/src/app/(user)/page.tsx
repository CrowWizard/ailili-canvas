"use client";
import { ControlledImage } from "@/components/controlled-media";

import { getErrorMessage } from "@/lib/error-message";
import { ArrowRight, Library, Plus, Workflow } from "lucide-react";
import { type ChangeEvent, useEffect, useMemo, useRef, useState } from "react";
import { App, Empty, Image, Tag } from "antd";
import { nanoid } from "nanoid";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { navigationTools } from "@/constant/navigation-tools";
import { CanvasProjectPreview } from "./canvas/components/canvas-project-preview";
import styles from "./home.module.css";

import { fetchPrompts, type Prompt } from "@/services/api/prompts";
import { cn } from "@/lib/utils";
import { uploadAssetMediaFile } from "@/services/file-storage";
import { uploadImage } from "@/services/image-storage";
import { useEffectiveConfig } from "@/stores/use-config-store";
import { useAgentSkillStore } from "@/stores/use-agent-skill-store";
import { useUserStore } from "@/stores/use-user-store";
import { AssetPickerModal } from "./canvas/components/asset-picker-modal";
import { CanvasAssistantComposer } from "./canvas/components/canvas-assistant-composer";
import { useCanvasStore } from "./canvas/stores/use-canvas-store";
import { canvasResourceLabel } from "./canvas/utils/canvas-resource-references";
import { HomeBannerCarousel, type HomeBanner } from "./home-banner-carousel";
import { CanvasNodeType, type CanvasAgentConfig, type CanvasAssistantReference, type InsertAssetPayload, type PendingAgentAsset } from "./canvas/types";

const HOME_BANNERS: HomeBanner[] = [
    { imageUrl: "https://gcore.jsdelivr.net/gh/tigerowo/cdn-tdeh@v0.6/img/infinite-canvas/metaso.webp", videoUrl: "", linkUrl: "https://ailili.chat", alt: "前往 AI 创作平台" },
    { imageUrl: "https://gcore.jsdelivr.net/gh/tigerowo/cdn-tdeh@v0.5/img/infinite-canvas/3ddirectortl.webp", videoUrl: "", linkUrl: "", alt: "3D 导演台示例" },
    { imageUrl: "https://gcore.jsdelivr.net/gh/tigerowo/cdn-tdeh@v0.4/img/infinite-canvas/agent.webp", videoUrl: "https://gcore.jsdelivr.net/gh/tigerowo/cdn-tdeh@v0.4/img/infinite-canvas/agent.webm", linkUrl: "", alt: "播放画布助手演示" },
    { imageUrl: "https://gcore.jsdelivr.net/gh/tigerowo/cdn-tdeh@v0.4/img/infinite-canvas/panorama.webp", videoUrl: "", linkUrl: "", alt: "全景空间示例" },
    { imageUrl: "https://gcore.jsdelivr.net/gh/tigerowo/cdn-tdeh@v0.4/img/infinite-canvas/3ddirector.webp", videoUrl: "", linkUrl: "", alt: "3D 镜头编排示例" },
];

const homeCapabilities = [
    ...navigationTools.map((tool) => ({ href: `/${tool.slug}`, label: tool.label, icon: tool.icon })),
    { href: "/workflows", label: "创作工作流", icon: Workflow },
    { href: "/asset-library", label: "素材库", icon: Library },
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

export default function IndexPage() {
    const { message } = App.useApp();
    const router = useRouter();
    const effectiveConfig = useEffectiveConfig();
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const skills = useAgentSkillStore((state) => (Array.isArray(state.skills) ? state.skills : []));
    const selectedSkillIds = useAgentSkillStore((state) => (Array.isArray(state.selectedIds) ? state.selectedIds : []));
    const loadSkills = useAgentSkillStore((state) => state.loadSkills);
    const toggleSkill = useAgentSkillStore((state) => state.toggleSkill);
    const createProject = useCanvasStore((state) => state.createProject);
    const hydrated = useCanvasStore((state) => state.hydrated);
    const projects = useCanvasStore((state) => state.projects);
    const recentProjects = useMemo(() => userId ? projects.slice().sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt)).slice(0, 4) : [], [projects, userId]);
    const [promptShowcase, setPromptShowcase] = useState<Prompt[]>([]);
    const [previewIndex, setPreviewIndex] = useState(0);
    const [previewOpen, setPreviewOpen] = useState(false);
    const [prompt, setPrompt] = useState("");
    const [pendingAssets, setPendingAssets] = useState<PendingAgentAsset[]>([]);
    const [assetPickerOpen, setAssetPickerOpen] = useState(false);
    const [submitting, setSubmitting] = useState(false);
    const [agentConfig, setAgentConfig] = useState<CanvasAgentConfig>(() => ({
        imageQuality: effectiveConfig.quality,
        imageSize: effectiveConfig.size,
        videoQuality: effectiveConfig.vquality,
        videoSize: effectiveConfig.videoSize,
        autoSubmitMedia: true,
        reasoningEnabled: false,
    }));
    const uploadInputRef = useRef<HTMLInputElement>(null);
    const pendingAssetCountsRef = useRef<Record<InsertAssetPayload["kind"], number>>({ text: 0, image: 0, video: 0, audio: 0 });

    useEffect(() => {
        if (!token || !userId) return;
        void loadSkills(token || undefined).catch(() => undefined);
    }, [loadSkills, token, userId]);

    useEffect(() => {
        if (!token || !userId) { setPromptShowcase([]); return; }
        let cancelled = false;
        void fetchPrompts({ pageSize: 12 })
            .then((data) =>
                !cancelled && setPromptShowcase(
                    Array.isArray(data.items)
                        ? data.items
                              .filter((item): item is Prompt => Boolean(item) && typeof item === "object")
                              .map((item) => ({
                                  ...item,
                                  tags: Array.isArray(item.tags) ? item.tags.filter((tag): tag is string => typeof tag === "string") : [],
                              }))
                        : [],
                ),
            )
            .catch((error) => { if (!cancelled) message.error(getErrorMessage(error, "获取提示词失败")); });
        return () => { cancelled = true; };
    }, [message, token, userId]);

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

    const submit = (nextPrompt = prompt, referenceIds = pendingAssets.map((asset) => asset.nodeId)) => {
        const text = nextPrompt.trim();
        if (!text || submitting) return;
        if (!useUserStore.getState().token || !useUserStore.getState().user?.id) { useUserStore.getState().requestLogin(); return; }
        if (!hydrated) {
            message.info("画布数据正在加载，请稍后再试");
            return;
        }
        setSubmitting(true);
        const titles = new Set(useCanvasStore.getState().projects.map(({ title }) => title));
        let title = "无限画布";
        for (let i = 1; titles.has(title); i++) title = `无限画布 ${i}`;
        const projectId = createProject(title, {
            agentConfig,
            pendingAgentRequest: { prompt: text, assets: pendingAssets.filter((asset) => referenceIds.includes(asset.nodeId)), skillIds: selectedSkillIds.slice(0, 5) },
        });
        router.push(`/canvas?id=${encodeURIComponent(projectId)}`);
    };

    const createBlankCanvas = () => {
        if (!useUserStore.getState().token || !useUserStore.getState().user?.id) { useUserStore.getState().requestLogin(); return; }
        if (!hydrated) { message.info("画布数据正在加载，请稍后再试"); return; }
        const id = createProject(`无限画布 ${projects.length + 1}`);
        router.push(`/canvas?id=${encodeURIComponent(id)}`);
    };

    return (
        <main className={styles.page}>
            <h1 className="sr-only">首页</h1>
            <div className={styles.pageContent}>
                <section className={styles.hero} aria-label="新建画布">
                    <button type="button" className={styles.createCanvas} onClick={createBlankCanvas}>
                        <span className={styles.createIcon}><Plus className="size-6" aria-hidden /></span>
                        <span>新建画布创作</span>
                    </button>
                </section>
                <nav className={styles.capabilities} aria-label="创作能力">
                    {homeCapabilities.map(({ href, label, icon: Icon }) => <Link key={href} href={href} className={styles.capability}>
                        <span className={styles.capabilityIcon}><Icon className="size-6" aria-hidden /></span>
                        <span className="w-full truncate">{label}</span>
                    </Link>)}
                </nav>
                <section className={styles.section} aria-label="最近项目">
                    <header className={styles.sectionHeading}><h2>最近项目</h2><a href="/canvas">查看全部 <ArrowRight className="size-4" aria-hidden /></a></header>
                    <div className={styles.recentGrid} aria-busy={Boolean(userId && !hydrated)}>
                        {userId && !hydrated ? <p className="text-sm text-muted-foreground">正在加载画布…</p> : recentProjects.length ? recentProjects.map((project) => <a key={project.id} href={`/canvas?id=${encodeURIComponent(project.id)}`} className={styles.recentCard}>
                            <span className={styles.recentPreview}><CanvasProjectPreview project={project} /></span>
                            <span className={styles.recentCopy}><strong>{project.title}</strong><small>{new Date(project.updatedAt).toLocaleDateString("zh-CN")}</small></span>
                        </a>) : <button type="button" className={styles.recentCard} onClick={createBlankCanvas}>
                            <span className={styles.recentPreview}><Plus className="size-6" aria-hidden /></span>
                            <span className={styles.recentCopy}><strong>创建第一个画布</strong><small>让灵感有一个开始的地方</small></span>
                        </button>}
                    </div>
                </section>
                <section className={styles.section} aria-label="创作助手">
                    <div className="mb-3">
                        <h2 className="text-base font-medium">从一个想法开始创作</h2>
                        <p className="mt-1 text-xs leading-5 text-muted-foreground">描述你的构想，结合素材与提示词，在无限画布中继续推演。</p>
                    </div>
                    <div className="w-full">
                        <CanvasAssistantComposer
                            prompt={prompt}
                            isRunning={false}
                            references={pendingAssets.map((asset) => asset.reference)}
                            agentConfig={agentConfig}
                            skills={skills}
                            selectedSkillIds={selectedSkillIds}
                            onSkillToggle={toggleSkill}
                            onAgentConfigChange={(patch) => setAgentConfig((current) => ({ ...current, ...patch }))}
                            onPromptChange={setPrompt}
                            onReferenceIdsChange={(ids) => setPendingAssets((current) => current.filter((asset) => ids.includes(asset.nodeId)))}
                            onSubmit={submit}
                            onOpenUpload={() => uploadInputRef.current?.click()}
                            onOpenAssets={() => setAssetPickerOpen(true)}
                            onPasteImage={(file) => void uploadFile(file)}
                        />
                    </div>
                    <input ref={uploadInputRef} hidden type="file" accept="image/*,video/*,audio/*" onChange={onUploadInputChange} />
                </section>
                <section className={styles.section} aria-label="功能演示">
                    <header className={styles.sectionHeading}><h2>功能演示</h2></header>
                    <HomeBannerCarousel banners={HOME_BANNERS} />
                </section>

                <section className={styles.section} aria-label="提示词精选">
                    <header className={styles.sectionHeading}>
                        <h2>提示词精选</h2>
                        <div className="flex flex-wrap items-center gap-3 text-xs">
                            <a href="https://prompts.tdeh.top/" target="_blank" rel="noreferrer">提示词仓库</a>
                            <Link href="/prompts">查看全部 <ArrowRight className="size-4" aria-hidden /></Link>
                        </div>
                    </header>
                    {promptShowcase.length ? (
                        <div className="grid auto-rows-[180px] gap-4 sm:auto-rows-[210px] md:grid-cols-4">
                            {promptShowcase.map((item, index) => (
                                <button
                                    key={item.id}
                                    type="button"
                                    onClick={() => {
                                        setPreviewIndex(index);
                                        setPreviewOpen(true);
                                    }}
                                    className={cn(
                                        "app-content-card group relative cursor-pointer overflow-hidden text-left transition-colors hover:border-foreground/40 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
                                        index === 0 && "md:col-span-2 md:row-span-2",
                                        index === 3 && "md:col-span-2",
                                    )}
                                >
                                    <ControlledImage src={item.coverUrl} alt={item.title} className="h-full w-full object-cover transition-transform duration-200 motion-safe:group-hover:scale-[1.02] motion-reduce:transition-none" />
                                    <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/70 via-black/35 to-transparent p-4 text-white">
                                        <div className="mb-2 flex flex-wrap gap-1.5">
                                            {(item.tags ?? []).slice(0, 2).map((tag) => (
                                                <Tag key={tag} variant="filled" className="m-0 bg-white/15 text-[11px] text-white backdrop-blur">
                                                    {tag}
                                                </Tag>
                                            ))}
                                        </div>
                                        <h3 className="text-sm font-medium">{item.title}</h3>
                                        <p className="mt-1 line-clamp-2 text-xs leading-5 text-white/75">{item.prompt}</p>
                                    </div>
                                </button>
                            ))}
                        </div>
                    ) : (
                        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无可展示的提示词" className="app-content-card py-12" />
                    )}
                </section>
            </div>
            <AssetPickerModal
                open={assetPickerOpen}
                defaultTab="my-assets"
                onInsert={(payload) => {
                    addPendingAsset(payload);
                    setAssetPickerOpen(false);
                }}
                onClose={() => setAssetPickerOpen(false)}
            />
            <Image.PreviewGroup
                items={promptShowcase.map((item) => ({
                    src: item.coverUrl,
                    alt: item.title,
                }))}
                preview={{
                    open: previewOpen,
                    current: previewIndex,
                    onOpenChange: setPreviewOpen,
                    onChange: setPreviewIndex,
                }}
            />
        </main>
    );
}
