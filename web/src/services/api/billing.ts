import { apiGet, apiPost, compactApiParams } from "@/services/api/request";

export type ModelType = "text" | "image" | "video" | "audio";
export type ModelPrice = {
    model: string;
    type: ModelType;
    usageSource?: "request" | "result";
    reserveCredits: number;
    text?: { inputCredits: number; outputCredits: number; cachedInputCredits: number };
    image?: { unit?: "image" | "request"; rules: { size: string; quality: string; credits: number }[] };
    video?: { unit: "second" | "request" | "token"; tokenField?: "output" | "total"; rules: { size: string; audio: "any" | "on" | "off"; refVideo?: "any" | "on" | "off"; credits: number }[] };
    audio?: { credits: number };
};

export type BillingUsage = {
    reported: boolean;
    requested?: boolean;
    estimated?: boolean;
    inputTokens: number;
    outputTokens: number;
    cachedInputTokens: number;
    totalTokens: number;
    images: number;
    outputTokensReported: boolean;
    totalTokensReported: boolean;
    durationMillis: number;
    size: string;
    quality: string;
    audio: string;
};
export type BillingStatus = "reserved" | "awaiting_usage" | "awaiting_payment" | "settled" | "refunded";
export type BillingCharge = {
    id: string;
    userId: string;
    model: string;
    type: ModelType;
    endpoint: string;
    status: BillingStatus;
    reservedCredits: number;
    actualCredits: number;
    pricing: string;
    request: string;
    usage: string;
    reason: string;
    createdAt: string;
    updatedAt: string;
};
export type AdminAIResult = { id: string; kind: "request" | "video"; endpoint?: string; model?: string; status?: number; result: "success" | "failed" | "unknown" | "processing" | "not_accepted"; response?: string; error?: string; providerStatus?: string; progress?: number; hasVideo?: boolean; updatedAt: string };
export type AdminBillingCharge = BillingCharge & { userDisplayName: string; aiResults: AdminAIResult[]; refundAllowed: boolean; refundBlockedReason?: string };
export type BillingListResponse = { items: BillingCharge[]; total: number };
export type BillingQuery = { keyword?: string; status?: BillingStatus | "frozen"; page?: number; pageSize?: number };
export type ResolveBillingInput = { action: "settle" | "refund"; usage?: BillingUsage; reason: string };

export function fetchAdminBilling(token: string, query: BillingQuery = {}) {
    return apiGet<{ items: AdminBillingCharge[]; total: number }>("/api/admin/billing", compactApiParams(query), token);
}

export function manuallyUnfreezeAdminBilling(token: string, id: string, reason: string) {
    return apiPost<BillingCharge>(`/api/admin/billing/${encodeURIComponent(id)}/unfreeze`, { reason }, token);
}

export function resolveAdminBilling(token: string, id: string, input: ResolveBillingInput) {
    return apiPost<BillingCharge>(`/api/admin/billing/${encodeURIComponent(id)}/resolve`, input, token);
}

export function fetchUserBilling(token: string, query: BillingQuery = {}) {
    return apiGet<BillingListResponse>("/api/v1/billing", compactApiParams(query), token);
}

export type UserCredits = { credits: number; frozenCredits: number; availableCredits: number };

export function fetchUserCredits(token?: string) {
    return apiGet<UserCredits>("/api/v1/credits", undefined, token);
}

export type UserFrozenCleanup = {
    total: number;
    eligible: number;
    credits: number;
    charges?: { id: string; status: BillingStatus; credits: number; eligible: boolean; reason?: string }[] | null;
};

export const sendAdminBillingVerification = (token: string) => apiPost<boolean>("/api/admin/billing/phone/send", {}, token);
export const previewUserFrozenCleanup = (token: string, userId: string) => apiGet<UserFrozenCleanup>(`/api/admin/users/${encodeURIComponent(userId)}/frozen-cleanup`, {}, token);
export const cleanupUserFrozenCredits = (token: string, userId: string, code: string) => apiPost<UserFrozenCleanup>(`/api/admin/users/${encodeURIComponent(userId)}/frozen-cleanup`, { code }, token);
