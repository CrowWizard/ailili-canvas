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

export function PageHeader({ title, meta, actions }: { title: string; meta?: ReactNode; actions?: ReactNode }) {
    return (
        <header className="sticky top-0 z-10 flex min-h-14 flex-wrap content-center items-center gap-x-4 gap-y-2 py-2 pr-[var(--account-reserve,0px)] [background:var(--workspace-backdrop)]">
            <div className="flex min-w-0 items-center gap-3 whitespace-nowrap">
                <h1 className="!m-0 text-lg font-semibold leading-7">{title}</h1>
                {meta ? <div className="text-xs text-[var(--workspace-muted)]" aria-live="polite">{meta}</div> : null}
            </div>
            {actions ? <div className="flex min-w-0 flex-wrap items-center gap-2">{actions}</div> : null}
        </header>
    );
}
