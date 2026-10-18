"use client";

import { App, Drawer, Grid } from "antd";
import { GithubOutlined } from "@ant-design/icons";
import { FocusScope } from "@radix-ui/react-focus-scope";
import { Cloud, Home, Library, PanelLeftClose, PanelLeftOpen, Plus, Workflow } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";

import { useCanvasStore } from "@/app/(user)/canvas/stores/use-canvas-store";
import { AppConfigModal } from "@/components/layout/app-config-modal";
import { StorageUsageModal } from "@/components/layout/storage-usage-modal";
import { formatBytes } from "@/lib/image-utils";
import { UserStatusActions } from "@/components/layout/user-status-actions";
import { navigationTools } from "@/constant/navigation-tools";
import { useStorageUsageStore } from "@/stores/use-storage-usage-store";
import { useUserStore } from "@/stores/use-user-store";
import { useWorkspaceStore } from "@/stores/use-workspace-store";
import styles from "./app-workspace-shell.module.css";

const workspaceLinks = [
    { href: "/", label: "首页", icon: Home },
    ...navigationTools.map((tool) => ({ href: `/${tool.slug}`, label: tool.label, icon: tool.icon })),
    { href: "/workflows", label: "创作工作流", icon: Workflow },
    { href: "/asset-library", label: "素材库", icon: Library },
];

