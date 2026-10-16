"use client";

import type { ReactNode } from "react";
import { useEffect, useRef } from "react";
import { usePathname } from "next/navigation";
import { App } from "antd";

import { isCurrentUserSession } from "@/lib/user-scoped-storage";
import { fetchModelDirectory } from "@/services/api/models";
import { fetchUserConfig } from "@/services/api/user-config";
import { defaultUserStorageProvider, defaultUserWebDAVStorageProvider, saveUserStorageProvider, saveUserWebDAVStorageProvider } from "@/services/image-storage";
import { useConfigStore, type AiConfig } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";

export function ClientRootInit({ children }: { children: ReactNode }) {
    const { message } = App.useApp();
    const handledConfigParams = useRef(false);
    const pathname = usePathname();
    const token = useUserStore((state) => state.token);
    const user = useUserStore((state) => state.user);
    const hydrateUser = useUserStore((state) => state.hydrateUser);
    const loadPublicSettings = useConfigStore((state) => state.loadPublicSettings);
    const resetAccountConfig = useConfigStore((state) => state.resetAccountConfig);
    const hydrateAccountConfig = useConfigStore((state) => state.hydrateAccountConfig);
    const publicSettings = useConfigStore((state) => state.publicSettings);
    const channelMode = useConfigStore((state) => state.config.channelMode);
    const updateConfig = useConfigStore((state) => state.updateConfig);
    const setModelDirectory = useConfigStore((state) => state.setModelDirectory);
    const openConfigDialog = useConfigStore((state) => state.openConfigDialog);
    const isLoginPage = pathname === "/login" || pathname === "/admin/login";
    const adminRemoteTokenRef = useRef("");

    useEffect(() => {
        void loadPublicSettings();
    }, [loadPublicSettings]);

    useEffect(() => {
        if (!isLoginPage) void hydrateUser();
    }, [hydrateUser, isLoginPage]);

    useEffect(() => {
        resetAccountConfig();
        if (!token || !user?.id) return;
        void hydrateAccountConfig(token, user.id);
    }, [hydrateAccountConfig, resetAccountConfig, token, user?.id]);

    useEffect(() => {
        if (!token || !user?.id || adminRemoteTokenRef.current === token) return;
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
        void fetchUserConfig(token)
            .then((payload) => {
                if (!isCurrentUserSession(token, userId)) return;
                const syncS3 = payload.modelConfig?.syncStorageConfig === true;
                const syncWebDAV = payload.modelConfig?.syncWebDAVStorageConfig === true;
                if (payload.modelConfig) {
                    Object.entries(payload.modelConfig)
                        .filter(([key]) => !["baseUrl", "apiKey", "models", "imageModels", "videoModels", "textModels", "audioModels", "localChannels", "publicChannels"].includes(key))
                        .forEach(([key, value]) => updateConfig(key as keyof AiConfig, value as never));
                }
                updateConfig("syncStorageConfig", syncS3);
                updateConfig("syncWebDAVStorageConfig", syncWebDAV);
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
            })
            .catch(() => {});
    }, [token, updateConfig, user?.id]);

    useEffect(() => {
        if (handledConfigParams.current) return;
        const searchParams = new URLSearchParams(window.location.search);
        const hasLocalChannelParams = Boolean(searchParams.get("baseUrl") || searchParams.get("baseurl") || searchParams.get("apiKey") || searchParams.get("apikey"));
        if (!hasLocalChannelParams) return;
        if (!publicSettings) return;
        handledConfigParams.current = true;
        searchParams.delete("baseUrl");
        searchParams.delete("baseurl");
        searchParams.delete("apiKey");
        searchParams.delete("apikey");
        window.history.replaceState(null, "", `${window.location.pathname}${searchParams.size ? `?${searchParams}` : ""}${window.location.hash}`);
        openConfigDialog(false);
        message.info("当前仅支持使用云端渠道，URL 中的本地渠道参数已忽略");
    }, [message, openConfigDialog, publicSettings, updateConfig]);

    return <>{children}</>;

}
