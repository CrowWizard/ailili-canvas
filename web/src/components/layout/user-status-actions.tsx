"use client";
import { ControlledImage } from "@/components/controlled-media";

import type { CSSProperties, RefObject } from "react";
import { useEffect, useState } from "react";
import { App, Avatar, Dropdown, Tooltip } from "antd";
import { BookOpen, Cloud, Keyboard, LogOut, Settings2, Shield } from "lucide-react";
import type { ItemType } from "antd/es/menu/interface";
import Link from "next/link";

import { AnimatedThemeToggler } from "@/components/ui/animated-theme-toggler";
import { AgentSkillsModal } from "@/components/layout/agent-skills-modal";
import { StorageUsageModal } from "@/components/layout/storage-usage-modal";

import { CreditSymbol } from "@/constant/credits";

import { canvasThemes } from "@/lib/canvas-theme";
import { formatBytes } from "@/lib/image-utils";
import { useConfigStore } from "@/stores/use-config-store";
import { useAgentSkillStore } from "@/stores/use-agent-skill-store";
import { useStorageUsageStore } from "@/stores/use-storage-usage-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { useUserStore } from "@/stores/use-user-store";
import { getErrorMessage } from "@/lib/error-message";

type UserStatusActionsProps = {
    showConfig?: boolean;
    variant?: "default" | "canvas";
    onOpenShortcuts?: () => void;
    accountOpen?: boolean;
    onAccountOpenChange?: (open: boolean) => void;
    accountRef?: RefObject<HTMLDivElement | null>;
    getPopupContainer?: (node: HTMLElement) => HTMLElement;
};

