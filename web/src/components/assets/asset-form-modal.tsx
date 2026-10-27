"use client";
import { ControlledAudio, ControlledImage, ControlledVideo } from "@/components/controlled-media";

import { Upload } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Alert, App, Button, Form, Input, Modal, Select, Tag, Typography } from "antd";

import { formatBytes, readFileAsDataUrl } from "@/lib/image-utils";
import { getErrorMessage } from "@/lib/error-message";
import { uploadAssetMediaFile } from "@/services/file-storage";
import { uploadImage } from "@/services/image-storage";
import { useAssetStore, type Asset, type AssetKind, type AudioAsset, type ImageAsset, type VideoAsset } from "@/stores/use-asset-store";
import { useUserStore } from "@/stores/use-user-store";
import { ApiRequestError, isBusinessConflict } from "@/services/api/request";

type AssetFormValues = {
    kind: AssetKind;
    title: string;
    coverUrl: string;
    tags: string[];
    source?: string;
    note?: string;
    content?: string;
};

type ImageDraft = ImageAsset["data"] | null;
type MediaDraft = VideoAsset["data"] | AudioAsset["data"] | null;

type AssetFormModalProps = {
    open: boolean;
    asset?: Asset | null;
    onClose: () => void;
};

export function AssetFormModal({ open, asset = null, onClose }: AssetFormModalProps) {
    const { message, modal } = App.useApp();
    const [form] = Form.useForm<AssetFormValues>();
    const coverInputRef = useRef<HTMLInputElement>(null);
    const imageInputRef = useRef<HTMLInputElement>(null);
    const mediaInputRef = useRef<HTMLInputElement>(null);
    const addAsset = useAssetStore((state) => state.addAsset);
    const updateAsset = useAssetStore((state) => state.updateAsset);
    const [formKind, setFormKind] = useState<AssetKind>("text");
    const [imageDraft, setImageDraft] = useState<ImageDraft>(null);
    const [mediaDraft, setMediaDraft] = useState<MediaDraft>(null);
    const revisionRef = useRef<number | undefined>(undefined);
    const draftSessionRef = useRef(-1);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const remoteChanged = useAssetStore((state) => state.remoteChanged);
    const [conflict, setConflict] = useState(false);
    const coverUrl = Form.useWatch("coverUrl", form) || "";
    const title = Form.useWatch("title", form) || "";
    const tags = Form.useWatch("tags", form) || [];
    const content = Form.useWatch("content", form) || "";

    useLayoutEffect(() => {
        revisionRef.current = useAssetStore.getState().revision;
        draftSessionRef.current = useUserStore.getState().sessionVersion;
        setConflict(false);
        if (!open) return;
        setFormKind(asset?.kind || "text");
        setImageDraft(asset?.kind === "image" ? asset.data : null);
        setMediaDraft(asset?.kind === "video" || asset?.kind === "audio" ? asset.data : null);
        form.setFieldsValue(asset ? {
            kind: asset.kind,
            title: asset.title,
            coverUrl: asset.coverUrl,
            tags: asset.tags || [],
            source: asset.source,
            note: asset.note,
            content: asset.kind === "text" ? asset.data.content : asset.kind === "image" ? asset.data.dataUrl : asset.data.url,
        } : { kind: "text", title: "", coverUrl: "", tags: [], source: "手动添加", note: "", content: "" });
    }, [asset, form, open]);

    useEffect(() => {
        if (!open) return;
        useAssetStore.setState((state) => ({ editingCount: state.editingCount + 1 }));
        return () => { useAssetStore.setState((state) => ({ editingCount: Math.max(0, state.editingCount - 1) })); };
    }, [open]);

    const refreshAssets = () => modal.confirm({
        title: "刷新素材并放弃当前草稿？",
        content: "当前未保存的表单将被丢弃，刷新后请重新打开素材编辑。",
        okText: "放弃草稿并刷新",
        cancelText: "保留草稿",
        onOk: async () => {
            const { token, user } = useUserStore.getState();
            if (!token || !user?.id) return;
            const count = useAssetStore.getState().editingCount;
            useAssetStore.setState({ editingCount: 0 });
            try {
                await useAssetStore.getState().hydrateAccountAssets(token, user.id);
                onClose();
            } finally {
                if (useUserStore.getState().token === token) useAssetStore.setState({ editingCount: count });
            }
        },
    });
    const saveAsset = async () => {
        const values = await form.validateFields();
        if (draftSessionRef.current !== useUserStore.getState().sessionVersion) throw new Error("登录状态已变化，请关闭表单后重新操作");
        if (revisionRef.current === undefined) throw new ApiRequestError("缺少素材版本，请刷新后重试", 428, 428, null);
        const base = {
            title: values.title.trim(),
            coverUrl: values.coverUrl?.trim() || (values.kind === "image" && imageDraft ? imageDraft.dataUrl : ""),
            tags: values.tags || [],
            source: values.source?.trim(),
            note: values.note?.trim(),
            metadata: asset?.metadata || { source: "manual" },
        };

        if (values.kind === "text") {
            const nextAsset = { ...base, kind: "text" as const, data: { content: (values.content || "").trim() } };
            await (asset ? updateAsset(asset.id, nextAsset, revisionRef.current) : addAsset(nextAsset, revisionRef.current));
        } else if (values.kind === "image") {
            const url = (values.content || "").trim();
            if (!imageDraft && !url) {
                message.error("请选择图片文件或填写图片 URL");
                return;
            }
            const data = imageDraft || { dataUrl: url, width: 0, height: 0, bytes: 0, mimeType: "image/*" };
            const nextAsset = { ...base, coverUrl: base.coverUrl || data.dataUrl, kind: "image" as const, data };
            await (asset ? updateAsset(asset.id, nextAsset, revisionRef.current) : addAsset(nextAsset, revisionRef.current));
        } else if (values.kind === "video") {
            const url = (values.content || "").trim();
            if (!mediaDraft && !url) {
                message.error("请选择视频文件或填写视频 URL");
                return;
            }
            const data = (mediaDraft as VideoAsset["data"] | null) || { url, width: 0, height: 0, bytes: 0, mimeType: "video/mp4" };
            const nextAsset = { ...base, kind: "video" as const, data };
            await (asset ? updateAsset(asset.id, nextAsset, revisionRef.current) : addAsset(nextAsset, revisionRef.current));
        } else {
            const url = (values.content || "").trim();
            if (!mediaDraft && !url) {
                message.error("请选择音频文件或填写音频 URL");
                return;
            }
            const data = (mediaDraft as AudioAsset["data"] | null) || { url, mimeType: "audio/mpeg" };
            const nextAsset = { ...base, kind: "audio" as const, data };
            await (asset ? updateAsset(asset.id, nextAsset, revisionRef.current) : addAsset(nextAsset, revisionRef.current));
        }

        message.success(asset ? "素材已更新" : "素材已保存");
        onClose();
    };

    const readCoverFile = async (file?: File) => {
        if (!file) return;
        const dataUrl = await readFileAsDataUrl(file);
        if (useUserStore.getState().sessionVersion !== sessionVersion) return;
        form.setFieldValue("coverUrl", dataUrl);
    };

    const readImageFile = async (file?: File) => {
        if (!file || !file.type.startsWith("image/")) return;
        const image = await uploadImage(file);
        if (useUserStore.getState().sessionVersion !== sessionVersion) return;
        const draft = { dataUrl: image.url, storageKey: image.storageKey, width: image.width, height: image.height, bytes: image.bytes, mimeType: image.mimeType };
        setImageDraft(draft);
        form.setFieldValue("content", draft.dataUrl);
        if (!form.getFieldValue("coverUrl")) form.setFieldValue("coverUrl", draft.dataUrl);
        if (!form.getFieldValue("title")) form.setFieldValue("title", file.name);
    };

    const readMediaFile = async (file?: File) => {
        if (!file) return;
        if (formKind === "video" && !file.type.startsWith("video/")) return;
        if (formKind === "audio" && !file.type.startsWith("audio/") && !/\.(mp3|wav)$/i.test(file.name)) return;
        const media = await uploadAssetMediaFile(file, formKind === "audio" ? "asset-audio" : "asset-video");
        if (useUserStore.getState().sessionVersion !== sessionVersion) return;
        const draft = formKind === "audio" ? { url: media.url, storageKey: media.storageKey, bytes: media.bytes, mimeType: media.mimeType } : { url: media.url, storageKey: media.storageKey, width: media.width || 0, height: media.height || 0, bytes: media.bytes, mimeType: media.mimeType };
        setMediaDraft(draft);
        form.setFieldValue("content", media.url);
        if (!form.getFieldValue("title")) form.setFieldValue("title", file.name);
    };

    return (
            <Modal title={asset ? "编辑素材" : "新增素材"} open={open} width={920} centered onCancel={onClose} onOk={() => saveAsset().catch((error) => { if (useUserStore.getState().sessionVersion !== sessionVersion) return; if (isBusinessConflict(error)) setConflict(true); message.error(isBusinessConflict(error) ? "素材已在其他窗口更新或缺少版本，草稿已保留，请刷新后重新编辑" : getErrorMessage(error, "保存素材失败")); })} okText="保存素材" cancelText="取消" okButtonProps={{ className: "!h-10 !rounded-lg !px-5" }} cancelButtonProps={{ type: "text", className: "!h-10 !rounded-lg !px-4" }} destroyOnHidden styles={{ body: { maxHeight: "calc(100dvh - 240px)", overflowY: "auto" }, footer: { marginTop: 20, paddingTop: 16, borderTop: "1px solid var(--border)" } }}>
                {remoteChanged || conflict || draftSessionRef.current !== sessionVersion ? <Alert type="warning" showIcon className="mb-4" title="素材或登录状态已更新，当前草稿已保留" action={<Button onClick={refreshAssets}>刷新并放弃草稿</Button>} /> : null}
                <div className="grid items-start gap-8 pt-4 lg:grid-cols-[minmax(0,1fr)_280px]">
                    <Form form={form} size="large" className="min-w-0 [&_.ant-form-item]:!mb-5 [&_.ant-form-item-label]:!pb-2" layout="vertical" requiredMark={false} initialValues={{ kind: "text", tags: [] }}>
                        <Form.Item name="kind" label="类型">
                            <Select
                                options={[
                                    { label: "文本", value: "text" },
                                    { label: "图片", value: "image" },
                                    { label: "视频", value: "video" },
                                    { label: "音频", value: "audio" },
                                ]}
                                onChange={(value) => {
                                    setFormKind(value);
                                    setImageDraft(null);
                                    setMediaDraft(null);
                                    form.setFieldValue("content", "");
                                }}
                            />
                        </Form.Item>
                        <Form.Item name="title" label="标题" rules={[{ required: true, message: "请输入标题" }]}>
                            <Input placeholder="给素材起一个容易检索的名字" />
                        </Form.Item>
                        <Form.Item label="封面 URL">
                            <div className="flex items-start gap-2">
                                <Form.Item name="coverUrl" noStyle><Input placeholder="可粘贴图片 URL，也可以上传本地封面" /></Form.Item>
                                <Button className="shrink-0 !rounded-lg" icon={<Upload className="size-4" />} onClick={() => coverInputRef.current?.click()}>上传封面</Button>
                            </div>
                        </Form.Item>
                        <Form.Item name="tags" label="标签">
                            <Select mode="tags" tokenSeparators={[",", "，"]} placeholder="输入标签后回车" />
                        </Form.Item>
                        <div className="grid gap-4 sm:grid-cols-2">
                            <Form.Item name="source" label="来源">
                                <Input placeholder="手动添加 / 画布 / 提示词库" />
                            </Form.Item>
                            <Form.Item name="note" label="备注">
                                <Input placeholder="可选" />
                            </Form.Item>
                        </div>
                        {formKind === "text" ? (
                            <Form.Item name="content" label="文本内容" rules={[{ required: true, message: "请输入文本内容" }]}>
                                <Input.TextArea rows={8} placeholder="保存提示词、说明文案、参考描述等文本素材" />
                            </Form.Item>
                        ) : (
                            <Form.Item label={formKind === "image" ? "图片内容" : formKind === "video" ? "视频内容" : "音频内容"} required>
                                <div className="space-y-3 rounded-xl bg-muted p-4">
                                    <Button block className="!h-11 !rounded-lg !shadow-none" icon={<Upload className="size-4" />} onClick={() => (formKind === "image" ? imageInputRef.current?.click() : mediaInputRef.current?.click())}>
                                        {formKind === "image" ? "选择图片" : formKind === "video" ? "选择视频" : "选择音频"}
                                    </Button>
                                    <Form.Item name="content" noStyle><Input placeholder={formKind === "image" ? "或粘贴图片 URL" : formKind === "video" ? "或粘贴视频 URL" : "或粘贴音频 URL"} /></Form.Item>
                                    <div>
                                        {formKind === "image" && imageDraft ? (
                                            <Typography.Text type="secondary" className="text-xs">
                                                {imageDraft.width}x{imageDraft.height} · {formatBytes(imageDraft.bytes)}
                                            </Typography.Text>
                                        ) : (formKind === "video" || formKind === "audio") && mediaDraft ? (
                                            <Typography.Text type="secondary" className="text-xs">
                                                {"width" in mediaDraft ? `${mediaDraft.width}x${mediaDraft.height} · ` : ""}{typeof mediaDraft.bytes === "number" ? formatBytes(mediaDraft.bytes) : ""} · {mediaDraft.mimeType}
                                            </Typography.Text>
                                        ) : (
                                            <Typography.Text type="secondary" className="text-xs">
                                                未选择文件
                                            </Typography.Text>
                                        )}
                                    </div>
                                </div>
                            </Form.Item>
                        )}
                    </Form>
                    <div className="min-w-0 space-y-3 lg:sticky lg:top-0">
                        <Typography.Text strong>预览</Typography.Text>
                        <div className="overflow-hidden rounded-xl border border-border bg-card">
                            {coverUrl || imageDraft?.dataUrl ? (
                                <ControlledImage thumbnail={640} src={coverUrl || imageDraft?.dataUrl} alt="" className="aspect-[4/3] w-full object-cover" />
                            ) : formKind === "video" && (mediaDraft?.url || content) ? (
                                <ControlledVideo src={mediaDraft?.url || content} className="aspect-[4/3] w-full bg-black object-contain" controls />
                            ) : formKind === "audio" && (mediaDraft?.url || content) ? (
                                <div className="flex aspect-[4/3] items-center justify-center bg-muted p-5"><ControlledAudio src={mediaDraft?.url || content} controls className="w-full" /></div>
                            ) : (
                                <div className="flex aspect-[4/3] items-center justify-center bg-muted p-5 text-center text-sm text-muted-foreground">{content || "暂无封面"}</div>
                            )}
                            <div className="p-4">
                                <Typography.Text strong ellipsis className="block">
                                    {title || "未命名素材"}
                                </Typography.Text>
                                <div className="mt-2 flex flex-wrap gap-1.5">
                                    {tags.length ? (
                                        tags.map((tag) => (
                                            <Tag key={tag} className="m-0">
                                                {tag}
                                            </Tag>
                                        ))
                                    ) : (
                                        <Tag className="m-0">未打标签</Tag>
                                    )}
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
                <input
                    ref={coverInputRef}
                    type="file"
                    accept="image/*"
                    className="hidden"
                    onChange={(event) => {
                        void readCoverFile(event.target.files?.[0]);
                        event.target.value = "";
                    }}
                />
                <input
                    ref={imageInputRef}
                    type="file"
                    accept="image/*"
                    className="hidden"
                    onChange={(event) => {
                        void readImageFile(event.target.files?.[0]);
                        event.target.value = "";
                    }}
                />
                <input
                    ref={mediaInputRef}
                    type="file"
                    accept={formKind === "audio" ? "audio/mpeg,audio/wav,audio/x-wav,.mp3,.wav" : "video/*"}
                    className="hidden"
                    onChange={(event) => {
                        void readMediaFile(event.target.files?.[0]);
                        event.target.value = "";
                    }}
                />
            </Modal>

    );
}
