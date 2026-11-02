"use client";

import { useQuery } from "@tanstack/react-query";
import { useState, type CSSProperties } from "react";
import { Image, Modal } from "antd";
import { BrainCircuit, Box, ChevronRight, Film, ImageIcon, ImagePlus, Layers, Maximize2, Orbit, Video, Workflow } from "lucide-react";
import Link from "next/link";

import { ControlledImage, ControlledVideo } from "@/components/controlled-media";
import { listShowcase, type ShowcaseType } from "@/services/api/showcase";
import { fetchPublicContactSettings } from "@/services/api/promotion";
import { useEffectiveConfig } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";
import { useVisitorDraftStore } from "@/stores/use-visitor-draft-store";
import { CanvasAssistantComposer } from "./canvas/components/canvas-assistant-composer";
import type { CanvasAgentConfig } from "./canvas/types";
import { ForceDarkTheme } from "@/components/layout/force-dark-theme";
import styles from "./visitor-home.module.css";

// Hero loop re-encoded (WebM/MP4, audio stripped) from https://cache-media-us.migoo.ai/api/v4/50055785/admin-budee-live-us/admin/assets/v1/US/5/0/ac16314c810c5967b0ea9bbd4511a70c853466a4e329f52c212f9b65edde0aeb.mp4
const AGENT_VIDEO = "https://gcore.jsdelivr.net/gh/tigerowo/cdn-tdeh@v0.4/img/infinite-canvas/agent.webm";

const creationTypes = [
    { label: "无限画布", href: "/canvas", icon: Maximize2, art: "radial-gradient(circle at 30% 20%, #3b6cff 0, transparent 55%), radial-gradient(circle at 80% 85%, #19b6c9 0, transparent 50%), #0b1430" },
    { label: "3D 导演台", href: "/canvas", icon: Box, art: "radial-gradient(circle at 70% 25%, #f43f5e 0, transparent 52%), radial-gradient(circle at 20% 85%, #7c3aed 0, transparent 55%), #1d0a1f" },
    { label: "全景空间", href: "/canvas", icon: Orbit, art: "radial-gradient(circle at 25% 70%, #0ea5e9 0, transparent 52%), radial-gradient(circle at 80% 20%, #a3e635 0, transparent 45%), #06181f" },
    { label: "生图工作台", href: "/image", icon: ImagePlus, art: "radial-gradient(circle at 70% 25%, #ff9b52 0, transparent 52%), radial-gradient(circle at 20% 90%, #e2457a 0, transparent 55%), #2a0f18" },
    { label: "视频创作台", href: "/video", icon: Video, art: "radial-gradient(circle at 25% 30%, #8b5cf6 0, transparent 55%), radial-gradient(circle at 85% 80%, #3b82f6 0, transparent 50%), #140c2c" },
    { label: "交互图解", href: "/anatomy", icon: BrainCircuit, art: "radial-gradient(circle at 75% 20%, #34d399 0, transparent 52%), radial-gradient(circle at 15% 85%, #0e7490 0, transparent 55%), #071f1c" },
    { label: "创作工作流", href: "/workflows", icon: Workflow, art: "radial-gradient(circle at 30% 75%, #22d3ee 0, transparent 52%), radial-gradient(circle at 80% 20%, #6366f1 0, transparent 50%), #08162a" },
];

const canvasFeatures = [
    { title: "一句话交给画布助手", description: "描述想法，助手在画布中生成图片与视频，并把素材连成上下文。", image: "/visitor-home/canvas-assistant.webp", video: AGENT_VIDEO },
    { title: "导演台编排镜头", description: "布置角色站位与机位，在时间轴上控制运镜。", image: "/visitor-home/director-board.webp" },
    { title: "全景空间延展视角", description: "从全景场景出发，切换视角继续生成画面。", image: "/visitor-home/panorama-stage.webp" },
];

const workTabs: { value: ShowcaseType | ""; label: string }[] = [{ value: "", label: "为你推荐" }, { value: "canvas", label: "画布" }, { value: "image", label: "图片" }, { value: "video", label: "短视频" }];
const workTypeIcons = { canvas: Layers, image: ImageIcon, video: Film };

