"use client";

import * as React from "react";
import type { ReactNode } from "react";
import { useEffect, useMemo } from "react";
import { ProConfigProvider } from "@ant-design/pro-components";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { App, ConfigProvider } from "antd";
import zhCN from "antd/locale/zh_CN";

import { ClientRootInit } from "@/components/layout/client-root-init";
import { LoginModal } from "@/components/layout/login-modal";
import { getWorkspaceTheme } from "@/lib/app-theme";
import { useConfigStore } from "@/stores/use-config-store";
import { useAgentSkillStore } from "@/stores/use-agent-skill-store";
import { useUserStore } from "@/stores/use-user-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { UserSettingsModal } from "@/components/layout/user-settings-modal";
import { LogoLoader } from "@/components/logo-loader";
import { useUserSettingsStore } from "@/stores/use-user-settings-store";
type ReactRuntimeGlobal = typeof globalThis & { React?: typeof React };
const reactRuntimeGlobal = globalThis as ReactRuntimeGlobal;
if (!reactRuntimeGlobal.React) reactRuntimeGlobal.React = React;

const queryClient = new QueryClient({
    defaultOptions: {
        queries: {
            staleTime: 30_000,
            retry: false,
            refetchOnWindowFocus: false,
        },
    },
});

export function AppProviders({ children }: { children: ReactNode }) {
    const theme = useThemeStore((state) => state.theme);
    const dark = theme === "dark";
    const workspace = useMemo(() => getWorkspaceTheme(dark), [dark]);

    useEffect(() => useUserStore.subscribe((state, previous) => {
        if (state.token === previous.token && state.user?.id === previous.user?.id) return;
        queryClient.clear();
        useAgentSkillStore.setState({ skills: [], selectedIds: [], isLoading: false });
        useConfigStore.getState().resetAccountConfig();
        useUserSettingsStore.getState().close();
    }), []);

    useEffect(() => {
        document.documentElement.classList.toggle("dark", dark);
        document.documentElement.style.colorScheme = theme;
        for (const [name, value] of Object.entries(workspace.style)) document.documentElement.style.setProperty(name, String(value));
    }, [dark, theme, workspace]);

    return (
            <ConfigProvider locale={zhCN} theme={workspace.theme} spin={{ indicator: <LogoLoader size={20} /> }}>
            <ProConfigProvider dark={dark}>
                <App className="workspace-surface h-full" style={workspace.style}>
                    <QueryClientProvider client={queryClient}>
                        <ClientRootInit>{children}<LoginModal /><UserSettingsModal /></ClientRootInit>
                    </QueryClientProvider>
                </App>
            </ProConfigProvider>
        </ConfigProvider>
    );
}
