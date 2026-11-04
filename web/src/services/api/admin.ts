import { apiDelete, apiGet, apiPost, compactApiParams } from "@/services/api/request";
import { stableStorageMedia } from "@/lib/storage-media";
import type { Prompt, PromptListResponse } from "@/services/api/prompts";
import type { AdminBillingCharge, ModelPrice } from "@/services/api/billing";

export type AdminPromptCategory = {
    category: string;
    name: string;
    description: string;
    file: string;
    githubUrl: string;
    remote: boolean;
};

export type AdminUser = {
    id: string;
    username: string;
    email: string;
    phone: string;
    displayName: string;
    avatarUrl: string;
    role: "user" | "admin";
    credits: number;
    frozenCredits: number;
    affCode: string;
    affCount: number;
    inviterId: string;

    status: "active" | "ban";
    lastLoginAt: string;
    createdAt: string;
    updatedAt: string;
};

export type AdminUserListResponse = {
    items: AdminUser[];
    total: number;
};

export type AdminCreditLog = {
    id: string;
    userId: string;
    userDisplayName: string;
    type: string;
    amount: number;
    balance: number;
    frozenChange: number;
    frozenBalance: number;
    relatedId: string;
    remark: string;
    extra: string;
    createdAt: string;
    billing?: Pick<AdminBillingCharge, "id" | "type" | "status" | "videoTasks">;
};

export type AdminCreditLogListResponse = {
    items: AdminCreditLog[];
    total: number;
};

export type AdminUserQuery = {
    keyword?: string;
    page?: number;
    pageSize?: number;
};

export async function fetchAdminUsers(token: string, query: AdminUserQuery = {}) {
    return apiGet<AdminUserListResponse>("/api/admin/users", compactApiParams(query), token);
}

export async function saveAdminUser(token: string, user: Partial<AdminUser> & { password?: string }) {
    return apiPost<AdminUser>("/api/admin/users", user, token);
}

export async function adjustAdminUserCredits(token: string, id: string, credits: number) {
    return apiPost<AdminUser>(`/api/admin/users/${encodeURIComponent(id)}/credits`, { credits }, token);
}

export async function deleteAdminUser(token: string, id: string) {
    return apiDelete<boolean>(`/api/admin/users/${encodeURIComponent(id)}`, token);
}

export async function fetchAdminCreditLogs(token: string, query: AdminUserQuery & { type?: string } = {}) {
    return apiGet<AdminCreditLogListResponse>("/api/admin/credit-logs", compactApiParams(query), token);
}

export async function saveAdminCreditLog(token: string, log: Partial<AdminCreditLog>) {
    return apiPost<AdminCreditLog>("/api/admin/credit-logs", log, token);
}

export async function deleteAdminCreditLog(token: string, id: string) {
    return apiDelete<boolean>(`/api/admin/credit-logs/${encodeURIComponent(id)}`, token);
}

export async function fetchAdminPromptCategories(token: string) {
    return apiGet<AdminPromptCategory[]>("/api/admin/prompt-categories", undefined, token);
}

export async function syncAdminPromptCategory(token: string, category: string) {
    return apiPost<AdminPromptCategory[]>("/api/admin/prompt-categories/sync", { category }, token);
}

export async function syncAdminPromptCategoriesAll(token: string) {
    return apiPost<AdminPromptCategory[]>("/api/admin/prompt-categories/sync-all", {}, token);
}

export type AdminPromptQuery = {
    keyword?: string;
    category?: string;
    tag?: string[];
    page?: number;
    pageSize?: number;
};

export type AdminAsset = {
    id: string;
    title: string;
    type: "text" | "image" | "video" | "audio";
    coverUrl: string;
    tags: string[];
    category: string;
    description: string;
    content: string;
    url: string;
    createdAt: string;
    updatedAt: string;
};

export type AdminAssetListResponse = {
    items: AdminAsset[];
    tags: string[];
    total: number;
};

export async function fetchAdminPrompts(token: string, query: AdminPromptQuery = {}) {
    return apiGet<PromptListResponse>("/api/admin/prompts", compactApiParams(query), token);
}

export async function saveAdminPrompt(token: string, prompt: Partial<Prompt>) {
    return apiPost<Prompt>("/api/admin/prompts", stableStorageMedia(prompt), token);
}

export async function deleteAdminPrompt(token: string, id: string) {
    return apiDelete<boolean>(`/api/admin/prompts/${encodeURIComponent(id)}`, token);
}

