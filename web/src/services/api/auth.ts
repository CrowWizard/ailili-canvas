import { StaleSessionError } from "@/lib/auth-required";
import { apiGet, apiPost } from "@/services/api/request";
import { fetchWithTimeout, REQUEST_TIMEOUT_MS } from "@/lib/request-timeout";

export const AUTH_TOKEN_KEY = "infinite-canvas-auth-token-v1";

export type UserRole = "guest" | "user" | "admin";

export type AuthUser = {
    id: string;
    username: string;
    displayName: string;
    avatarUrl: string;
    role: UserRole;
    credits: number;
    frozenCredits: number;
    availableCredits: number;
    createdAt: string;
    updatedAt: string;
};

export type AuthSession = {
    token: string;
    user: AuthUser;
};

export type AuthPayload = {
    username: string;
    password: string;
    inviteCode?: string;
};

let authMutationQueue: Promise<unknown> = Promise.resolve();

export async function restoreLatestAuthCookie() {
    let token = "";
    try {
        const value: unknown = JSON.parse(window.localStorage.getItem(AUTH_TOKEN_KEY) || "null");
        if (value && typeof value === "object" && "state" in value && value.state && typeof value.state === "object" && "token" in value.state && typeof value.state.token === "string") token = value.state.token;
    } catch {
        return;
    }
    // One correction per superseded mutation, never a retry or restoration of its old token.
    const response = await fetchWithTimeout(token ? "/api/auth/me" : "/api/auth/logout", {
        method: token ? "GET" : "POST",
        credentials: "same-origin",
        headers: token ? { Authorization: `Bearer ${token}` } : undefined,
    }, REQUEST_TIMEOUT_MS.read);
    if (!response.ok) console.warn("认证 cookie 校正失败", response.status);
}

// Cookie mutations are shared by tabs; a delayed logout must finish before a new login.
function mutateAuth<T>(operation: () => Promise<T>): Promise<T> {
    const run = () => typeof navigator !== "undefined" && navigator.locks
        ? navigator.locks.request("infinite-canvas-auth-cookie", operation)
        : operation();
    const result = authMutationQueue.then(run, run);
    authMutationQueue = result.catch(() => {});
    return result;
}

export async function login(payload: AuthPayload, isCurrent?: () => boolean) {
    return mutateAuth(async () => {
        if (isCurrent && !isCurrent()) throw new StaleSessionError();
        const session = await apiPost<AuthSession>("/api/auth/login", payload);
        if (isCurrent && !isCurrent()) await restoreLatestAuthCookie();
        return session;
    });
}

export async function register(payload: AuthPayload, isCurrent?: () => boolean) {
    return mutateAuth(async () => {
        if (isCurrent && !isCurrent()) throw new StaleSessionError();
        const session = await apiPost<AuthSession>("/api/auth/register", payload);
        if (isCurrent && !isCurrent()) await restoreLatestAuthCookie();
        return session;
    });
}

export async function fetchAuthOptions() {
    return apiGet<{ allowRegister: boolean }>("/api/auth/options");
}

export async function clearAuthCookies(isCurrent: () => boolean) {
    return mutateAuth(async () => {
        if (!isCurrent()) return;
        const response = await fetchWithTimeout("/api/auth/logout", { method: "POST", credentials: "same-origin" }, REQUEST_TIMEOUT_MS.read);
        if (!isCurrent()) await restoreLatestAuthCookie();
        if (!response.ok) throw new Error("退出登录失败，请检查网络后重试");
    });
}

export async function fetchCurrentUser(token?: string) {
    return apiGet<AuthUser>("/api/auth/me", undefined, token);
}