export function VisitorHome() {
    const requestLogin = useUserStore((state) => state.requestLogin);
    const prompt = useVisitorDraftStore((state) => state.prompt);
    const onPromptChange = useVisitorDraftStore((state) => state.setPrompt);
    const effectiveConfig = useEffectiveConfig();
    const [agentConfig, setAgentConfig] = useState<CanvasAgentConfig>(() => ({ imageQuality: effectiveConfig.quality, imageSize: effectiveConfig.size, videoQuality: effectiveConfig.vquality, videoSize: effectiveConfig.videoSize, autoSubmitMedia: true, reasoningEnabled: false }));
    const [scrolled, setScrolled] = useState(false);
    const [featureIndex, setFeatureIndex] = useState(0);
    const [workType, setWorkType] = useState<ShowcaseType | "">("");
    const [contactOpen, setContactOpen] = useState(false);
    const contact = useQuery({ queryKey: ["public-contact"], queryFn: fetchPublicContactSettings, staleTime: 300_000, retry: false });
    const works = useQuery({ queryKey: ["showcase", workType, "", 1, 10], queryFn: () => listShowcase({ type: workType, pageSize: 10 }), retry: false, staleTime: 60_000 });
    const items = works.data?.items || [];
    const feature = canvasFeatures[featureIndex];

    return (
        <main className={styles.page} onScroll={(event) => setScrolled(event.currentTarget.scrollTop > 0)}>
            <header className={styles.header} data-scrolled={scrolled}>
                <Link href="/" className={styles.brand} aria-label="枕墨首页"><span className={styles.brandMark} aria-hidden="true" />枕墨</Link>
                <button type="button" className={styles.tryButton} onClick={requestLogin}>开始创作</button>
            </header>

            <section className={styles.hero} aria-labelledby="visitor-home-title">
                <video className={styles.heroVideo} poster="/visitor-home/hero-galaxy.webp" autoPlay muted loop playsInline preload="auto" aria-hidden="true">
                    <source src="/visitor-home/hero-galaxy.webm" type="video/webm" />
                    <source src="/visitor-home/hero-galaxy.mp4" type="video/mp4" />
                </video>
                <div className={styles.heroFade} aria-hidden="true" />
                <div className={styles.heroContent}>
                    <h1 id="visitor-home-title">你的下一部作品，从这里开始</h1>
                    <p className={styles.heroDescription}>用一句描述生成图片、视频与音频<br />再在无限画布上把素材、镜头和故事继续编排下去</p>
                    <ForceDarkTheme className={styles.composer}>
                        <CanvasAssistantComposer
                            variant="home"
                            prompt={prompt}
                            isRunning={false}
                            references={[]}
                            agentConfig={agentConfig}
                            onAgentConfigChange={(patch) => setAgentConfig((current) => ({ ...current, ...patch }))}
                            onPromptChange={onPromptChange}
                            onReferenceIdsChange={() => undefined}
                            onSubmit={requestLogin}
                            onOpenUpload={requestLogin}
                            onOpenAssets={requestLogin}
                            onPasteImage={requestLogin}
                        />
                    </ForceDarkTheme>
                    <nav className={styles.typeRail} aria-label="创作入口">
                        {creationTypes.map(({ label, href, icon: Icon, art }) => (
                            <Link key={label} href={href} className={styles.typeCard} style={{ "--art": art } as CSSProperties}>
                                <Icon className={styles.typeIcon} size={40} strokeWidth={1.25} aria-hidden="true" />
                                <span className={styles.typeLabel}>{label}</span>
                            </Link>
                        ))}
                    </nav>
                </div>
            </section>

            <section className={styles.section} aria-labelledby="canvas-title">
                <div className={styles.heading}>
                    <h2 id="canvas-title">在一张画布上，生成与编辑</h2>
                    <p>从一句描述到成片，生成、修改与镜头编排都在同一个空间完成</p>
                </div>
                <div className={styles.featureBody}>
                    <div className={styles.featureTabs} role="tablist" aria-label="画布能力">
                        {canvasFeatures.map((item, index) => (
                            <button key={item.title} type="button" role="tab" aria-selected={featureIndex === index} className={styles.featureTab} onClick={() => setFeatureIndex(index)}>
                                <strong>{item.title}</strong><span>{item.description}</span>
                            </button>
                        ))}
                    </div>
                    <div className={styles.panel} role="tabpanel" aria-label={feature.title}>
                        {feature.video ? <video key={feature.video} src={feature.video} poster={feature.image} autoPlay muted loop playsInline /> : <img key={feature.image} src={feature.image} alt={feature.title} />}
                    </div>
                </div>
            </section>

            <section className={styles.section} aria-labelledby="works-title">
                <div className={styles.heading}>
                    <h2 id="works-title">发现创作者的公开作品</h2>
                    <p>画布、图片与短视频，找一个起点，克隆到自己的画布继续创作</p>
                </div>
                <div className={styles.workTabs} role="tablist" aria-label="作品类型">
                    {workTabs.map((tab) => <button key={tab.value} type="button" role="tab" aria-selected={workType === tab.value} onClick={() => setWorkType(tab.value)}>{tab.label}</button>)}
                </div>
                {works.isPending ? <div className={styles.workGrid} aria-busy="true">{Array.from({ length: 5 }, (_, index) => <span key={index} className={styles.workSkeleton} />)}</div>
                    : works.isError ? <div className={styles.workState}><p>公开作品暂时无法加载</p><button type="button" onClick={() => void works.refetch()}>重新加载</button></div>
                    : items.length ? <div className={styles.workGrid}>
                        {items.map((work) => {
                            const TypeIcon = workTypeIcons[work.type];
                            return <Link key={work.id} href={`/showcase?id=${encodeURIComponent(work.id)}`} className={styles.workCard}>
                                <span className={styles.workCover}>
                                    {work.coverUrl || (work.type === "image" && work.mediaUrl) ? <ControlledImage src={work.coverUrl || work.mediaUrl} thumbnail={640} alt={work.title} />
                                        : work.type === "video" && work.mediaUrl ? <ControlledVideo src={work.mediaUrl} muted playsInline preload="metadata" />
                                        : <Layers size={34} strokeWidth={1.25} aria-hidden="true" />}
                                    <span className={styles.workType}><TypeIcon size={14} aria-hidden="true" /></span>
                                    <span className={styles.workActions}><span className={styles.useButton}>查看</span></span>
                                </span>
                                <span className={styles.workTitle}>{work.title}</span>
                            </Link>;
                        })}
                    </div>
                    : <div className={styles.workState}><p>{workType ? "这个分类还没有公开作品" : "第一件公开作品，等你来发布"}</p><button type="button" onClick={requestLogin}>登录并开始创作</button></div>}
                <Link href="/showcase" className={styles.showMore}>查看更多 <ChevronRight size={18} aria-hidden="true" /></Link>
            </section>

            <footer className={styles.footer}>
                <div className={styles.footerRow}>
                    <nav className={styles.footerLinks} aria-label="页脚链接">
                        <span>隐私政策</span><span>用户协议</span><span>内容政策</span>
                        <button type="button" onClick={() => setContactOpen(true)}>联系我们</button>
                    </nav>
                </div>
                <p className={styles.copyright}>© 枕墨 · 多媒体 AI 创作工作台</p>
            </footer>
            <Modal title="联系我们" open={contactOpen} footer={null} onCancel={() => setContactOpen(false)} centered width={360}>
                {contact.data?.contactQRCodeUrl ? <div className={styles.contactModal}><Image src={contact.data.contactQRCodeUrl} alt="联系二维码" width={240} preview={false} /><p>扫码添加微信，联系枕墨。</p></div> : <p className={styles.contactModal}>联系方式尚未配置，请稍后再试。</p>}
            </Modal>
        </main>
    );
}