export function UserStatusActions({ showConfig = true, variant = "default", onOpenShortcuts, accountOpen, onAccountOpenChange, accountRef, getPopupContainer }: UserStatusActionsProps) {
    const { message } = App.useApp();
    const theme = useThemeStore((state) => state.theme);
    const setTheme = useThemeStore((state) => state.setTheme);
    const user = useUserStore((state) => state.user);
    const logout = useUserStore((state) => state.logout);
    const requestLogin = useUserStore((state) => state.requestLogin);
    const openConfigDialog = useConfigStore((state) => state.openConfigDialog);
    const setManageDialogOpen = useAgentSkillStore((state) => state.setManageDialogOpen);
    const usedBytes = useStorageUsageStore((state) => state.usage?.usedBytes);
    const storageLoading = useStorageUsageStore((state) => state.loading);
    const storageError = useStorageUsageStore((state) => state.error);
    const loadUsage = useStorageUsageStore((state) => state.load);
    const [storageOpen, setStorageOpen] = useState(false);
    useEffect(() => {
        if (user) void loadUsage();
        else useStorageUsageStore.setState({ usage: null, loading: false, error: null });
    }, [user, loadUsage]);
    const canvasTheme = canvasThemes[theme];
    const userName = user?.displayName || user?.username || "";
    const credits = user?.credits ?? 0;
    const frozenCredits = user?.frozenCredits ?? 0;
    const availableCredits = user?.availableCredits ?? credits - frozenCredits;
    const avatarUrl = user?.avatarUrl?.trim();
    const avatarText = (userName.trim()[0] || "U").toUpperCase();
    const naturalIconClass = "inline-flex size-9 shrink-0 items-center justify-center rounded-md text-stone-600 transition hover:bg-stone-100 hover:text-stone-950 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-stone-500 focus-visible:ring-offset-2 dark:text-stone-300 dark:hover:bg-stone-800 dark:hover:text-white dark:focus-visible:ring-stone-300 dark:focus-visible:ring-offset-stone-950 [&_svg]:size-4";
    const iconStyle: CSSProperties | undefined = variant === "canvas" ? { color: canvasTheme.node.text } : undefined;

    const avatarStyle: CSSProperties | undefined = variant === "canvas" ? { borderColor: canvasTheme.toolbar.border, color: canvasTheme.node.text, background: "transparent" } : undefined;
    const menuItems: ItemType[] = [
        { key: "user", disabled: true, label: <span className="font-medium text-current">{userName}</span> },
        { key: "balance", disabled: true, label: <span className="text-xs tabular-nums">总额 {credits.toLocaleString()} · 冻结 {frozenCredits.toLocaleString()} · 可用 {availableCredits.toLocaleString()} 点</span> },
        { key: "storage", icon: <Cloud className="size-4" />, label: `云存储 ${storageError ? "加载失败" : storageLoading || usedBytes === undefined ? "加载中…" : formatBytes(usedBytes) || "0 B"}`, onClick: () => setStorageOpen(true) },
        { key: "settings", icon: <Settings2 className="size-4" />, label: "用户设置", onClick: () => openConfigDialog(false) },
        { key: "skills", icon: <BookOpen className="size-4" />, label: "我的技能", onClick: () => setManageDialogOpen(true) },
        ...(user?.role === "admin" ? [{ key: "admin", icon: <Shield className="size-4" />, label: <Link href="/admin">管理后台</Link> }] : []),
        ...(onOpenShortcuts ? [{ key: "shortcuts", icon: <Keyboard className="size-4" />, label: "快捷键", onClick: onOpenShortcuts }] : []),
        { type: "divider" },
        { key: "logout", icon: <LogOut className="size-4" />, label: "退出登录", onClick: () => { void logout().catch((error) => message.error(getErrorMessage(error, "退出登录失败"))); } },
    ];

    return (
        <>
            <div className="inline-flex shrink-0 items-center gap-1">
                {showConfig ? (
                <button type="button" className={naturalIconClass} style={iconStyle} onClick={() => openConfigDialog(false)} aria-label="配置" title="配置">
                    <Settings2 className="size-4" />
                </button>
                ) : null}
                <AnimatedThemeToggler theme={theme} onThemeChange={setTheme} className={naturalIconClass} style={iconStyle} aria-label={theme === "dark" ? "切换到浅色主题" : "切换到深色主题"} title={theme === "dark" ? "切换到浅色主题" : "切换到深色主题"} />

            {variant === "canvas" && user ? (
                <Tooltip title={<div>总余额：{credits.toLocaleString()} 点<br />冻结：{frozenCredits.toLocaleString()} 点<br />可用：{availableCredits.toLocaleString()} 点<br />冻结用于预授权，结算按实际用量多退少补。</div>} placement="bottom">
                    <div className="flex h-8 shrink-0 items-center gap-1.5 px-1.5 text-xs font-medium tabular-nums opacity-75 transition hover:opacity-100" style={{ color: canvasTheme.node.text }}>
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
                <button type="button" onClick={requestLogin} className="inline-flex h-9 items-center justify-center rounded-md px-3 text-sm font-medium text-stone-600 transition hover:bg-stone-100 hover:text-stone-950 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-stone-500 focus-visible:ring-offset-2 dark:text-stone-300 dark:hover:bg-stone-800 dark:hover:text-stone-100 dark:focus-visible:ring-stone-300 dark:focus-visible:ring-offset-stone-950" style={iconStyle}>
                    登录
                </button>
            ) : null}
            {user ? (
                <div ref={accountRef}>
                    <Dropdown open={accountOpen} onOpenChange={onAccountOpenChange} trigger={["click"]} placement="bottomRight" getPopupContainer={getPopupContainer} styles={{ root: { minWidth: 150 } }} menu={{ items: menuItems }}>
                        <button type="button" className="flex size-9 shrink-0 items-center justify-center rounded-full bg-transparent p-0 text-[0] leading-[0] transition hover:bg-stone-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-stone-500 focus-visible:ring-offset-2 dark:hover:bg-stone-800 dark:focus-visible:ring-stone-300 dark:focus-visible:ring-offset-stone-950" aria-label="账户菜单">
                            <Avatar
                                size={24}
                                src={avatarUrl ? <ControlledImage src={avatarUrl} alt={userName} referrerPolicy="no-referrer" /> : undefined}
                                alt={userName}
                                className="!flex !items-center !justify-center border border-stone-300 bg-transparent text-[11px] font-semibold text-stone-800 transition hover:border-stone-500 hover:text-stone-950 dark:border-stone-700 dark:text-stone-100 dark:hover:border-stone-400 dark:hover:text-white"
                                style={avatarStyle}
                            >
                                {avatarText}
                            </Avatar>
                        </button>
                    </Dropdown>
                </div>
            ) : null}
            </div>
            <AgentSkillsModal />
            <StorageUsageModal open={storageOpen} onClose={() => setStorageOpen(false)} />
        </>
    );
}