export async function deleteAdminPrompts(token: string, ids: string[]) {
    return apiPost<boolean>("/api/admin/prompts/batch-delete", { ids }, token);
}

export type AdminAssetQuery = {
    keyword?: string;
    type?: string;
    tag?: string[];
    page?: number;
    pageSize?: number;
};

export async function fetchAdminAssets(token: string, query: AdminAssetQuery = {}) {
    return apiGet<AdminAssetListResponse>("/api/admin/assets", compactApiParams(query), token);
}

export async function saveAdminAsset(token: string, asset: Partial<AdminAsset>) {
    return apiPost<AdminAsset>("/api/admin/assets", stableStorageMedia(asset), token);
}

export async function deleteAdminAsset(token: string, id: string) {
    return apiDelete<boolean>(`/api/admin/assets/${encodeURIComponent(id)}`, token);
}

export type AdminModelChannel = {
    id: string;
    protocol: "openai" | "gemini" | "h32api" | "apimart" | "mimo";
    name: string;
    baseUrl: string;
    apiKey: string;
    models: string[];
    weight: number;
    timeout: number;
    enabled: boolean;
    remark: string;
    textApiMode?: "chat-completions" | "responses";
    upstreamUsage?: { enabled: boolean; dailyThreshold: number; pageSize: number; overlapMinutes?: number };
};

export type AdminPublicModelChannelSettings = {
    availableModels: string[];
    modelCosts: AdminModelCost[];
    channels: AdminPublicModelChannelInfo[];
    defaultModel: string;
    defaultImageModel: string;
    defaultVideoModel: string;
    defaultTextModel: string;
    systemPrompt: string;
    systemPrompts: {
        image: string;
        video: string;
        text: string;
        workflow: string;
        workflowAgent: string;
    };
    allowCustomChannel: boolean;
    allowUserRemoteChannel: boolean;
};

export type AdminModelCost = ModelPrice;

export type AdminPublicModelChannelInfo = {
    id: string;
    protocol: AdminModelChannel["protocol"];
    name: string;
    baseUrl: string;
    models: string[];
    weight: number;
    timeout: number;
    enabled: boolean;
    remark: string;
    textApiMode?: "chat-completions" | "responses";
};

export type AdminPublicSettings = {
    modelChannel: AdminPublicModelChannelSettings;

    auth: {
        allowRegister: boolean;
    };
    storage: {
        mode: string;
    };
};

export type AdminStorageProvider = {
    id: string;
    name: string;
    type: "s3" | "webdav";
    endpoint: string;
    region: string;
    bucket: string;
    accessKeyId: string;
    secretAccessKey: string;
    publicBaseUrl: string;
    pathPrefix: string;
    username: string;
    password: string;
    weight: number;
    enabled: boolean;
    ownerUserId: string;
    capacityBytes: number;
    capacityCheckedAt: string;
    capacityExceeded: boolean;
};

export type AdminPrivateSettings = {
    channels: AdminModelChannel[];
    usageReport: { enabled: boolean; dailyEnabled?: boolean; thresholdAlertsEnabled?: boolean; webhookUrl: string; dailyCron: string; syncCron: string; overlapMinutes: number };
    promptSync: {
        enabled: boolean;
        cron: string;
    };
    aiLog: {
        localDirectReportEnabled: boolean;
        cleanup: {
            enabled: boolean;
            retentionDays: number;
            cron: string;
        };
    };

    storage: {
        mode: string;
        providers: AdminStorageProvider[];
        roundRobinCursor: number;
        capacityCheck: {
            enabled: boolean;
            cron: string;
        };
        capacityLimitBytes: number;
    };
};

export type AdminAICallLog = {
    id: string;
    userId: string;
    userDisplayName: string;
    endpoint: string;
    method: string;
    model: string;
    channelId: string;
    channelName: string;
    status: number;
    durationMs: number;
    credits: number;
    requestBody: string;
    responseBody: string;
    error: string;
    metadata?: string;
    createdAt: string;
};

export type AdminAICallLogListResponse = {
    items: AdminAICallLog[];
    total: number;
};

export async function fetchAdminAICallLogs(token: string, query: AdminUserQuery = {}) {
    return apiGet<AdminAICallLogListResponse>("/api/admin/ai-logs", compactApiParams(query), token);
}

export async function deleteAdminAICallLogs(token: string, olderThanDays = 7) {
    return apiDelete<{ deletedRecords: number }>(`/api/admin/ai-logs?olderThanDays=${encodeURIComponent(String(olderThanDays))}`, token);
}

