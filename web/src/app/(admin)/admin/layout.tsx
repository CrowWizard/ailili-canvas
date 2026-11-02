"use client";

import { AuditOutlined, FileTextOutlined, GiftOutlined, HomeOutlined, LogoutOutlined, MenuOutlined, PictureOutlined, SettingOutlined, SlidersOutlined, TransactionOutlined, UserOutlined, ToolOutlined } from "@ant-design/icons";
import { App, Button, ConfigProvider, Drawer, Flex, Grid, Layout, Menu, Result, Typography, theme } from "antd";
import Link from "next/link";
import { usePathname } from "next/navigation";
import type { CSSProperties, ReactNode } from "react";
import { useEffect, useMemo, useState } from "react";

import { UserStatusActions } from "@/components/layout/user-status-actions";
import { BRAND } from "@/constant/brand";
import { adminLayoutStyle, getAdminThemeConfig } from "@/lib/app-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import { useUserStore } from "@/stores/use-user-store";
import { getErrorMessage } from "@/lib/error-message";
import styles from "./admin.module.css";

const adminMenus = [
    { key: "/admin/users", icon: <UserOutlined />, label: "用户管理" },
    { key: "/admin/models", icon: <SlidersOutlined />, label: "模型管理" },
    { key: "/admin/credit-logs", icon: <TransactionOutlined />, label: "算力点日志" },
    { key: "/admin/ai-logs", icon: <AuditOutlined />, label: "AI 日志" },
    { key: "/admin/prompts", icon: <FileTextOutlined />, label: "提示词管理" },
    { key: "/admin/agent-skills", icon: <ToolOutlined />, label: "Agent Skill" },
    { key: "/admin/assets", icon: <PictureOutlined />, label: "素材库" },
    { key: "/admin/promotion", icon: <GiftOutlined />, label: "推广体系" },
    { key: "/admin/settings", icon: <SettingOutlined />, label: "系统设置" },
];

function getAdminPopupContainer(): HTMLElement {
    return document.querySelector<HTMLElement>("[data-admin-overlays]") ?? document.body;
}

export default function AdminLayout({ children }: { children: ReactNode }) {
    const mode = useThemeStore((state) => state.theme);
    const adminTheme = useMemo(() => getAdminThemeConfig(mode === "dark"), [mode]);

    return <ConfigProvider theme={adminTheme} getPopupContainer={getAdminPopupContainer}><AdminFrame>{children}</AdminFrame></ConfigProvider>;
}

