import type { Technique, TechniqueMedium } from "./techniques-data";

export type TechniqueControls = {
    preserveSubject: boolean;
    preserveComposition: boolean;
    lightOnly: boolean;
};

export type TechniqueLaunchDraft = {
    version: 1;
    createdAt: number;
    techniqueId: string;
    techniqueTitle: string;
    medium: TechniqueMedium;
    prompt: string;
    controls: TechniqueControls;
    reference: { id: string; name: string; type: string; dataUrl: string; storageKey: string };
};

export const TECHNIQUE_LAUNCH_KEY = "infinite-canvas:technique-launch:v1";

export function buildTechniquePrompt(technique: Technique, prompt: string, controls: TechniqueControls, medium: TechniqueMedium) {
    const directions = [
        controls.preserveSubject ? "严格保留参考照片中的主体身份、外观、服饰及关键物件，不替换主体。" : "允许根据技法对主体表现进行创意调整，但保持画面主体可辨。",
        controls.preserveComposition ? "尽量保持原照片的取景、主体位置、视角和空间关系。" : "允许重新安排取景与主体位置，以更好呈现该技法。",
        controls.lightOnly ? "仅调整光线、曝光与明暗氛围；不改主体、场景内容与构图。" : "在保持用户勾选约束的前提下应用技法，不添加无关主体。",
    ];
    const action = medium === "video" ? "以参考照片作为视频创作的视觉基准，生成连贯自然的镜头运动与动作。" : "把参考照片作为编辑基准，输出单张完整画面。";
    return [`技法：${technique.title}。${technique.description}`, technique.promptSuggestion, ...directions, action, prompt.trim() ? `补充要求：${prompt.trim()}` : ""].filter(Boolean).join("\n");
}

export function readTechniqueLaunch(): TechniqueLaunchDraft | null {
    try {
        const raw = sessionStorage.getItem(TECHNIQUE_LAUNCH_KEY);
        if (!raw) return null;
        sessionStorage.removeItem(TECHNIQUE_LAUNCH_KEY);
        const value = JSON.parse(raw) as TechniqueLaunchDraft;
        if (value.version !== 1 || Date.now() - value.createdAt > 30 * 60_000 || !techniqueById(value.techniqueId) || !value.reference?.dataUrl || (value.medium !== "image" && value.medium !== "video")) return null;
        return value;
    } catch {
        return null;
    }
}

import { techniqueById } from "./techniques-data";
