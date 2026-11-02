"use client";

import { useEffect, useMemo, useState } from "react";
import { App, Button, Input, Modal, Segmented, Switch, Tag } from "antd";
import { Aperture, ArrowRight, Camera, Film, Search, Sparkles, Upload, X } from "lucide-react";
import { useRouter, useSearchParams } from "next/navigation";
import { nanoid } from "nanoid";

import { ControlledImage } from "@/components/controlled-media";
import { PageHeader } from "@/components/layout/workspace-page";
import { getErrorMessage } from "@/lib/error-message";
import { uploadImage } from "@/services/image-storage";
import { useUserStore } from "@/stores/use-user-store";

import { buildTechniquePrompt, techniquePromptExample, TECHNIQUE_LAUNCH_KEY, type TechniqueControls } from "./technique-launch";
import { techniqueById, techniqueCategories, techniques, type Technique, type TechniqueCategory, type TechniqueMedium } from "./techniques-data";
import styles from "./techniques.module.css";

const defaultControls: TechniqueControls = { preserveSubject: true, preserveComposition: true, lightOnly: false };

export default function TechniquesPage() {
    const { message } = App.useApp();
    const router = useRouter();
    const techniqueId = useSearchParams().get("id");
    const [keyword, setKeyword] = useState("");
    const [category, setCategory] = useState<TechniqueCategory | "全部">("全部");
    const [selected, setSelected] = useState<Technique | null>(null);
    const medium: TechniqueMedium = selected?.video ? "video" : "image";
    const [language, setLanguage] = useState<"zh" | "en">("zh");
    const [controls, setControls] = useState(defaultControls);
    const [prompt, setPrompt] = useState("");
    const [file, setFile] = useState<File | null>(null);
    const [previewUrl, setPreviewUrl] = useState("");
    const [busy, setBusy] = useState(false);

    useEffect(() => {
        if (techniqueId) setSelected(techniqueById(techniqueId) || null);
    }, [techniqueId]);

    useEffect(() => {
        if (!file) return setPreviewUrl("");
        const url = URL.createObjectURL(file);
        setPreviewUrl(url);
        return () => URL.revokeObjectURL(url);
    }, [file]);

    useEffect(() => {
        if (!selected) return;
        setLanguage("zh");
        setControls(defaultControls);
        setPrompt("");
        setFile(null);
    }, [selected?.id]);

    const filtered = useMemo(() => techniques.filter((item) => {
        const matchesCategory = category === "全部" || item.category === category;
        const query = keyword.trim().toLocaleLowerCase();
        const matchesKeyword = !query || `${item.title} ${item.englishTitle} ${item.category} ${item.summary} ${item.description} ${item.promptSuggestion}`.toLocaleLowerCase().includes(query);
        return matchesCategory && matchesKeyword;
    }), [category, keyword]);
    const example = selected ? techniquePromptExample(selected, language) : "";
    const finalPrompt = selected ? buildTechniquePrompt(prompt, controls,
        { medium, language, hasReference: Boolean(file) }) : "";

    const startCreation = async () => {
        if (!selected || !prompt.trim() || busy) return;
        const session = useUserStore.getState();
        if (!session.token || !session.user?.id) return session.requestLogin();
        setBusy(true);
        try {
            const image = file ? await uploadImage(file) : null;
            const current = useUserStore.getState();
            if (current.token !== session.token || current.user?.id !== session.user.id || current.sessionVersion !== session.sessionVersion) throw new Error("登录状态已变化，请重新上传照片");
            sessionStorage.setItem(TECHNIQUE_LAUNCH_KEY, JSON.stringify({
                version: 1,
                createdAt: Date.now(),
                userId: session.user.id,
                techniqueId: selected.id,
                techniqueTitle: selected.title,
                medium,
                prompt: finalPrompt,
                controls,
                reference: image && file ? { id: nanoid(), name: file.name, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey } : undefined,
            }));
            setSelected(null);
            router.push(medium === "image" ? "/image?from=techniques" : "/video?from=techniques");
        } catch (error) {
            console.error("准备创作失败", error);
            message.error(getErrorMessage(error, "准备创作失败，请稍后重试"));
        } finally {
            setBusy(false);
        }
    };

    return (
        <main className="h-full min-h-0 overflow-y-auto">
            <div className="mx-auto w-full max-w-[1760px] space-y-5 px-5 pb-12 min-[721px]:px-10">
                <PageHeader title="技法库" meta={`${filtered.length} 项技法`} />
                <section className={styles.hero}>
                    <div>
                        <p className={styles.eyebrow}><Aperture size={14} /> CREATIVE TECHNIQUES</p>
                        <h2>把技法，变成下一张画面的灵感</h2>
                        <p>探索镜头、构图、光线与叙事方法；上传照片后，在现有生图或视频工作台继续创作。</p>
                    </div>
                    <div className={styles.heroBadge}><span>150</span><small>技法索引</small></div>
                </section>
                <section className="space-y-4" aria-label="搜索与分类">
                    <div className={styles.toolbar}>
                        <Input allowClear value={keyword} onChange={(event) => setKeyword(event.target.value)} prefix={<Search size={16} className="text-muted-foreground" />} placeholder="搜索中英文技法名称或分类" aria-label="搜索技法" />
                        <div className={styles.categories} role="group" aria-label="技法分类">
                            {["全部", ...techniqueCategories].map((item) => <button key={item} type="button" aria-pressed={category === item} onClick={() => setCategory(item as TechniqueCategory | "全部")}>{item}<span>{item === "全部" ? techniques.length : techniques.filter((technique) => technique.category === item).length}</span></button>)}
                        </div>
                    </div>
                    {filtered.length ? <div className={styles.grid}>
                        {filtered.map((technique, index) => <button key={technique.id} type="button" className={styles.card} onClick={() => setSelected(technique)}>
                            <span className={styles.art}>
                                <img src={technique.thumbnail} alt="" loading="lazy" decoding="async" />
                                <span className={styles.artIndex}>{String(index + 1).padStart(3, "0")} / TECHNIQUE</span>
                                <span className={styles.artLabel}>{technique.sample}</span>
                            </span>
                            <span className={styles.cardBody}>
                                <span className={styles.cardHeading}><span><Tag className="!m-0">{technique.category}</Tag></span><ArrowRight size={16} /></span>
                                <strong>{technique.title}</strong>
                                <span className={styles.englishTitle}>{technique.englishTitle}</span>
                                <span className={styles.summary}>{technique.summary}</span>
                                <span className={styles.cardFooter}>{technique.media.includes("image") ? <span><Camera size={13} />图片</span> : null}{technique.media.includes("video") ? <span><Film size={13} />视频</span> : null}<span className={styles.tryLabel}>查看并试用 <ArrowRight size={13} /></span></span>
                            </span>
                        </button>)}
                    </div> : <div className={styles.empty}>没有找到匹配的技法，试试其他关键词或分类。</div>}
                </section>
            </div>

            <Modal open={Boolean(selected)} onCancel={() => !busy && setSelected(null)} footer={null} width="min(900px, calc(100vw - 24px))" destroyOnHidden title={selected ? <div className="flex items-center gap-2"><Aperture size={17} />{selected.title}<Tag>{selected.category}</Tag></div> : null}>
                {selected ? <div className={styles.studio}>
                    <div className={styles.studioIntro}>
                        <div className={styles.studioArt}>
                            {selected.video ? <video
                                key={selected.id}
                                src={selected.video}
                                poster={selected.thumbnail}
                                controls
                                playsInline
                                preload="none"
                                aria-label={`${selected.title}效果演示`}
                                onError={() => message.error("效果视频加载失败，请关闭详情后重试")}
                            /> : <img src={selected.thumbnail} alt={`${selected.title}效果示例`} />}
                        </div>
                        <p>{selected.description}</p>
                    </div>
                    <div className={styles.studioForm}>
                        <section className={styles.formSection}>
                            <div className="flex flex-wrap items-center justify-between gap-2">
                                <h3>提示词示例</h3>
                                <Segmented aria-label="提示词语言" value={language}
                                    onChange={(value) => setLanguage(value as "zh" | "en")}
                                    options={[{ value: "zh", label: "中文" }, { value: "en", label: "英文" }]} />
                            </div>
                            <p className="m-0 whitespace-pre-wrap text-sm leading-relaxed">{example}</p>
                            <Button onClick={() => setPrompt(example)}>应用</Button>
                            <Input.TextArea aria-label="生成提示词" value={prompt}
                                onChange={(event) => setPrompt(event.target.value)}
                                autoSize={{ minRows: 4, maxRows: 10 }} maxLength={4000}
                                placeholder="点击应用填入示例，或输入自己的提示词" />
                        </section>
                        <section className={styles.formSection}>
                            <h3>参考照片（可选）</h3>
                            {file && previewUrl ? <div className={styles.photoPreview}><ControlledImage src={previewUrl} alt={file.name} /><button type="button" aria-label="移除照片" onClick={() => setFile(null)}><X size={16} /></button><span>{file.name}</span></div> : <label className={styles.upload}>
                                <Upload size={20} /><strong>选择照片</strong><span>PNG、JPG 或 WebP，最大 30 MB；仅在开始创作时上传</span>
                                <input type="file" accept="image/*" onChange={(event) => { const next = event.target.files?.[0] || null; if (next && next.size > 30 * 1024 * 1024) { message.warning("照片不能超过 30 MB"); event.target.value = ""; return; } setFile(next); event.target.value = ""; }} />
                            </label>}
                            <p className={styles.privacy}>照片将用于本次生成并按工作台规则进入生成记录；上传前请确保你有权使用该图片。</p>
                        </section>
                        {file ? <section className={styles.formSection}>
                            <h3>控制改动范围</h3>
                            <label className={styles.switchRow}><span><strong>保留主体</strong><small>尽量维持人物、物件及其外观</small></span><Switch checked={controls.preserveSubject} onChange={(checked) => setControls((value) => ({ ...value, preserveSubject: checked }))} /></label>
                            <label className={styles.switchRow}><span><strong>保留构图</strong><small>维持原取景和主体位置</small></span><Switch checked={controls.preserveComposition} onChange={(checked) => setControls((value) => ({ ...value, preserveComposition: checked }))} /></label>
                            <label className={styles.switchRow}><span><strong>只改光线</strong><small>不改变主体、场景内容与构图</small></span><Switch checked={controls.lightOnly} onChange={(checked) => setControls((value) => ({ ...value, lightOnly: checked, ...(checked ? { preserveSubject: true, preserveComposition: true } : {}) }))} /></label>
                        </section> : null}
                        <Button type="primary" size="large" block loading={busy} disabled={!prompt.trim()} icon={<Sparkles size={16} />} onClick={() => void startCreation()}>
                            {medium === "video" ? "生成视频" : "生成图片"} <ArrowRight size={16} />
                        </Button>
                        <p className={styles.handoff}>将提示词和可选参考图带入{medium === "image" ? "生图" : "视频"}工作台，确认模型与参数后点击“开始生成”。不会自动提交或扣费。</p>
                    </div>
                </div> : null}
            </Modal>
        </main>
    );
}