export function AppWorkspaceShell({ children }: { children: ReactNode }) {
    const pathname = usePathname();
    const projectId = useSearchParams().get("id");
    const router = useRouter();
    const { message } = App.useApp();
    const screens = Grid.useBreakpoint();
    const [mobileOpen, setMobileOpen] = useState(false);
    const [storageOpen, setStorageOpen] = useState(false);
    const collapsed = useWorkspaceStore((state) => state.sidebarCollapsed);
    const setCollapsed = useWorkspaceStore((state) => state.setSidebarCollapsed);
    const user = useUserStore((state) => state.user);
    const hydrated = useCanvasStore((state) => state.hydrated);
    const isHome = pathname === "/";
    const fullscreen = /^\/canvas\/[^/]+/.test(pathname) || (pathname === "/canvas" && Boolean(projectId));

    useEffect(() => { void useWorkspaceStore.persist.rehydrate(); }, []);
    useEffect(() => { if (screens.lg) setMobileOpen(false); }, [screens.lg]);

    const createCanvas = () => {
        const account = useUserStore.getState();
        if (!account.token || !account.user?.id) { account.requestLogin(); return; }
        if (!hydrated) { message.info("画布数据正在加载，请稍后再试"); return; }
        const canvas = useCanvasStore.getState();
        const id = canvas.createProject(`灵犀画布 ${canvas.projects.length + 1}`);
        setMobileOpen(false);
        router.push(`/canvas?id=${encodeURIComponent(id)}`);
    };

    const identity = user ? <div className={styles.identity}><span className="truncate" title={user.displayName || user.username}>{user.displayName || user.username}</span><span className="text-xs text-muted-foreground tabular-nums">{(user.availableCredits ?? user.credits - (user.frozenCredits ?? 0)).toLocaleString()} 可用算力点</span></div> : null;

    const sidebar = (compact: boolean) => <div className={styles.sidebarContent} data-collapsed={compact}>
        <div className={styles.brandRow}>
            {!compact ? <Link href="/" onClick={() => setMobileOpen(false)} className={styles.brand} aria-label="灵犀画布首页">
                <span className={styles.brandMark} aria-hidden />
                <span>灵犀画布</span>
            </Link> : null}
            <button type="button" className={`${styles.iconButton} ${styles.collapseButton}`} aria-label={compact ? "展开侧栏菜单" : screens.lg ? "收起侧栏" : "关闭导航"} title={compact ? "展开侧栏菜单" : "收起侧栏"} onClick={() => screens.lg ? setCollapsed(!compact) : setMobileOpen(false)} aria-expanded={!compact}>
                {compact ? <PanelLeftOpen className="size-5" /> : <PanelLeftClose className="size-5" />}
            </button>
        </div>
        <nav aria-label="工作区导航" className={styles.navigation}>
            <div className={styles.createGroup}>
                <button type="button" onClick={createCanvas} className={styles.createButton} aria-label="新建画布" title={compact ? "新建画布" : undefined}>
                    <Plus className="size-5 shrink-0" aria-hidden />
                    {!compact ? <span>新建画布</span> : null}
                </button>
            </div>
            <div className={styles.linkGroup}>
                {workspaceLinks.map(({ href, label, icon: Icon }) => {
                    const active = href === "/" ? pathname === href : pathname === href || pathname.startsWith(`${href}/`);
                    const props = { className: styles.navLink, "aria-current": active ? "page" as const : undefined, "aria-label": label, title: compact ? label : undefined, onClick: () => setMobileOpen(false) };
                    const content = <><Icon className="size-5 shrink-0" aria-hidden />{!compact ? <span className="truncate">{label}</span> : null}</>;
                    return href === "/canvas" ? <a key={href} href={href} {...props}>{content}</a> : <Link key={href} href={href} {...props}>{content}</Link>;
                })}
            </div>
        </nav>
        <footer className={styles.footer}>
            <StorageSpaceButton compact={compact} onOpen={() => { setMobileOpen(false); setStorageOpen(true); }} />
            <div className={styles.footerTools}>
                <a href="https://github.com/CrowWizard/ailili-canvas" target="_blank" rel="noreferrer" className={styles.iconButton} aria-label="GitHub" title="GitHub"><GithubOutlined className="text-base" /></a>
                {!isHome ? <UserStatusActions showConfig={false} className={styles.accountActions} /> : null}
            </div>
        </footer>
    </div>;

    return <>
        {fullscreen ? <div className="h-dvh min-h-0 overflow-hidden">{children}</div> : <div className={styles.shell} data-workspace-shell>
            <aside className={styles.sidebar} data-collapsed={collapsed} aria-label="工作区侧栏">{screens.lg ? sidebar(collapsed) : null}</aside>
            <div className={styles.stage} data-workspace-stage>
                {isHome ? <header className={styles.homeHeader} aria-label="账户与主题">
                    <button type="button" className={`${styles.iconButton} ${styles.homeMobileToggle}`} onClick={() => setMobileOpen(true)} aria-label="展开侧栏" aria-expanded={mobileOpen} aria-controls="workspace-mobile-navigation"><PanelLeftOpen className="size-4" /></button>
                    <div className={styles.homeAccount}>
                        {identity}
                        <UserStatusActions showConfig={false} />
                    </div>
                </header> : <button type="button" className={`${styles.iconButton} ${styles.mobileToggle}`} onClick={() => setMobileOpen(true)} aria-label="展开侧栏" aria-expanded={mobileOpen} aria-controls="workspace-mobile-navigation"><PanelLeftOpen className="size-4" /></button>}
                <div className={styles.content} data-home={isHome}>{children}</div>
            </div>
            <Drawer title="工作区导航" placement="left" size="min(264px, calc(100vw - 58px))" open={mobileOpen && !screens.lg} onClose={() => setMobileOpen(false)} closable={false} styles={{ header: { display: "none" }, body: { padding: 0, background: "var(--workspace-navigation)" }, wrapper: { boxShadow: "none" } }} drawerRender={(panel) => <FocusScope asChild loop onMountAutoFocus={(event) => event.preventDefault()} onUnmountAutoFocus={(event) => event.preventDefault()}>{panel}</FocusScope>}>
                <div id="workspace-mobile-navigation" className="h-full">{!screens.lg ? sidebar(false) : null}</div>
            </Drawer>
        </div>}
        <AppConfigModal />
        <StorageUsageModal open={storageOpen && Boolean(user)} onClose={() => setStorageOpen(false)} />
    </>;
}

function StorageSpaceButton({ compact, onOpen }: { compact: boolean; onOpen: () => void }) {
    const user = useUserStore((state) => state.user);
    const requestLogin = useUserStore((state) => state.requestLogin);
    const usage = useStorageUsageStore((state) => state.usage);
    const loading = useStorageUsageStore((state) => state.loading);
    const error = useStorageUsageStore((state) => state.error);
    const load = useStorageUsageStore((state) => state.load);
    useEffect(() => { void load(); }, [load, user]);
    const value = !user ? "登录后查看" : error ? "加载失败" : loading || !usage ? "加载中…" : `已用 ${formatBytes(usage.usedBytes) || "0 B"}`;
    const handleClick = () => {
        if (!user) { requestLogin(); return; }
        onOpen();
    };
    return (
        <button type="button" className={styles.storageButton} onClick={handleClick} aria-label="存储空间" aria-haspopup="dialog" title={compact ? `存储空间：${value}` : undefined}>
            <Cloud className="size-4 shrink-0" aria-hidden />
            {!compact ? <span className={styles.storageCopy}><span>存储空间</span><span className={styles.storageValue} aria-live="polite">{value}</span></span> : null}
        </button>
    );
}
