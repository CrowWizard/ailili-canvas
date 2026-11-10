import type { ModelPrice, ModelType } from "../services/api/billing";

export const modelTypeLabels: Record<ModelType, string> = { text: "文本", image: "图像", video: "视频", audio: "音频" };
export const videoUnitLabels = { second: "点/秒", request: "点/条", token: "点/百万 Token" };
export const imageUnitLabels = { request: "点/次", image: "点/条" };
export const usageSourceLabels = { request: "使用请求参数", result: "使用结果数据" };
const audioLabels = { any: "不限音频", on: "有音频", off: "无音频" };
const refVideoLabels = { any: "不限参考视频", on: "有参考视频", off: "无参考视频" };

export function normalizeModelPrice(price: ModelPrice): ModelPrice {
    const tokens = price.type === "text" || price.type === "video" && price.video?.unit === "token";
    const normalized = { ...price, usageSource: tokens ? "result" as const : price.usageSource || "result", reserveCredits: price.type === "video" && price.video?.unit === "token" ? price.reserveCredits : 0 };
    if (price.image) normalized.image = { ...price.image, unit: price.image.unit || "image" };
    if (price.video && price.video.unit !== "token") {
        const { tokenField: _tokenField, ...video } = price.video;
        normalized.video = video;
    }
    return normalized;
}

export function modelPriceError(price: ModelPrice): string {
    const nonnegative = (value: unknown) => typeof value === "number" && Number.isSafeInteger(value) && value >= 0;
    if (!price || typeof price.model !== "string" || !price.model.trim()) return "请输入模型 ID";
    if (!nonnegative(price.reserveCredits)) return "预冻结点数必须为非负整数";
    if (price.usageSource && !["request", "result"].includes(price.usageSource)) return "请选择计量数据来源";
    if (price.usageSource === "request" && (price.type === "text" || price.type === "video" && price.video?.unit === "token")) return "Token 计费不能使用请求参数计量";
    if (price.type === "text") {
        if (!price.text || ![price.text.inputCredits, price.text.outputCredits, price.text.cachedInputCredits].every(nonnegative)) return "文本输入、输出和缓存输入单价均为必填非负整数（允许 0）";
    } else if (price.type === "image") {
        if (!price.image || !Array.isArray(price.image.rules) || !price.image.rules.length) return "请至少配置一条图像尺寸/质量价格";
        if (price.image.unit !== undefined && !["image", "request"].includes(price.image.unit)) return "请选择图片计费方式：按次或按条";
        const keys = new Set<string>();
        for (const rule of price.image.rules) {
            if (!rule || typeof rule.size !== "string" || !rule.size.trim() || typeof rule.quality !== "string" || !rule.quality.trim() || !nonnegative(rule.credits)) return "图像尺寸、质量和非负整数单价均为必填；通用规则请显式填写 auto";
            const key = `${rule.size.trim().toLowerCase()}|${rule.quality.trim().toLowerCase()}`;
            if (keys.has(key)) return "图像价格的尺寸/质量组合不能重复";
            keys.add(key);
        }
    } else if (price.type === "video") {
        if (!price.video || !["second", "request", "token"].includes(price.video.unit) || !Array.isArray(price.video.rules) || !price.video.rules.length) return "请选择视频计费单位并至少配置一条规格价格";
        if (price.video.unit === "token" && !["output", "total"].includes(price.video.tokenField || "")) return "请选择视频 Token 计费字段";
        const keys = new Set<string>();
        for (const rule of price.video.rules) {
            if (!rule || typeof rule.size !== "string" || !rule.size.trim() || !["any", "on", "off"].includes(rule.audio) || !["any", "on", "off"].includes(rule.refVideo || "any") || !nonnegative(rule.credits)) return "视频规格、音频档位、参考视频档位和非负整数单价均为必填";
            const rawSize = rule.size.trim().toLowerCase();
            const dimensions = rawSize.match(/^(\d+)x(\d+)$/);
            const size = dimensions ? `${Math.min(Number(dimensions[1]), Number(dimensions[2]))}p` : rawSize;
            const key = `${size}|${rule.audio}|${rule.refVideo || "any"}`;
            if (keys.has(key)) return "视频规格/音频/参考视频组合不能重复（720p 与 1280x720 等价）";
            keys.add(key);
        }
        if (price.video.unit === "token" && price.video.rules.some((rule) => rule.credits > 0) && price.reserveCredits <= 0) return "非零视频 Token 计费必须配置大于 0 的预冻结点数";
    } else if (price.type === "audio") {
        if (!price.audio || !nonnegative(price.audio.credits)) return "音频每次请求单价为必填非负整数（允许 0）";
    } else return "请先在模型管理中配置真实模型类型";
    return "";
}

export function describeModelPrice(price: ModelPrice | undefined): string {
    if (!price || modelPriceError(price)) return "未定价";
    if (price.type === "text" && price.text) {
        return `输入 ${price.text.inputCredits} / 输出 ${price.text.outputCredits} / 缓存输入 ${price.text.cachedInputCredits} 点/百万 Token · 按预计输入费用自动预冻结`;
    }
    if (price.type === "image" && price.image) return price.image.rules.map((rule) => `${rule.size.trim().toLowerCase() === "auto" ? "通用尺寸（auto）" : rule.size} / ${rule.quality.trim().toLowerCase() === "auto" ? "通用质量（auto）" : rule.quality}：${rule.credits} ${imageUnitLabels[price.image!.unit || "image"]}`).join("；") + ` · ${usageSourceLabels[price.usageSource || "result"]}`;
    if (price.type === "video" && price.video) {
        const rules = price.video.rules.map((rule) => `${rule.size.trim().toLowerCase() === "auto" ? "通用规格（auto）" : rule.size} / ${audioLabels[rule.audio]}${rule.refVideo && rule.refVideo !== "any" ? ` / ${refVideoLabels[rule.refVideo]}` : ""}：${rule.credits} ${videoUnitLabels[price.video!.unit]}`).join("；");
        return `${rules}${price.video.unit === "token" ? ` · ${price.video.tokenField === "total" ? "总" : "输出"} Token · 预冻结 ${price.reserveCredits} 点` : ` · ${usageSourceLabels[price.usageSource || "result"]}`}`;
    }
    return price.audio ? `${price.audio.credits} 点/次成功请求 · ${usageSourceLabels[price.usageSource || "result"]}` : "未定价";
}
