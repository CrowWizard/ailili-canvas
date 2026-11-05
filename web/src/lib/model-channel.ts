export type ModelChannelProtocol = "openai" | "gemini" | "h32api" | "apimart" | "mimo" | "volcengine-speech";

export const modelChannelDefaultBaseUrls: Record<ModelChannelProtocol, string> = {
    openai: "https://api.openai.com",
    gemini: "https://generativelanguage.googleapis.com",
    h32api: "https://ailili.chat",
    apimart: "https://api.apimart.ai/v1",
    mimo: "https://api.xiaomimimo.com",
    "volcengine-speech": "https://openspeech.bytedance.com",
};

export const modelChannelApiKeyUrls: Partial<Record<ModelChannelProtocol, string>> = {
    apimart: "https://apimart.ai/register?aff=fWMrEv",
    mimo: "https://platform.xiaomimimo.com/?ref=JFZQR2",
};
