import axios, { type InternalAxiosRequestConfig } from "axios";
import { LoginRequiredError, StaleSessionError } from "@/lib/auth-required";
import { getErrorMessage } from "@/lib/error-message";
import { restoreLatestAuthCookie } from "@/services/api/auth";
import { syncUserSession, useUserStore } from "@/stores/use-user-store";
import { apiRequestTimeout, fetchWithTimeout } from "@/lib/request-timeout";

export type ApiParams = Record<string, string | string[] | number | number[] | undefined>;

type ApiResponse<T> = {
    code: number;
    data: T;
    msg: string;
};
export type ApiVersioned<T> = { data: T; revision: number };

function revisionHeader(revision: number | undefined) {
    if (revision === undefined || !Number.isSafeInteger(revision) || revision < 0) throw new ApiRequestError("缺少资源版本，请先刷新后重试", 428, 428, null);
    return `"${revision}"`;
}

export function isBusinessConflict(error: unknown) {
    return error instanceof ApiRequestError && (error.status === 409 || error.status === 428);
}

type RequestSession = { token: string; sessionId: string; version: number; prompt: boolean; refreshesCookie: boolean };
type AuthenticatedAxiosConfig = InternalAxiosRequestConfig & { appAuthSession?: RequestSession };

export class ApiRequestError extends Error {
    status: number;
    code: number;
    data: unknown;

    constructor(message: string, status: number, code: number, data: unknown) {
        super(message);
        this.name = "ApiRequestError";
        this.status = status;
        this.code = code;
        this.data = data;
    }
}

function applicationApiPath(input: string | URL) {
    const origin = typeof window !== "undefined" ? window.location.origin : "http://localhost";
    const url = new URL(input, origin);
    return url.origin === origin && (url.pathname === "/api" || url.pathname.startsWith("/api/")) ? url.pathname : null;
}

function isPublicApi(path: string, method: string) {
    if (method === "GET" && /^\/api\/showcase(?:\/[^/]+)?$/.test(path)) return true;
	if ((method === "GET" || method === "HEAD") && /^\/api\/showcase\/[^/]+\/files\/[^/]+\/(?:content|thumbnail)$/.test(path)) return true;
    if (method === "GET") return ["/api/health", "/api/health/live", "/api/health/ready", "/api/auth/options", "/api/contact"].includes(path);
    return method === "POST" && ["/api/auth/login", "/api/auth/register", "/api/admin/login", "/api/auth/logout"].includes(path);
}

function requestSession(path: string, authorization: string | null): RequestSession {
    syncUserSession();
    const state = useUserStore.getState();
    if (!state.token && path !== "/api/auth/me") state.requireLogin();
    if (authorization && authorization !== `Bearer ${state.token}`) throw new StaleSessionError();
    // The restoration request validates a persisted token before a real user is available.
    const restoring = path === "/api/auth/me" && Boolean(authorization && state.token) && !state.user;
    const token = restoring ? state.token : state.requireLogin();
    const current = useUserStore.getState();
    return { token, sessionId: current.sessionId, version: current.sessionVersion, prompt: !restoring, refreshesCookie: path === "/api/auth/me" };
}

async function handleUnauthorized(session: RequestSession | undefined) {
    if (!session) return;
    syncUserSession();
    const state = useUserStore.getState();
    if (state.token !== session.token || state.sessionId !== session.sessionId || state.sessionVersion !== session.version) {
        await restoreLatestAuthCookie().catch((error) => console.warn("认证 cookie 校正失败", error));
        throw new StaleSessionError();
    }
    state.clearSession();
    if (session.prompt) useUserStore.getState().requestLogin();
}

async function rejectStaleResponse(session: RequestSession | undefined) {
    if (!session) return;
    syncUserSession();
    const current = useUserStore.getState();
    if (current.token !== session.token || current.sessionId !== session.sessionId || current.sessionVersion !== session.version) {
        if (session.refreshesCookie) await restoreLatestAuthCookie().catch((error) => console.warn("认证 cookie 校正失败", error));
        throw new StaleSessionError();
    }
}

const sharedAxios = axios as typeof axios & { canvasAuthInterceptors?: { request: number; response: number } };
if (sharedAxios.canvasAuthInterceptors) {
    axios.interceptors.request.eject(sharedAxios.canvasAuthInterceptors.request);
    axios.interceptors.response.eject(sharedAxios.canvasAuthInterceptors.response);
}

// Register on the shared instance so existing axios AI calls use the same boundary.
const requestInterceptor = axios.interceptors.request.use((config: AuthenticatedAxiosConfig) => {
    const path = applicationApiPath(axios.getUri(config));
    if (!path || isPublicApi(path, (config.method || "GET").toUpperCase())) return config;
    const authorization = config.headers.get("Authorization");
    const session = requestSession(path, typeof authorization === "string" ? authorization : null);
    config.headers.set("Authorization", `Bearer ${session.token}`);
    config.appAuthSession = session;
    return config;
});
const responseInterceptor = axios.interceptors.response.use(
    async (response) => {
        const config = response.config as AuthenticatedAxiosConfig;
        if (response.status === 401) await handleUnauthorized(config.appAuthSession);
        else await rejectStaleResponse(config.appAuthSession);
        return response;
    },
    async (error: unknown) => {
        if (axios.isAxiosError(error)) {
            const config = error.config as AuthenticatedAxiosConfig | undefined;
            if (error.response?.status === 401) await handleUnauthorized(config?.appAuthSession);
            else await rejectStaleResponse(config?.appAuthSession);
        }
        return Promise.reject(error);
    },
);
sharedAxios.canvasAuthInterceptors = { request: requestInterceptor, response: responseInterceptor };