function AdminFrame({ children }: { children: ReactNode }) {
    const { message } = App.useApp();
    const { token: antToken } = theme.useToken();
    const [mobileOpen, setMobileOpen] = useState(false);
    const screens = Grid.useBreakpoint();
    const pathname = usePathname();
    const token = useUserStore((state) => state.token);
    const user = useUserStore((state) => state.user);
    const isReady = useUserStore((state) => state.isReady);
    const logout = useUserStore((state) => state.logout);
    const requestLogin = useUserStore((state) => state.requestLogin);
    const activeKey = pathname.startsWith("/admin/settings")
        ? "/admin/settings"
        : pathname.startsWith("/admin/promotion")
          ? "/admin/promotion"
          : pathname.startsWith("/admin/assets")
            ? "/admin/assets"
            : pathname.startsWith("/admin/prompts")
              ? "/admin/prompts"
              : pathname.startsWith("/admin/agent-skills")
                ? "/admin/agent-skills"
                : pathname.startsWith("/admin/ai-logs")
                  ? "/admin/ai-logs"
                  : pathname.startsWith("/admin/credit-logs")
                    ? "/admin/credit-logs"
                    : pathname.startsWith("/admin/users")
                      ? "/admin/users"
                      : pathname.startsWith("/admin/models")
                        ? "/admin/models"
                        : "";
    const pageTitle = pathname.startsWith("/admin/settings")
        ? "系统设置"
        : pathname.startsWith("/admin/promotion")
          ? "推广体系"
          : pathname.startsWith("/admin/assets")
            ? "素材库管理"
            : pathname.startsWith("/admin/prompts")
              ? "提示词管理"
              : pathname.startsWith("/admin/agent-skills")
                ? "Agent Skill 管理"
                : pathname.startsWith("/admin/ai-logs")
                  ? "AI 日志"
                  : pathname.startsWith("/admin/credit-logs")
                    ? "算力点日志"
                    : pathname.startsWith("/admin/models")
                      ? "模型管理"
                      : "用户管理";

    useEffect(() => {
        if (isReady && (!token || !user?.id)) requestLogin();
    }, [isReady, requestLogin, token, user?.id]);

    const surfaceStyle = {
        "--admin-page": antToken.colorBgLayout,
        "--admin-surface": antToken.colorBgContainer,
        "--admin-ink": antToken.colorText,
        "--admin-border": antToken.colorBorderSecondary,
    } as CSSProperties;
    const navigation = (
        <nav aria-label="后台导航" className={styles.navigation}>
            <Flex align="center" gap={10} style={{ minHeight: adminLayoutStyle.headerHeight, padding: "0 16px", borderBottom: `1px solid ${antToken.colorBorderSecondary}` }}>
                <img src={BRAND.mark} alt="" width={24} height={24} className={`shrink-0 object-contain ${BRAND.markClassName}`} />
                <Typography.Text strong>{BRAND.name}</Typography.Text>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>管理</Typography.Text>
            </Flex>
            <Menu mode="inline" selectedKeys={[activeKey]} className={styles.menu} onClick={() => setMobileOpen(false)} items={adminMenus.map((item) => ({
                ...item,
                label: <Link href={item.key} aria-current={activeKey === item.key ? "page" : undefined} style={{ color: "inherit" }}>{item.label}</Link>,
            }))} />
            <Flex vertical gap={8} style={{ marginTop: "auto", padding: 12, borderTop: `1px solid ${antToken.colorBorderSecondary}` }}>
                <Button block icon={<HomeOutlined />} href="/" target="_blank" rel="noreferrer">返回首页</Button>
                <Button block icon={<LogoutOutlined />} onClick={() => { void logout().catch((error) => message.error(getErrorMessage(error, "退出登录失败"))); }}>退出登录</Button>
            </Flex>
        </nav>
    );

    return (
        <div className={`${styles.surface} admin-surface`} style={surfaceStyle} data-design="admin">
            <App className={styles.app} message={{ getContainer: getAdminPopupContainer }} notification={{ getContainer: getAdminPopupContainer }}>
                {!isReady || !token || user?.role !== "admin" ? (
                    <main className={styles.access}>
                        {!isReady ? null : <Result status={user ? "403" : "info"} title={user ? "没有管理权限" : "请先登录"} subTitle={user ? "当前账号无法访问管理后台。" : "登录后才能访问管理后台。"} extra={<Flex justify="center" gap={12} wrap>{!user ? <Button type="primary" onClick={requestLogin}>登录</Button> : null}<Link href="/canvas"><Button>返回画布</Button></Link></Flex>} />}
                    </main>
                ) : (
                    <Layout hasSider className={styles.layout}>
                        <Layout.Sider width={adminLayoutStyle.siderWidth} className={styles.sider}>{navigation}</Layout.Sider>
                        <Layout className={styles.workspace}>
                            <Layout.Header className={styles.header} style={{ height: adminLayoutStyle.headerHeight }}>
                                <Flex align="center" gap={10} style={{ minWidth: 0 }}>
                                    <Button className={styles.mobileToggle} type="text" icon={<MenuOutlined />} aria-label="打开后台导航" aria-expanded={mobileOpen} aria-controls="admin-mobile-navigation" onClick={() => setMobileOpen(true)} />
                                    <h1 className={styles.title}>{pageTitle}</h1>
                                </Flex>
                                <UserStatusActions showConfig={false} />
                            </Layout.Header>
                            <Layout.Content className={styles.content}>{children}</Layout.Content>
                        </Layout>
                        <Drawer title="后台导航" placement="left" size={280} open={mobileOpen && !screens.lg} onClose={() => setMobileOpen(false)} getContainer={getAdminPopupContainer} styles={{ body: { padding: 0 } }}>
                            <div id="admin-mobile-navigation" style={{ height: "100%" }}>{navigation}</div>
                        </Drawer>
                    </Layout>
                )}
                <div data-admin-overlays />
            </App>
        </div>
    );
}
