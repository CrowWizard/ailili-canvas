"use client";

import type { ReactNode } from "react";
import { useEffect, useRef } from "react";
import { App } from "antd";

import { isCurrentUserSession } from "@/lib/user-scoped-storage";
import { fetchModelDirectory } from "@/services/api/models";
import { fetchUserConfig, userModelConfigSnapshot } from "@/services/api/user-config";
import { defaultUserStorageProvider, defaultUserWebDAVStorageProvider, saveUserStorageProvider, saveUserWebDAVStorageProvider } from "@/services/image-storage";
import { useConfigStore, type AiConfig } from "@/stores/use-config-store";
import { useUserSettingsStore } from "@/stores/use-user-settings-store";
import { startUserSessionSync, useUserStore } from "@/stores/use-user-store";
import { subscribeBusinessChanges } from "@/services/business-events";
import { useAssetStore } from "@/stores/use-asset-store";
import { useAgentSkillStore } from "@/stores/use-agent-skill-store";

export function ClientRootInit({ children }: { children: ReactNode }) {
    const { message } = App.useApp();
    const handledConfigParams = useRef(false);
    const token = useUserStore((state) => state.token);
    const user = useUserStore((state) => state.user);
    const resetAccountConfig = useConfigStore((state) => state.resetAccountConfig);
    const hydrateAccountConfig = useConfigStore((state) => state.hydrateAccountConfig);
    const loadPublicSettings = useConfigStore((state) => state.loadPublicSettings);
    const channelMode = useConfigStore((state) => state.config.channelMode);
    const updateConfig = useConfigStore((state) => state.updateConfig);
    const setModelDirectory = useConfigStore((state) => state.setModelDirectory);
    const openUserSettings = useUserSettingsStore((state) => state.open);
    const adminRemoteTokenRef = useRef("");
    const configHydrationRef = useRef<Promise<void>>(Promise.resolve());

    useEffect(() => startUserSessionSync(), []);

    useEffect(() => {
        resetAccountConfig();
        if (!token || !user?.id || user.role === "guest") return;
        const userId = user.id;
        let cancelled = false;
        configHydrationRef.current = hydrateAccountConfig(token, userId);
        void configHydrationRef.current.then(() => {
            if (!cancelled && isCurrentUserSession(token, userId)) return loadPublicSettings();
        }).catch(() => {});
        return () => { cancelled = true; };
    }, [hydrateAccountConfig, loadPublicSettings, resetAccountConfig, token, user?.id, user?.role]);

    useEffect(() => {
        if (!token || !user?.id) { adminRemoteTokenRef.current = ""; return; }
        if (adminRemoteTokenRef.current === token) return;
        const userId = user.id;
        adminRemoteTokenRef.current = token;
        if (channelMode !== "remote") updateConfig("channelMode", "remote");
        void fetchModelDirectory(token)
            .then((directory) => {
                if (!isCurrentUserSession(token, userId)) return;
                setModelDirectory(directory);
            })
            .catch(() => {});
    }, [channelMode, token, updateConfig, setModelDirectory, user?.id]);

    useEffect(() => {
        if (!token || !user?.id) return;
        const userId = user.id;
        let cancelled = false;
        let loadSequence = 0;
        const reloadConfig = async () => {
            const sequence = ++loadSequence;
            await configHydrationRef.current;
            const snapshot = await fetchUserConfig(token);
            const payload = snapshot.data;
            if (cancelled || sequence !== loadSequence || !isCurrentUserSession(token, userId)) return;
            const confirmedRevision = useConfigStore.getState().serverRevision;
            if (confirmedRevision !== undefined && snapshot.revision < confirmedRevision) return;
                const syncS3 = payload.modelConfig?.syncStorageConfig === true;
                const syncWebDAV = payload.modelConfig?.syncWebDAVStorageConfig === true;
                if (payload.modelConfig && useUserSettingsStore.getState().activeTab !== "models") {
                    Object.entries(userModelConfigSnapshot(payload.modelConfig)).forEach(([key, value]) => updateConfig(key as keyof AiConfig, value as never));
                }
                if (useUserSettingsStore.getState().activeTab !== "models") {
                    updateConfig("syncStorageConfig", syncS3);
                    updateConfig("syncWebDAVStorageConfig", syncWebDAV);
                    useConfigStore.setState({ serverRevision: snapshot.revision });
                }
                if (syncS3 && payload.storageProvider?.s3) {
                    saveUserStorageProvider({
                        ...defaultUserStorageProvider(),
                        ...payload.storageProvider.s3,
                        type: "s3",
                    });
                }
                if (syncWebDAV && payload.storageProvider?.webdav) {
                    saveUserWebDAVStorageProvider({
                        ...defaultUserWebDAVStorageProvider(),
                        ...payload.storageProvider.webdav,
                        type: "webdav",
                    });
                }
        };
        void reloadConfig().catch(() => {});
        const unsubscribe = subscribeBusinessChanges((change) => {
            if (change.resource === "config" || change.resource === "all") void reloadConfig().catch(() => {});
            if (change.resource === "assets" || change.resource === "all") {
                void useAssetStore.getState().hydrateAccountAssets(token, userId).catch(() => { if (!cancelled && isCurrentUserSession(token, userId)) message.warning("素材更新读取失败，请点击素材页刷新重试"); });
            }
            if (change.resource === "skills" || change.resource === "all") void useAgentSkillStore.getState().loadSkills(token).catch(() => {});
        });
        return () => { cancelled = true; unsubscribe(); };
    }, [token, updateConfig, user?.id, message]);

    useEffect(() => {
        if (handledConfigParams.current) return;
        const searchParams = new URLSearchParams(window.location.search);
        const hasLocalChannelParams = Boolean(searchParams.get("baseUrl") || searchParams.get("baseurl") || searchParams.get("apiKey") || searchParams.get("apikey"));
        if (!hasLocalChannelParams) return;
        handledConfigParams.current = true;
        searchParams.delete("baseUrl");
        searchParams.delete("baseurl");
        searchParams.delete("apiKey");
        searchParams.delete("apikey");
        window.history.replaceState(null, "", `${window.location.pathname}${searchParams.size ? `?${searchParams}` : ""}${window.location.hash}`);
        openUserSettings("models", false);
        message.info("当前仅支持使用云端渠道，URL 中的本地渠道参数已忽略");
    }, [message, openUserSettings, updateConfig]);

    return <>{children}</>;

}
