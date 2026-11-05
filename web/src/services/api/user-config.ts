import { apiDeleteVersioned, apiGet, apiGetVersioned, apiPost, apiPostVersioned } from "@/services/api/request";
import { publishBusinessChange } from "@/services/business-events";
import type { AiConfig } from "@/stores/use-config-store";
import { toProviderPayload, type UserS3StorageProvider, type UserStorageProvider, type UserWebDAVStorageProvider } from "@/services/image-storage";
import { stableStorageMedia } from "@/lib/storage-media";
import { invalidateHistoryCache, readHistoryCache } from "./history-cache";
const clientOnlyModelFields: Record<string, true> = { baseUrl: true, apiKey: true, models: true, imageModels: true, videoModels: true, textModels: true, audioModels: true, localChannels: true, publicChannels: true };

export function userModelConfigSnapshot(config?: Partial<AiConfig>): Partial<AiConfig> {
    const entries = Object.entries(config || {}).filter(([key]) => !Object.hasOwn(clientOnlyModelFields, key));
    return Object.fromEntries(entries) as Partial<AiConfig>;
}

export type UserConfigPayload = {
    modelConfig?: Partial<AiConfig>;
    storageProvider?: {
        s3?: Partial<UserS3StorageProvider>;
        webdav?: Partial<UserWebDAVStorageProvider>;
    };
    syncCapabilities?: {
        userData?: boolean;
        workflows?: boolean;
        assets?: boolean;
    };
	generationOverrides?: { audioModel: boolean };
};

export type StorageCapacityResult = {
    bytes: number;
    limitBytes: number;
    overLimit: boolean;
    checkedAt: string;
    providerName: string;
};

export async function fetchUserConfig(token: string) {
    return stableStorageMedia(await apiGetVersioned<UserConfigPayload>("/api/v1/user-config", undefined, token));
}

export async function syncUserModelConfig(token: string, config: Partial<AiConfig>, revision: number | undefined) {
    const saved = await apiPostVersioned<UserConfigPayload>("/api/v1/user-config/model", stableStorageMedia({ config: userModelConfigSnapshot(config) }), token, revision);
    publishBusinessChange("config", { revision: saved.revision });
    return saved;
}


export async function measureUserStorageProvider(token: string, provider: UserStorageProvider) {
    return apiPost<StorageCapacityResult>("/api/v1/storage/measure", { provider: toProviderPayload(provider) }, token);
}

export async function fetchUserImageHistory<T>(token: string, force = true) {
    const data = await readHistoryCache("image-categories", token,
        () => apiGet<T>("/api/v1/user-data/image-history", undefined, token), force);
    return { data: stableStorageMedia(data) };
}

export async function syncUserImageHistory<T>(token: string, data: T) {
    const saved = await apiPost<T>("/api/v1/user-data/image-history", stableStorageMedia({ data }), token);
    await invalidateHistoryCache("image-categories", token);
    publishBusinessChange("image-history", {});
    return { data: saved };
}

export async function fetchUserAssetData<T>(token: string) {
    return stableStorageMedia(await apiGetVersioned<T>("/api/v1/user-data/assets", undefined, token));
}

export async function syncUserAssetData<T>(token: string, data: T, revision: number | undefined) {
    const saved = await apiPostVersioned<T>("/api/v1/user-data/assets", stableStorageMedia({ data }), token, revision);
    publishBusinessChange("assets", { revision: saved.revision });
    return saved;
}

export type CreativeWorkflowRecord<T = unknown> = {
    id: string;
    ownerUserId?: string;
    scope: "private" | "public";
    name: string;
    category: string;
    description: string;
    data: T;
    createdAt: string;
    updatedAt: string;
    lastRunAt?: string;
    editable: boolean;
};

export async function fetchUserWorkflows<T>(token: string) {
    return stableStorageMedia(await apiGetVersioned<Array<CreativeWorkflowRecord<T>>>("/api/v1/workflows", undefined, token));
}

export async function saveUserWorkflow<T>(token: string, workflow: CreativeWorkflowRecord<T>, revision: number | undefined) {
    const saved = await apiPostVersioned<CreativeWorkflowRecord<T>>("/api/v1/workflows", stableStorageMedia(workflow), token, revision);
    publishBusinessChange("workflows", { id: workflow.id, revision: saved.revision });
    return saved;
}

export async function deleteUserWorkflow(token: string, id: string, revision: number | undefined) {
    const saved = await apiDeleteVersioned<boolean>(`/api/v1/workflows/${encodeURIComponent(id)}`, token, revision);
    publishBusinessChange("workflows", { id, revision: saved.revision, deleted: true });
    return saved;
}

export type WorkflowAgentDraftResponse<T = unknown> = {
    draft: T;
    warnings: string[];
    model: string;
};

export async function draftUserWorkflow<T>(
    token: string,
    payload: {
        prompt: string;
        scope: "private" | "public";
        model?: string;
        channelId?: string;
        channelMode?: "remote" | "local";
        protocol?: string;
        baseUrl?: string;
        apiKey?: string;
        references?: string[];
    },
) {
    return apiPost<WorkflowAgentDraftResponse<T>>("/api/v1/workflows/agent-draft", payload, token);
}
