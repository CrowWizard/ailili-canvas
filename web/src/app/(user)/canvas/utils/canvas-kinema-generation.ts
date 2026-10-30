import type { AiConfig } from "@/stores/use-config-store";
import type { ReferenceImage } from "@/types/image";
import { imageToDataUrl, uploadImage } from "@/services/image-storage";
import { useUserStore } from "@/stores/use-user-store";
import { StaleSessionError } from "@/lib/auth-required";
import type { CanvasNodeData, CanvasNodeMetadata } from "../types";
import { compileImagePrompt, IMAGE_PROMPT_VERSION, imagePromptAspect, imagePromptSemanticText, imagePromptTemplate, parseImagePromptResponse } from "./canvas-kinema-prompt";

/** Prepare the actual ordered media and prompt together, so reference declarations cannot drift from attachments. */
export async function prepareKinemaImageGeneration(node: CanvasNodeData, nodes: CanvasNodeData[], prompt: string, references: ReferenceImage[], config: AiConfig) {
    const metadata = node.metadata;
    if (!metadata?.imagePromptKind || !metadata.imagePromptDraft) throw new Error("请先在提示词助手中填写并应用该类型的信息");
    const kind = metadata.imagePromptKind;
    if (metadata.imagePromptDraft.kind !== kind) throw new Error("图片类型与提示词草稿不一致，请重新应用提示词");
    const session = useUserStore.getState();
    const assertSession = () => {
        const current = useUserStore.getState();
        if (session.sessionVersion !== current.sessionVersion || session.user?.id !== current.user?.id || session.token !== current.token) throw new StaleSessionError();
    };
    const draft = parseImagePromptResponse(JSON.stringify(metadata.imagePromptDraft), kind);
    // Direct edits are extra author instructions, never another copy of compiled rules.
    const authorPrompt = metadata.imagePromptDraftPrompt ?? imagePromptSemanticText(draft);
    if (prompt.trim() !== authorPrompt.trim()) draft.creativeNotes = [draft.creativeNotes, `当前补充要求：${prompt.trim()}`].filter(Boolean).join("；");
    const template = imagePromptTemplate(kind);
    const templateIds = metadata.imagePromptTemplateIds || draft.templateIds || [];
    if (templateIds.some((id) => id !== template?.id)) throw new Error("该图片类型的版式模板不可用，请重新导入模板");
    let orderedReferences = [...references];
    if (kind === "topview") {
        const base = nodes.find((item) => item.id === metadata.sceneBaseNodeId);
        if (!base?.metadata?.content || base.metadata.status !== "success") throw new Error("请先生成或选择已完成的场景基准图");
        const reference: ReferenceImage = { id: base.id, name: base.title, type: base.metadata.mimeType || "image/png", dataUrl: base.metadata.content, storageKey: base.metadata.storageKey };
        orderedReferences = [{ ...reference, dataUrl: await imageToDataUrl(reference) }];
    }
    const hasTemplate = Boolean(template && templateIds.includes(template.id));
    if (hasTemplate && template) {
        const response = await fetch(template.url);
        if (!response.ok) throw new Error("读取版式蓝图失败，请重新导入模板");
        const uploaded = await uploadImage(await response.blob());
        assertSession();
        const reference: ReferenceImage = { id: template.id, name: template.label, type: uploaded.mimeType || "image/png", dataUrl: uploaded.url, storageKey: uploaded.storageKey };
        orderedReferences.unshift({ ...reference, dataUrl: await imageToDataUrl(reference) });
    }
    assertSession();
    const referenceRoles = orderedReferences.map((reference, index) => {
        const source = nodes.find((item) => item.id === reference.id);
        const role = source?.metadata?.imagePromptKind;
        return { label: `@图片${index + 1}`, role: hasTemplate && index === 0 ? "版式样板，仅取布局" : role === "character" ? "角色外观、服装与身份" : role === "prop" ? "道具造型、结构与材质" : role === "topview" ? "空间布局，不取俯视视角与图纸线条" : role === "scene" ? "场景空间、陈设与光线" : "主体外观与视觉细节，不复制设定表版式" };
    });
    const compiled = compileImagePrompt(draft, { includeTypeRules: metadata.imagePromptRulesEnabled !== false, hasTemplate, hasSceneReference: kind === "topview" && orderedReferences.length > 0, referenceRoles });
    const size = imagePromptAspect(kind, config.size || draft.sceneAspect || "16:9");
    const snapshot: Partial<CanvasNodeMetadata> = {
        imagePromptKind: kind,
        imagePromptRulesEnabled: metadata.imagePromptRulesEnabled !== false,
        imagePromptDraft: metadata.imagePromptDraft,
        imagePromptDraftPrompt: authorPrompt,
        imagePromptCompiled: compiled,
        imagePromptVersion: IMAGE_PROMPT_VERSION,
        imagePromptTemplateIds: templateIds,
        sceneAssetId: metadata.sceneAssetId,
        sceneBaseNodeId: metadata.sceneBaseNodeId,
    };
    return { prompt: compiled, references: orderedReferences, config: { ...config, size }, snapshot };
}

export async function restoreKinemaImageReferences(metadata: CanvasNodeMetadata): Promise<ReferenceImage[]> {
    if (metadata.generationType !== "edit") return [];
    if (!metadata.references?.length) throw new Error("参考图片已丢失，无法继续重试");
    return Promise.all(metadata.references.map(async (source, index) => {
        const reference: ReferenceImage = { id: String(index), name: `reference-${index}.png`, type: "image/png", dataUrl: source, storageKey: /^(server|image):/.test(source) ? source : undefined };
        return { ...reference, dataUrl: await imageToDataUrl(reference) };
    }));
}
