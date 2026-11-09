export type ModelChannelProtocol = "openai" | "gemini" | "h32api" | "apimart" | "wangpai" | "mimo" | "volcengine-speech" | "kuaizi";

export const modelChannelDefaultBaseUrls: Record<ModelChannelProtocol, string> = {
    openai: "https://api.openai.com",
    gemini: "https://generativelanguage.googleapis.com",
    h32api: "https://ailili.chat",
    apimart: "https://api.apimart.ai/v1",
    wangpai: "https://wangpaiai.com",
    mimo: "https://api.xiaomimimo.com",
    "volcengine-speech": "https://openspeech.bytedance.com",
    kuaizi: "https://aiopenapi.kuaizi.cn",
};

export const modelChannelApiKeyUrls: Partial<Record<ModelChannelProtocol, string>> = {
    apimart: "https://apimart.ai/register?aff=fWMrEv",
    mimo: "https://platform.xiaomimimo.com/?ref=JFZQR2",
};
