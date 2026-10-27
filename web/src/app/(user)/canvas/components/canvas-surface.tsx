"use client";

import { useCallback, useMemo, useRef } from "react";
import type { CSSProperties, ReactNode } from "react";
import { App, ConfigProvider, theme as antdTheme } from "antd";
import type { ThemeConfig } from "antd";
import { MotionConfig, useReducedMotion } from "motion/react";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";

export function CanvasSurface({ children }: { children: ReactNode }) {
    const colorTheme = useThemeStore((state) => state.theme);
    const reducedMotion = useReducedMotion();
    const theme = canvasThemes[colorTheme];
    const rootRef = useRef<HTMLDivElement>(null);
    const getPopupContainer = useCallback(() => rootRef.current ?? document.body, []);
    const config = useMemo<ThemeConfig>(() => ({
        inherit: false,
        cssVar: { key: "infinite-canvas-editor" },
        algorithm: colorTheme === "dark" ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
        token: {
            motion: !reducedMotion,
            colorPrimary: theme.action.background,
            colorTextLightSolid: theme.action.foreground,
            controlItemBgHover: theme.toolbar.itemHover,
            controlItemBgActive: theme.toolbar.activeBg,
            colorInfo: theme.status.info,
            colorSuccess: theme.status.success,
            colorWarning: theme.status.warning,
            colorError: theme.status.danger,
            colorText: theme.node.text,
            colorTextSecondary: theme.node.muted,
            colorTextPlaceholder: theme.node.placeholder,
            colorBgBase: theme.node.panel,
            colorBgContainer: theme.node.panel,
            colorBgElevated: theme.toolbar.panel,
            colorBgLayout: theme.canvas.background,
            colorBorder: theme.node.stroke,
            colorBorderSecondary: theme.node.stroke,
            colorFillSecondary: theme.toolbar.itemHover,
            colorBgTextHover: theme.toolbar.itemHover,
            colorBgTextActive: theme.toolbar.activeBg,
            colorBgMask: theme.overlay.mask,
            borderRadius: 8,
            controlHeight: 34,
            controlOutlineWidth: 0,
            boxShadow: theme.overlay.shadow,
            boxShadowSecondary: theme.overlay.shadow,
        },
        components: {
            Button: {
                primaryColor: theme.action.foreground,
                colorPrimaryHover: theme.action.hover,
                colorPrimaryActive: theme.action.background,
                primaryShadow: "none",
                defaultShadow: "none",
            },
            Input: { activeBorderColor: theme.node.activeStroke, activeShadow: "none", errorActiveShadow: "none", warningActiveShadow: "none" },
            Select: { activeBorderColor: theme.node.activeStroke, activeOutlineColor: "transparent" },
            Modal: { contentBg: theme.node.panel, headerBg: theme.node.panel },
            Tooltip: { colorBgSpotlight: theme.node.text, colorTextLightSolid: theme.node.panel },
            Segmented: { trackBg: theme.node.fill, itemSelectedBg: theme.node.panel, itemSelectedColor: theme.node.text },
        },
    }), [colorTheme, reducedMotion, theme]);
    const style: CSSProperties & Record<`--${string}`, string> = {
        colorScheme: colorTheme,
        background: theme.canvas.background,
        color: theme.node.text,
        "--background": theme.canvas.background,
        "--foreground": theme.node.text,
        "--border": theme.node.stroke,
        "--muted-foreground": theme.node.muted,
        "--surface-hover": theme.toolbar.itemHover,
        "--surface-active": theme.toolbar.activeBg,
        "--card": theme.node.panel,
        "--card-foreground": theme.node.text,
        "--popover": theme.toolbar.panel,
        "--popover-foreground": theme.node.text,
        "--muted": theme.node.fill,
        "--accent": theme.toolbar.itemHover,
        "--accent-foreground": theme.node.text,
        "--primary": theme.action.background,
        "--primary-foreground": theme.action.foreground,
        "--secondary": theme.node.fill,
        "--secondary-foreground": theme.node.text,
        "--input": theme.node.stroke,
        "--ring": theme.node.activeStroke,
        "--destructive": theme.status.danger,
        "--workspace-page": theme.canvas.background,
        "--workspace-surface": theme.node.panel,
        "--workspace-surface-muted": theme.node.fill,
        "--workspace-ink": theme.node.text,
        "--workspace-muted": theme.node.muted,
        "--workspace-border": theme.node.stroke,
        "--workspace-hover": theme.toolbar.itemHover,
        "--workspace-active": theme.toolbar.activeBg,
        "--workspace-selected": theme.toolbar.activeBg,
        "--workspace-ring": theme.node.activeStroke,
        "--canvas-panel": theme.node.panel,
        "--canvas-ink": theme.node.text,
        "--canvas-muted": theme.node.muted,
        "--canvas-hover": theme.toolbar.itemHover,
        "--canvas-selected": theme.toolbar.activeBg,
        "--canvas-danger": theme.status.danger,
        "--canvas-shadow": theme.overlay.shadow,
    };

    return (
        <div ref={rootRef} className="canvas-surface h-full min-h-0" data-canvas-theme={colorTheme} style={style}>
            <ConfigProvider theme={config} getPopupContainer={getPopupContainer} getTargetContainer={getPopupContainer}>
                <App className="h-full min-h-0" message={{ getContainer: getPopupContainer }} notification={{ getContainer: getPopupContainer }}>
                    <MotionConfig reducedMotion="user">{children}</MotionConfig>
                </App>
            </ConfigProvider>
            <style>{`
                .canvas-surface :is(button:not([role="combobox"]), a, input[type="checkbox"], input[type="radio"], [role="button"]):focus-visible {
                    outline: 2px solid var(--ring);
                    outline-offset: 3px;
                }
                .canvas-surface :is(input:not([type="checkbox"]):not([type="radio"]), textarea, select, [role="combobox"]):focus-visible {
                    outline: none;
                }
                .canvas-surface main[aria-labelledby="canvas-editor-title"] :is(input:not([type]), input[type="text"], input[type="search"], input[type="number"], textarea, [contenteditable="true"]):is(:focus, :focus-visible) {
                    outline: none;
                    box-shadow: none;
                }
                .canvas-surface main[aria-labelledby="canvas-editor-title"] :is(.ant-input-outlined, .ant-input-affix-wrapper-outlined):not(.ant-input-status-error):not(.ant-input-status-warning):is(:hover, :focus, :focus-within) {
                    border-color: var(--border);
                    box-shadow: none;
                }
                .canvas-surface .canvas-topbar .ant-btn {
                    background: transparent;
                    border-color: transparent;
                    box-shadow: none;
                    border-radius: 6px;
                }
                .canvas-surface .canvas-topbar .ant-btn:not(:disabled):hover {
                    background: var(--canvas-hover);
                }
                @media (prefers-reduced-motion: reduce) {
                    .canvas-surface *, .canvas-surface *::before, .canvas-surface *::after {
                        animation: none;
                        transition: none;
                        scroll-behavior: auto;
                    }
                }
            `}</style>
        </div>
    );
}
