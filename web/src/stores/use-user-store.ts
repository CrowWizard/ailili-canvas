"use client";

import localforage from "localforage";
import { nanoid } from "nanoid";
import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";

import { LoginRequiredError, StaleSessionError } from "@/lib/auth-required";
import { AUTH_TOKEN_KEY, clearAuthCookies, fetchCurrentUser, login, register, type AuthPayload, type AuthUser } from "@/services/api/auth";

type UserStore = {
    token: string;
    user: AuthUser | null;
    sessionId: string;
    sessionVersion: number;
    isReady: boolean;
    isLoading: boolean;
    loginOpen: boolean;
    requestLogin: () => void;
    closeLogin: () => void;
    requireLogin: () => string;
    setSession: (token: string, user: AuthUser) => void;
    clearSession: () => void;
    logout: () => Promise<void>;
    hydrateUser: () => Promise<void>;
    login: (payload: AuthPayload) => Promise<AuthUser>;
    register: (payload: AuthPayload) => Promise<AuthUser>;
};

type StoredSession = { token: string; sessionId: string };
let hydration: { sessionId: string; token: string; promise: Promise<void> } | undefined;
let lastPersistedSession: string | null = null;

function readStoredSession(): StoredSession | undefined {
    if (typeof window === "undefined") return undefined;
    try {
        const value = JSON.parse(window.localStorage.getItem(AUTH_TOKEN_KEY) || "null");
        return { token: typeof value?.state?.token === "string" ? value.state.token : "", sessionId: typeof value?.state?.sessionId === "string" ? value.state.sessionId : "" };
    } catch {
        return undefined;
    }
}

function isLatestSession(sessionId: string) {
    const stored = readStoredSession();
    return useUserStore.getState().sessionId === sessionId && (!stored || stored.sessionId === sessionId);
}