export async function authenticatedFetch(input: RequestInfo | URL, init?: RequestInit, timeoutMs?: number): Promise<Response> {
    const request = typeof Request !== "undefined" && input instanceof Request ? input : undefined;
    const path = applicationApiPath(request ? request.url : String(input));
    const method = (init?.method || request?.method || "GET").toUpperCase();
    // Keep explicit AI deadlines, but a read's cancellation signal must not remove its limit.
    const timeout = timeoutMs ?? (path && (method === "GET" || method === "HEAD" || !init?.signal) && !new Headers(init?.headers ?? request?.headers).get("Accept")?.includes("text/event-stream") ? apiRequestTimeout(path, method) : undefined);
    if (!path || isPublicApi(path, method)) return timeout === undefined ? fetch(input, init) : fetchWithTimeout(input, init, timeout);
    const headers = new Headers(init?.headers ?? request?.headers);
    const session = requestSession(path, headers.get("Authorization"));
    headers.set("Authorization", `Bearer ${session.token}`);
    const options = { ...init, headers };
    let response: Response;
    try {
        response = await (timeout === undefined ? fetch(input, options) : fetchWithTimeout(input, options, timeout));
    } catch (error) {
        await rejectStaleResponse(session);
        throw error;
    }
    if (response.status === 401) await handleUnauthorized(session);
    else await rejectStaleResponse(session);
    return response;
}

export function compactApiParams(params: ApiParams) {
    return Object.fromEntries(Object.entries(params).filter(([, value]) => value !== "" && value !== undefined && (!Array.isArray(value) || value.length > 0))) as ApiParams;
}

export function serializeApiParams(params?: ApiParams) {
    const queryParams = new URLSearchParams();
    for (const [key, value] of Object.entries(params || {})) {
        if (value === undefined) continue;
        if (Array.isArray(value)) value.forEach((item) => queryParams.append(key, String(item)));
        else queryParams.set(key, String(value));
    }
    return queryParams;
}

export async function apiGet<T>(url: string, params?: ApiParams, token?: string) {
    return apiRequest<T>({ url, method: "GET", params, headers: token ? { Authorization: `Bearer ${token}` } : undefined });
}

export async function apiGetVersioned<T>(url: string, params?: ApiParams, token?: string) {
    return apiRequest<T, true>({ url, method: "GET", params, headers: token ? { Authorization: `Bearer ${token}` } : undefined, readRevision: true });
}

export async function apiPost<T>(url: string, body?: unknown, token?: string, options?: { timeout?: number }) {
    return apiRequest<T>({
        url,
        method: "POST",
        data: body ?? {},
        timeout: options?.timeout,
        headers: { "Content-Type": "application/json", ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    });
}

export async function apiPostVersioned<T>(url: string, body: unknown, token: string, revision: number | undefined) {
    return apiRequest<T, true>({ url, method: "POST", data: body, headers: { "Content-Type": "application/json", Authorization: `Bearer ${token}`, "If-Match": revisionHeader(revision) }, readRevision: true });
}

export async function apiDelete<T>(url: string, token?: string) {
    return apiRequest<T>({ url, method: "DELETE", headers: token ? { Authorization: `Bearer ${token}` } : undefined });
}

export async function apiDeleteVersioned<T>(url: string, token: string, revision: number | undefined) {
    return apiRequest<T, true>({ url, method: "DELETE", headers: { Authorization: `Bearer ${token}`, "If-Match": revisionHeader(revision) }, readRevision: true });
}

async function apiRequest<T, Versioned extends boolean = false>(config: { url: string; method: "GET" | "POST" | "DELETE"; params?: ApiParams; data?: unknown; headers?: Record<string, string>; readRevision?: Versioned; timeout?: number }): Promise<Versioned extends true ? ApiVersioned<T> : T> {
    let response;
    try {
        response = await axios.request<ApiResponse<T>>({
            ...config,
            paramsSerializer: { serialize: (params) => serializeApiParams(params as ApiParams).toString() },
            timeout: config.timeout ?? apiRequestTimeout(config.url, config.method),
            validateStatus: () => true,
        });
    } catch (error) {
        if (error instanceof LoginRequiredError || error instanceof StaleSessionError) throw error;
        console.error("接口连接失败", error);
        throw new Error(getErrorMessage(error, "接口连接失败，请检查网络和服务地址"), { cause: error });
    }

    const result = response.data;
    if (!result || typeof result !== "object") {
        throw new ApiRequestError(response.status === 404 ? "接口不存在，请确认后端服务已启动" : "接口返回异常，请稍后重试", response.status, response.status, null);
    }

    const payload = result as ApiResponse<T>;
    if (response.status < 200 || response.status >= 300 || payload.code !== 0) {
        console.error("接口请求失败", { url: config.url, status: response.status, payload });
        throw new ApiRequestError(payload.msg || "请求失败", response.status, payload.code, payload.data);
    }

    if (config.readRevision) {
        const match = String(response.headers.etag || "").trim().match(/^"(\d+)"$/);
        const revision = match ? Number(match[1]) : NaN;
        if (!Number.isSafeInteger(revision) || revision < 0) throw new ApiRequestError("接口缺少有效版本号，请刷新后重试", 502, 502, null);
        return { data: payload.data, revision } as Versioned extends true ? ApiVersioned<T> : T;
    }
    return payload.data as Versioned extends true ? ApiVersioned<T> : T;
}
