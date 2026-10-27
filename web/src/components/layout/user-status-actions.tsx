"use client";
import { ControlledImage } from "@/components/controlled-media";

import type { CSSProperties, RefObject } from "react";
import { App, Avatar, Dropdown, Tooltip } from "antd";
import { Keyboard, LogOut, Settings2, Shield, Gift, WalletCards } from "lucide-react";
import type { ItemType } from "antd/es/menu/interface";
import Link from "next/link";

import { AnimatedThemeToggler } from "@/components/ui/animated-theme-toggler";

import { CreditSymbol } from "@/constant/credits";

import { canvasThemes } from "@/lib/canvas-theme";
import { useUserSettingsStore } from "@/stores/use-user-settings-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { useUserStore } from "@/stores/use-user-store";
import { getErrorMessage } from "@/lib/error-message";

type UserStatusActionsProps = {
    className?: string;
    showConfig?: boolean;
    variant?: "default" | "canvas";
    onOpenShortcuts?: () => void;
    accountOpen?: boolean;
    onAccountOpenChange?: (open: boolean) => void;
    accountRef?: RefObject<HTMLDivElement | null>;
    getPopupContainer?: (node: HTMLElement) => HTMLElement;
};

export function UserStatusActions({ className = "", showConfig = true, variant = "default", onOpenShortcuts, accountOpen, onAccountOpenChange, accountRef, getPopupContainer }: UserStatusActionsProps) {
    const { message } = App.useApp();
    const theme = useThemeStore((state) => state.theme);
    const setTheme = useThemeStore((state) => state.setTheme);
    const user = useUserStore((state) => state.user);
    const logout = useUserStore((state) => state.logout);
    const requestLogin = useUserStore((state) => state.requestLogin);
    const openSettings = useUserSettingsStore((state) => state.open);
    const canvasTheme = canvasThemes[theme];
    const userName = user?.displayName || user?.username || "";
    const credits = user?.credits ?? 0;
    const frozenCredits = user?.frozenCredits ?? 0;
    const availableCredits = user?.availableCredits ?? credits - frozenCredits;
    const avatarUrl = user?.avatarUrl?.trim();
    const avatarText = (userName.trim()[0] || "U").toUpperCase();
    const naturalIconClass = "inline-flex size-9 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring [&_svg]:size-4";
    const iconStyle: CSSProperties | undefined = variant === "canvas" ? { color: canvasTheme.node.text } : undefined;

    const avatarStyle: CSSProperties | undefined = variant === "canvas" ? { borderColor: canvasTheme.toolbar.border, color: canvasTheme.node.text, background: "transparent" } : undefined;
    const menuItems: ItemType[] = [
        { key: "user", disabled: true, label: <span className="font-medium text-current">{userName}</span> },
        { key: "balance", disabled: true, label: <span className="text-xs tabular-nums">总额 {credits.toLocaleString()} · 冻结 {frozenCredits.toLocaleString()} · 可用 {availableCredits.toLocaleString()} 点</span> },
        { key: "settings", icon: <Settings2 className="size-4" />, label: "用户设置", onClick: () => openSettings() },
        { key: "promotion", icon: <Gift className="size-4" />, label: "推广与充值", onClick: () => openSettings("promotion") },
        { key: "credits", icon: <WalletCards className="size-4" />, label: "算力点明细", onClick: () => openSettings("credits") },
        ...(user?.role === "admin" ? [{ key: "admin", icon: <Shield className="size-4" />, label: <Link href="/admin">管理后台</Link> }] : []),
        { type: "divider" },
        { key: "logout", icon: <LogOut className="size-4" />, label: "退出登录", onClick: () => { void logout().catch((error) => message.error(getErrorMessage(error, "退出登录失败"))); } },
    ];

    return (
            <div className={`inline-flex shrink-0 items-center gap-1 ${className}`}>
                {showConfig ? (
                <button type="button" className={naturalIconClass} style={iconStyle} onClick={() => openSettings("models")} aria-label="配置" title="配置">
                    <Settings2 className="size-4" />
                </button>
                ) : null}
                <AnimatedThemeToggler theme={theme} onThemeChange={setTheme} className={naturalIconClass} style={iconStyle} aria-label={theme === "dark" ? "切换到浅色主题" : "切换到深色主题"} title={theme === "dark" ? "切换到浅色主题" : "切换到深色主题"} />

            {variant === "canvas" && user ? (
                <Tooltip title={<div>总余额：{credits.toLocaleString()} 点<br />冻结：{frozenCredits.toLocaleString()} 点<br />可用：{availableCredits.toLocaleString()} 点<br />冻结用于预授权，结算按实际用量多退少补。</div>} placement="bottom">
                    <div className="hidden h-8 shrink-0 items-center gap-1.5 px-1.5 text-xs font-medium tabular-nums opacity-75 transition hover:opacity-100 sm:flex" style={{ color: canvasTheme.node.text }}>
                        <CreditSymbol className="text-sm leading-none" />
                        <span aria-label={`可用 ${availableCredits} 点，冻结 ${frozenCredits} 点，总余额 ${credits} 点`}>{availableCredits.toLocaleString()} 可用{frozenCredits > 0 ? ` · ${frozenCredits.toLocaleString()} 冻结` : ""}</span>
                    </div>
                </Tooltip>
            ) : null}
            {!user && onOpenShortcuts ? (
                <button type="button" className={naturalIconClass} style={iconStyle} onClick={onOpenShortcuts} aria-label="快捷键" title="快捷键">
                    <Keyboard className="size-4" />
                </button>
            ) : null}
            {!user ? (
                <button type="button" onClick={requestLogin} className="inline-flex h-9 items-center justify-center rounded-md px-3 text-sm font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring" style={iconStyle}>
                    登录
                </button>
            ) : null}
            {user ? (
                <div ref={accountRef}>
                    <Dropdown open={accountOpen} onOpenChange={onAccountOpenChange} trigger={["click"]} placement="bottomRight" getPopupContainer={getPopupContainer} styles={{ root: { minWidth: 150 } }} menu={{ items: menuItems }}>
                        <button type="button" className="flex size-9 shrink-0 items-center justify-center rounded-full bg-transparent p-0 text-[0] leading-[0] transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring" aria-label="账户菜单">
                            <Avatar
                                size={24}
                                src={avatarUrl ? <ControlledImage src={avatarUrl} alt={userName} referrerPolicy="no-referrer" /> : undefined}
                                alt={userName}
                                className="border border-border bg-transparent text-[11px] font-semibold text-foreground"
                                style={avatarStyle}
                            >
                                {avatarText}
                            </Avatar>
                        </button>
                    </Dropdown>
                </div>
            ) : null}
            </div>
    );
}