export const useUserStore = create<UserStore>()(
    persist(
        (set, get) => ({
            token: "",
            user: null,
            sessionId: "",
            sessionVersion: 0,
            isReady: false,
            isLoading: false,
            loginOpen: false,
            requestLogin: () => { syncUserSession(); set({ loginOpen: true }); },
            closeLogin: () => { syncUserSession(); set({ loginOpen: false }); },
            requireLogin: () => {
                syncUserSession();
                const { token, user } = get();
                if (token && user?.id && user.role !== "guest") return token;
                get().requestLogin();
                throw new LoginRequiredError();
            },
            setSession: (token, user) => {
                if (!token || !user.id || user.role === "guest") {
                    get().clearSession();
                    return;
                }
                set((state) => ({ token, user, sessionId: nanoid(), sessionVersion: state.sessionVersion + 1, isReady: true, isLoading: false, loginOpen: false }));
            },
            logout: async () => {
                syncUserSession();
                const { sessionId } = get();
                set({ isLoading: true });
                try {
                    await clearAuthCookies(() => isLatestSession(sessionId));
                    if (!isLatestSession(sessionId)) throw new StaleSessionError();
                    set((state) => ({ token: "", user: null, sessionId: nanoid(), sessionVersion: state.sessionVersion + 1, isReady: true, isLoading: false }));
                } finally {
                    if (get().sessionId === sessionId) set({ isLoading: false });
                }
            },
            clearSession: () => {
                const sessionId = nanoid();
                set((state) => ({ token: "", user: null, sessionId, sessionVersion: state.sessionVersion + 1, isReady: true, isLoading: false }));
                void localforage.removeItem("infinite-canvas:canvas-agent:guest-token").catch(() => {});
                void clearAuthCookies(() => isLatestSession(sessionId) && !get().token).catch((error) => console.warn("认证 cookie 清理失败", error));
            },
            hydrateUser: async () => {
                syncUserSession();
                const { token, sessionId, sessionVersion, isReady } = get();
                if (!token) {
                    if (!isReady) get().clearSession();
                    return;
                }
                if (hydration?.token === token && hydration.sessionId === sessionId) return hydration.promise;
                const promise = (async () => {
                    set({ isLoading: true });
                    try {
                        const user = await fetchCurrentUser(token);
                        if (!isLatestSession(sessionId) || get().sessionVersion !== sessionVersion) return;
                        if (!user.id || user.role === "guest") {
                            get().clearSession();
                            return;
                        }
                        set({ user, isReady: true, isLoading: false });
                    } catch (error) {
                        if (!isLatestSession(sessionId) || get().sessionVersion !== sessionVersion) return;
                        if (error && typeof error === "object" && "status" in error && error.status === 401) get().clearSession();
                        else set({ isReady: true, isLoading: false });
                    }
                })();
                hydration = { token, sessionId, promise };
                try {
                    await promise;
                } finally {
                    if (hydration?.promise === promise) hydration = undefined;
                }
            },
            login: async (payload) => {
                const sessionId = nanoid();
                set((state) => ({ sessionId, sessionVersion: state.sessionVersion + 1, isLoading: true }));
                try {
                    const session = await login(payload, () => isLatestSession(sessionId));
                    if (!isLatestSession(sessionId)) throw new StaleSessionError();
                    get().setSession(session.token, session.user);
                    return session.user;
                } catch (error) {
                    if (isLatestSession(sessionId)) set({ isLoading: false });
                    throw error;
                }
            },
            register: async (payload) => {
                const sessionId = nanoid();
                set((state) => ({ sessionId, sessionVersion: state.sessionVersion + 1, isLoading: true }));
                try {
                    const session = await register(payload, () => isLatestSession(sessionId));
                    if (!isLatestSession(sessionId)) throw new StaleSessionError();
                    get().setSession(session.token, session.user);
                    return session.user;
                } catch (error) {
                    if (isLatestSession(sessionId)) set({ isLoading: false });
                    throw error;
                }
            },
        }),
        {
            name: AUTH_TOKEN_KEY,
            storage: createJSONStorage(() => ({
                getItem: (name) => {
                    lastPersistedSession = window.localStorage.getItem(name);
                    return lastPersistedSession;
                },
                setItem: (name, value) => {
                    // Loading/modal updates must not overwrite a newer mutation from another tab.
                    if (value === lastPersistedSession) return;
                    window.localStorage.setItem(name, value);
                    lastPersistedSession = value;
                },
                removeItem: (name) => { window.localStorage.removeItem(name); lastPersistedSession = null; },
            })),
            partialize: (state) => ({ token: state.token, sessionId: state.sessionId }),
            merge: (persisted, current) => {
                if (!persisted || typeof persisted !== "object") return current;
                const token = "token" in persisted && typeof persisted.token === "string" ? persisted.token : "";
                const sessionId = "sessionId" in persisted && typeof persisted.sessionId === "string" ? persisted.sessionId : "";
                return { ...current, token, sessionId };
            },
        },
    ),
);

// Read the latest value instead of the event payload: queued events can describe an older login.
export function syncUserSession() {
    const stored = readStoredSession();
    if (!stored) return;
    const current = useUserStore.getState();
    if (stored.token === current.token && stored.sessionId === current.sessionId) return;
    const user = stored.token === current.token ? current.user : null;
    useUserStore.setState({ ...stored, user, sessionVersion: current.sessionVersion + 1, isReady: Boolean(user) || !stored.token, isLoading: false, loginOpen: false });
    if (stored.token && !user) void useUserStore.getState().hydrateUser();
}

export function startUserSessionSync() {
    void localforage.removeItem("infinite-canvas:canvas-agent:guest-token").catch(() => {});
    const onStorage = (event: StorageEvent) => {
        if (event.storageArea === window.localStorage && (event.key === AUTH_TOKEN_KEY || event.key === null)) syncUserSession();
    };
    const onVisibility = () => {
        if (document.visibilityState === "visible") syncUserSession();
    };
    window.addEventListener("storage", onStorage);
    window.addEventListener("focus", syncUserSession);
    document.addEventListener("visibilitychange", onVisibility);
    syncUserSession();
    void useUserStore.getState().hydrateUser();
    return () => {
        window.removeEventListener("storage", onStorage);
        window.removeEventListener("focus", syncUserSession);
        document.removeEventListener("visibilitychange", onVisibility);
    };
}
