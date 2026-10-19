"use client";

import { useEffect, useRef, useState } from "react";
import { App, Button, Input, Modal, Select } from "antd";
import { CloudUpload, ImagePlus, ShieldCheck } from "lucide-react";
import { useCanvasStore } from "@/app/(user)/canvas/stores/use-canvas-store";
import { getWorkspacePopupContainer } from "@/components/layout/workspace-page";
import { getErrorMessage } from "@/lib/error-message";
import { storageMediaId } from "@/lib/storage-media";
import { isCurrentUserSession } from "@/lib/user-scoped-storage";
import { publishShowcase } from "@/services/api/showcase";
import type { PublishShowcaseInput, ShowcaseDetail, ShowcaseType } from "@/services/api/showcase";
import { uploadServerStorageObject } from "@/services/image-storage";
import { useUserStore } from "@/stores/use-user-store";
import styles from "../showcase.module.css";

const rasterTypes: Record<string, true> = { "image/jpeg": true, "image/png": true, "image/webp": true, "image/gif": true, "image/avif": true, "image/bmp": true };

async function readPublishMediaSize(file: File, type: "image" | "video") {
    const source = URL.createObjectURL(file);
    const media = type === "image" ? new Image() : document.createElement("video");
    let timer: number | undefined;
    try {
        if (media instanceof HTMLVideoElement) media.preload = "metadata";
        await new Promise<void>((resolve, reject) => {
            const error = new Error("无法读取媒体原始尺寸，请选择浏览器支持的图片或视频文件");
            timer = window.setTimeout(() => reject(error), 15_000);
            media.addEventListener(type === "image" ? "load" : "loadedmetadata", () => resolve(), { once: true });
            media.addEventListener("error", () => reject(error), { once: true });
            media.src = source;
        });
        const width = media instanceof HTMLImageElement ? media.naturalWidth : media.videoWidth;
        const height = media instanceof HTMLImageElement ? media.naturalHeight : media.videoHeight;
        if (!width || !height) throw new Error("媒体缺少有效尺寸，请重新导出并上传");
        return { width, height };
    } finally {
        window.clearTimeout(timer);
        media.removeAttribute("src");
        if (media instanceof HTMLVideoElement) media.load();
        URL.revokeObjectURL(source);
    }
}
export function PublishShowcaseDialog({ onClose, onPublished }: { onClose: () => void; onPublished: (work: ShowcaseDetail) => void }) {
    const { message } = App.useApp();
    const projects = useCanvasStore((state) => state.projects);
    const hydrated = useCanvasStore((state) => state.hydrated);
    const syncEnabled = useCanvasStore((state) => state.syncEnabled);
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const [type, setType] = useState<ShowcaseType>("canvas");
    const [title, setTitle] = useState("");
    const [description, setDescription] = useState("");
    const [projectId, setProjectId] = useState<string>();
    const [file, setFile] = useState<File | null>(null);
    const [cover, setCover] = useState<File | null>(null);
    const [busy, setBusy] = useState(false);
    const [stage, setStage] = useState("");
    const formRef = useRef<HTMLFormElement>(null);
    const mediaInput = useRef<HTMLInputElement>(null);
    const coverInput = useRef<HTMLInputElement>(null);
    const active = useRef(true);
    const pending = useRef(false);
    const initialSession = useRef({ token, userId, sessionVersion });
    const ownProjects = projects.filter((project) => !project.localOnly);

    useEffect(() => {
        active.current = true;
        return () => { active.current = false; };
    }, []);
    useEffect(() => {
        const initial = initialSession.current;
        if (initial.token !== token || initial.userId !== userId || initial.sessionVersion !== sessionVersion) {
            active.current = false;
            onClose();
        }
    }, [onClose, token, userId, sessionVersion]);

    const submit = async () => {
        if (pending.current) return;
        const account = useUserStore.getState();
        if (!account.token || !account.user?.id) { onClose(); account.requestLogin(); return; }
        const session = initialSession.current;
        if (account.token !== session.token || account.user.id !== session.userId || account.sessionVersion !== session.sessionVersion) { onClose(); return; }
        const current = () => active.current && isCurrentUserSession(session.token, session.userId || "") && useUserStore.getState().sessionVersion === session.sessionVersion;
        pending.current = true;
        setBusy(true);
        try {
            const input: PublishShowcaseInput = { title: title.trim(), description: description.trim(), type };
            if (!input.title) throw new Error("请输入作品标题");
            if (type === "canvas") {
                if (!projectId || !hydrated || !syncEnabled) throw new Error("请先启用云同步，并选择已保存的自己的画布");
                setStage("正在保存画布最新修改…");
                const saved = await useCanvasStore.getState().flushProjectSave(projectId);
                if (!current()) return;
                if (!saved || saved.localOnly || !saved.flowId) throw new Error("画布尚未保存到服务器，请等待云同步完成后重试");
                input.projectId = saved.id;
            } else {
                if (!file) throw new Error(type === "image" ? "请选择图片文件" : "请选择短视频文件");
                if (type === "image" ? !rasterTypes[file.type] : !file.type.startsWith("video/")) throw new Error("文件类型不匹配；图片仅支持安全的位图格式，不支持 SVG");
                setStage("正在读取媒体原始尺寸…");
                Object.assign(input, await readPublishMediaSize(file, type));
                if (!current()) return;
                setStage("正在上传作品媒体…");
                if (!current()) return;
                const uploaded = await uploadServerStorageObject(file, file.name, type);
                if (!current()) return;
                input.objectId = storageMediaId(uploaded.storageKey);
                if (!input.objectId) throw new Error("媒体未保存到服务端对象存储，请重新上传");
            }
            if (cover) {
                if (!rasterTypes[cover.type]) throw new Error("封面仅支持安全的位图格式，不支持 SVG");
                setStage("正在上传封面…");
                if (!current()) return;
                const uploaded = await uploadServerStorageObject(cover, cover.name, "image");
                if (!current()) return;
                input.coverObjectId = storageMediaId(uploaded.storageKey);
                if (!input.coverObjectId) throw new Error("封面未保存到服务端对象存储");
            }
            if (!current()) return;
            setStage("正在生成公开快照…");
            const work = await publishShowcase(input, session.token);
            if (!current()) return;
            message.success("作品已发布为公开快照");
            onPublished(work);
        } catch (error) {
            if (current()) message.error(getErrorMessage(error, "发布失败，请稍后重试"));
        } finally {
            pending.current = false;
            if (active.current) { setBusy(false); setStage(""); }
        }
    };

    return <Modal title="发布作品" open centered width={600} destroyOnHidden getContainer={getWorkspacePopupContainer} onCancel={() => { active.current = false; onClose(); }} onOk={() => formRef.current?.requestSubmit()} okText={busy ? "正在发布" : "发布公开快照"} cancelText="取消" confirmLoading={busy} okButtonProps={{ disabled: type === "canvas" && (!hydrated || !syncEnabled || !projectId) }}>
        <form ref={formRef} className={styles.publishForm} onSubmit={(event) => { event.preventDefault(); void submit(); }}>
            <div className={styles.publishNotice}><ShieldCheck size={19} className="shrink-0" aria-hidden /><p>发布后，所有人都可以查看和克隆这份画布快照及其中的媒体。聊天记录、密钥和私人运行信息不会公开；后续修改不会自动更新作品。请仅发布你有权公开的内容，发布后可随时下架。</p></div>
            <div role="group" aria-label="发布类型" className={styles.tabs}>
                {([ ["canvas", "我的画布"], ["image", "图片"], ["video", "短视频"] ] as const).map(([value, label]) => <button key={value} type="button" disabled={busy} aria-pressed={type === value} onClick={() => { setType(value); setFile(null); }}>{label}</button>)}
            </div>
            {type === "canvas" ? <div className={styles.field}>
                <label htmlFor="showcase-project">选择自己的画布</label>
                <Select id="showcase-project" aria-label="选择自己的画布" placeholder={hydrated ? "选择要发布的画布" : "正在加载画布…"} loading={!hydrated} value={projectId} disabled={busy || !hydrated || !syncEnabled} showSearch={{ optionFilterProp: "label" }} options={ownProjects.map((project) => ({ label: project.title, value: project.id }))} onChange={(id) => { setProjectId(id); if (!title.trim()) setTitle(ownProjects.find((project) => project.id === id)?.title || ""); }} notFoundContent="还没有可发布的画布" />
                <p className={styles.hint}>{!syncEnabled ? "画布发布需要先在用户设置中启用服务端数据同步，确保发布的是最新保存版本。" : "发布前会先保存画布的最新修改，本地冲突副本不能直接发布。"}</p>
            </div> : <div className={styles.field}>
                <label>{type === "image" ? "作品图片" : "作品短视频"}</label>
                <input ref={mediaInput} type="file" hidden accept={type === "image" ? "image/jpeg,image/png,image/webp,image/gif,image/avif,image/bmp" : "video/*"} onChange={(event) => { const selected = event.target.files?.[0]; event.target.value = ""; if (selected) { setFile(selected); if (!title.trim()) setTitle(selected.name.replace(/\.[^.]+$/, "")); } }} />
                <Button disabled={busy} icon={<CloudUpload size={16} aria-hidden />} onClick={() => mediaInput.current?.click()}>{file ? "重新选择文件" : type === "image" ? "选择图片" : "选择短视频"}</Button>
                {file ? <p className={styles.hint}>{file.name} · {(file.size / 1024 / 1024).toFixed(1)} MB</p> : null}
                <p className={styles.hint}>文件通过当前账号的服务端存储上传，发布时会创建独立的媒体画布快照。</p>
            </div>}
            <div className={styles.field}><label htmlFor="showcase-title">作品标题</label><Input id="showcase-title" required maxLength={120} value={title} disabled={busy} placeholder="给作品起一个名字" onChange={(event) => setTitle(event.target.value)} /></div>
            <div className={styles.field}><label htmlFor="showcase-description">作品介绍 <span className={styles.hint}>（可选）</span></label><Input.TextArea id="showcase-description" maxLength={2000} rows={3} value={description} disabled={busy} placeholder="分享你的创作思路" onChange={(event) => setDescription(event.target.value)} /></div>
            <div className={styles.field}>
                <label>作品封面 <span className={styles.hint}>（可选）</span></label>
                <input ref={coverInput} hidden type="file" accept="image/jpeg,image/png,image/webp,image/gif,image/avif,image/bmp" onChange={(event) => { const selected = event.target.files?.[0]; event.target.value = ""; if (selected) setCover(selected); }} />
                <div className="flex flex-wrap gap-2"><Button disabled={busy} icon={<ImagePlus size={16} aria-hidden />} onClick={() => coverInput.current?.click()}>{cover ? "更换封面" : "选择封面图片"}</Button>{cover ? <Button type="text" disabled={busy} onClick={() => setCover(null)}>移除</Button> : null}</div>
                <p className={styles.hint}>{cover ? cover.name : "未指定时优先使用作品中的图片；没有图片的画布会显示画布图标。"}</p>
            </div>
            {busy ? <p role="status" className={styles.hint}>{stage} 关闭窗口将停止后续操作，已提交的发布请求可能仍会完成。</p> : null}
        </form>
    </Modal>;
}
