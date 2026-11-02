"use client";

import { createContext, useContext, useMemo, useRef, type ReactNode } from "react";
import { ConfigProvider } from "antd";

import { getWorkspaceTheme } from "@/lib/app-theme";
import { useThemeStore, type ThemeName } from "@/stores/use-theme-store";

const ForcedThemeContext = createContext<ThemeName | null>(null);

export function useResolvedTheme() {
    const storedTheme = useThemeStore((state) => state.theme);
    return useContext(ForcedThemeContext) ?? storedTheme;
}

// Immersive dark pages keep their controls and popups dark without changing the saved theme.
export function ForceDarkTheme({ children, className, "data-login-composer": loginComposer }: { children: ReactNode; className?: string; "data-login-composer"?: boolean }) {
    const containerRef = useRef<HTMLDivElement>(null);
    const { theme, style } = useMemo(() => getWorkspaceTheme(true), []);

    return (
        <ForcedThemeContext.Provider value="dark">
            <ConfigProvider theme={theme} getPopupContainer={() => containerRef.current ?? document.body}>
                <div ref={containerRef} className={`dark ${className ?? ""}`} style={style} data-login-composer={loginComposer}>{children}</div>
            </ConfigProvider>
        </ForcedThemeContext.Provider>
    );
}
