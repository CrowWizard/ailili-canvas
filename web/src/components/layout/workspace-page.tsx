"use client";

import { useMemo } from "react";
import type { ReactNode } from "react";
import { App, ConfigProvider } from "antd";

import { getWorkspaceTheme } from "@/lib/app-theme";
import { useThemeStore } from "@/stores/use-theme-store";

// A sibling of the scrolling main keeps themed portals outside its clipping boundary.
export function getWorkspacePopupContainer(): HTMLElement {
    return document.querySelector<HTMLElement>("[data-workspace-overlays]") ?? document.body;
}

export function WorkspacePage({ children, fluid = false }: { children: ReactNode; fluid?: boolean }) {
    const mode = useThemeStore((state) => state.theme);
    const { theme, style } = useMemo(() => getWorkspaceTheme(mode === "dark"), [mode]);

    return (
        <ConfigProvider theme={theme} getPopupContainer={getWorkspacePopupContainer}>
            <div className="workspace-surface h-full min-h-0" style={style} data-design="workspace" data-theme={mode}>
                <App className="flex h-full min-h-0 flex-col" message={{ getContainer: getWorkspacePopupContainer }} notification={{ getContainer: getWorkspacePopupContainer }}>
                    {fluid ? children : <main className="min-h-0 min-w-0 flex-1 overflow-y-auto">
                        <div className="w-full space-y-4 px-5 pb-10 min-[721px]:px-10">{children}</div>
                    </main>}
                    <div data-workspace-overlays />
                </App>
            </div>
        </ConfigProvider>
    );
}

export function PageHeader({ title, description, meta, actions }: { title: string; description?: string; meta?: ReactNode; actions?: ReactNode }) {
    return (
        <header className="sticky top-0 z-10 flex min-h-16 flex-col justify-center gap-2 bg-[var(--workspace-page)] py-2.5 sm:flex-row sm:items-center sm:justify-between">
            <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <h1 className="text-base font-medium leading-[22px]">{title}</h1>
                    <div className="text-xs text-[var(--workspace-muted)]" aria-live="polite">{meta}</div>
                </div>
                {description ? <p className="text-xs leading-[18px] text-[var(--workspace-muted)]">{description}</p> : null}
            </div>
            {actions ? <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div> : null}
        </header>
    );
}