export type AdminSettings = {
    public: AdminPublicSettings;
    private: AdminPrivateSettings;
};

export async function fetchAdminSettings(token: string) {
    return apiGet<AdminSettings>("/api/admin/settings", undefined, token);
}

export type AdminPublicSettingsParts = {
    models: Pick<AdminPublicModelChannelSettings, "availableModels" | "defaultModel" | "defaultImageModel" | "defaultVideoModel" | "defaultTextModel">;
    pricing: AdminModelCost[];
    prompts: AdminPublicModelChannelSettings["systemPrompts"];
    access: { allowRegister: boolean; allowCustomChannel: boolean };
};

export async function saveAdminPublicSettings<K extends keyof AdminPublicSettingsParts>(token: string, group: K, settings: AdminPublicSettingsParts[K]) {
    return apiPost<AdminPublicSettingsParts[K]>(`/api/admin/settings/public/${group}`, stableStorageMedia(settings), token);
}

export async function saveAdminPrivateSettings(token: string, settings: AdminPrivateSettings) {
    return apiPost<AdminPrivateSettings>("/api/admin/settings/private", settings, token);
}

export async function syncAdminUpstreamUsage(token: string) {
    return apiPost<boolean>("/api/admin/upstream-usage/sync", {}, token);
}

export type AdminUpstreamUsageStatus = {
    logs: { channelId: string; channelName: string; modelName: string; quota: number; createdAt: number }[];
    states: { channelId: string; lastSuccess: number; lastError: string }[];
};

export async function fetchAdminUpstreamUsageStatus(token: string) {
    return apiGet<AdminUpstreamUsageStatus>("/api/admin/upstream-usage/status", undefined, token);
}

export type AdminChannelActionRequest = {
    index?: number;
    channel: AdminModelChannel;
    model?: string;
};

export async function fetchChannelModels(token: string, payload: AdminChannelActionRequest) {
    return apiPost<string[]>("/api/admin/settings/channel-models", payload, token);
}

export async function testChannelModel(token: string, payload: AdminChannelActionRequest) {
    return apiPost<string>("/api/admin/settings/channel-test", payload, token);
}

export type StorageCapacityResult = {
    bytes: number;
    limitBytes: number;
    overLimit: boolean;
    checkedAt: string;
    providerName: string;
};

export async function measureAdminStorageProvider(token: string, payload: { index: number; provider: AdminStorageProvider }) {
    return apiPost<StorageCapacityResult>("/api/admin/storage/measure", payload, token);
}

export type AdminAIModel = {
    id: string;
    modelId: string;
    displayName: string;
    modelType: "text" | "image" | "video" | "audio";
    provider: string;
    enabled: boolean;
    sortOrder: number;
    capabilities: string;
    contextWindowTokens: number;
    createdAt: string;
    updatedAt: string;
};

export async function fetchAdminModels(token: string) {
    return apiGet<AdminAIModel[]>("/api/admin/models", undefined, token);
}

export async function saveAdminModel(token: string, model: Partial<AdminAIModel>) {
    return apiPost<AdminAIModel>("/api/admin/models", model, token);
}

export async function deleteAdminModel(token: string, id: string) {
    return apiDelete<boolean>(`/api/admin/models/${encodeURIComponent(id)}`, token);
}

export type AdminAgentSkillFile = {
    skillId?: string;
    path: string;
    kind: "folder" | "file";
    content?: string;
    sort: number;
};

export type AdminAgentSkill = {
    id: string;
    name: string;
    description: string;
    coverUrl: string;
    content: string;
    enabled: boolean;
    sort: number;
    files?: AdminAgentSkillFile[];
};

export function fetchAdminAgentSkills(token: string) {
    return apiGet<AdminAgentSkill[]>("/api/admin/agent-skills", undefined, token);
}

export function fetchAdminAgentSkillFiles(token: string, id: string) {
    return apiGet<AdminAgentSkillFile[]>(`/api/admin/agent-skills/${encodeURIComponent(id)}/files`, undefined, token);
}

export function saveAdminAgentSkill(token: string, skill: Partial<AdminAgentSkill>) {
    return apiPost<AdminAgentSkill>("/api/admin/agent-skills", skill, token);
}

export function deleteAdminAgentSkill(token: string, id: string) {
    return apiDelete<boolean>(`/api/admin/agent-skills/${encodeURIComponent(id)}`, token);
}
