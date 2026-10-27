import type { CSSProperties } from "react";
import type { ThemeConfig } from "antd";
import { theme as antdTheme } from "antd";


export const adminLayoutStyle = {
    siderWidth: 232,
    headerHeight: 56,
    brandHeight: 64,
    menu: { borderInlineEnd: 0, padding: "12px 8px", fontSize: 14 } satisfies CSSProperties,
    menuItem: { height: 36, lineHeight: "36px", marginBlock: 4, borderRadius: 6 } satisfies CSSProperties,
};


export function getWorkspaceTheme(dark: boolean): { theme: ThemeConfig; style: CSSProperties } {
    const color = dark ? {
        page: "#0a0a0a", surface: "#181818", mutedSurface: "#202020", ink: "#f5f5f5", muted: "#a3a3a3", border: "#2d2d2d",
        hover: "#262626", active: "#333333", selected: "#303030", action: "#f5f5f5", actionText: "#0a0a0a", actionHover: "#ffffff",
        success: "#4ade80", warning: "#fbbf24", error: "#f87171", info: "#60a5fa",
    } : {
        page: "#ffffff", surface: "#ffffff", mutedSurface: "#fafafa", ink: "#171717", muted: "#737373", border: "#e5e5e5",
        hover: "#f5f5f5", active: "#e5e5e5", selected: "#ededed", action: "#171717", actionText: "#ffffff", actionHover: "#000000",
        success: "#16a34a", warning: "#d97706", error: "#dc2626", info: "#2563eb",
    };
    const style: CSSProperties & Record<`--workspace-${string}`, string> = {
        "--workspace-page": color.page,
        "--workspace-navigation": dark ? color.surface : color.mutedSurface,
        "--workspace-surface": color.surface,
        "--workspace-surface-muted": color.mutedSurface,
        "--workspace-ink": color.ink,
        "--workspace-muted": color.muted,
        "--workspace-border": color.border,
        "--workspace-hover": color.hover,
        "--workspace-active": color.active,
        "--workspace-selected": color.selected,
        "--workspace-ring": color.ink,
    };
    return {
        style,
        theme: {
            inherit: false,
            algorithm: dark ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
            cssVar: { key: "infinite-canvas-workspace" },
            token: {
                colorPrimary: color.action,
                colorPrimaryHover: color.actionHover,
                colorPrimaryActive: color.action,
                colorTextLightSolid: color.actionText,
                colorText: color.ink,
                colorTextHeading: color.ink,
                colorTextSecondary: color.muted,
                colorTextDescription: color.muted,
                colorBgBase: color.page,
                colorBgLayout: color.page,
                colorBgContainer: color.surface,
                colorBgElevated: color.surface,
                colorBorder: color.border,
                colorBorderSecondary: color.border,
                colorFillTertiary: color.hover,
                controlItemBgHover: color.hover,
                controlItemBgActive: color.selected,
                colorSuccess: color.success,
                colorWarning: color.warning,
                colorError: color.error,
                colorInfo: color.info,
                colorLink: color.ink,
                fontFamily: '"SF Pro Display","SF Pro Text","PingFang SC","Microsoft YaHei","Helvetica Neue",sans-serif',
                fontSize: 14,
                lineHeight: 1.5,
                borderRadius: 12,
                controlHeight: 38,
                controlHeightSM: 30,
                controlHeightLG: 44,
                controlOutlineWidth: 0,
                motionDurationFast: "0.12s",
                motionDurationMid: "0.18s",
            },
            components: {
                Button: { primaryShadow: "none", defaultShadow: "none", defaultHoverColor: color.ink, defaultHoverBorderColor: color.ink },
                Input: { activeBorderColor: color.ink, hoverBorderColor: color.ink, activeShadow: "none", errorActiveShadow: "none", warningActiveShadow: "none" },
                Select: { activeBorderColor: color.ink, activeOutlineColor: "transparent", optionActiveBg: color.hover, optionSelectedBg: color.selected, optionSelectedColor: color.ink },
                Card: { borderRadiusLG: 16, boxShadowTertiary: "none" },
                Modal: { borderRadiusLG: 20, contentBg: color.surface, headerBg: color.surface },
                Drawer: { colorBgElevated: color.surface },
                Switch: { colorPrimary: color.info, colorPrimaryHover: color.info },
            },
        },
    };
}

export function getAdminThemeConfig(dark: boolean): ThemeConfig {
    const { theme } = getWorkspaceTheme(dark);
    return {
        ...theme,
        cssVar: { key: "infinite-canvas-admin" },
        token: { ...theme.token, fontSize: 13, borderRadius: 6, controlHeight: 32, controlHeightSM: 28, controlHeightLG: 38 },
        components: {
            ...theme.components,
            Card: { borderRadiusLG: 10, boxShadowTertiary: "none", headerFontSize: 14, paddingLG: 16 },
            Table: { borderRadius: 8, cellPaddingBlock: 10, cellPaddingInline: 12, cellPaddingBlockSM: 8, headerBorderRadius: 8 },
            Form: { itemMarginBottom: 16 },
            Modal: { ...theme.components?.Modal, borderRadiusLG: 16 },
        },
    };
}
