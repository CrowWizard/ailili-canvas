"use client";

import { Suspense, useEffect } from "react";
import type { ReactNode } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { AppWorkspaceShell } from "@/components/layout/app-workspace-shell";
import { WorkspacePage } from "@/components/layout/workspace-page";
import { isCurrentUserSession } from "@/lib/user-scoped-storage";
import { beginAccountSyncSession } from "@/services/account-sync-session";
import { fetchUserConfig } from "@/services/api/user-config";
import { useUserStore } from "@/stores/use-user-store";

const protectedPrefixes = ["/canvas", "/asset-library", "/assets", "/image", "/prompts", "/skills", "/video", "/workflows"];

export default function UserLayout({ children }: { children: ReactNode }) {
    const pathname = usePathname();
    const user = useUserStore((state) => state.user);
    const isReady = useUserStore((state) => state.isReady);
    const token = useUserStore((state) => state.token);
    const requestLogin = useUserStore((state) => state.requestLogin);
    const isProtectedPage = protectedPrefixes.some((prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`));
    const isCanvasDetailPage = /^\/canvas\/[^/]+/.test(pathname);

    useEffect(() => {
        if (isReady && isProtectedPage && (!token || !user?.id)) requestLogin();
    }, [isProtectedPage, isReady, pathname, requestLogin, token, user?.id]);

    useEffect(() => {
        let cancelled = false;
        void (async () => {
            const [{ useCanvasStore }, { useAssetStore }, imageStorage, fileStorage] = await Promise.all([
                import("@/app/(user)/canvas/stores/use-canvas-store"),
                import("@/stores/use-asset-store"),
                import("@/services/image-storage"),
                import("@/services/file-storage"),
            ]);
            if (cancelled) return;
            beginAccountSyncSession();
            useCanvasStore.getState().resetAccountState();
            useAssetStore.getState().resetAccountState();
            imageStorage.clearImageStorageCache();
            fileStorage.clearFileStorageCache();
            if (!isReady) return;
            if (!token || !user?.id) return;
            const userId = user.id;
            if (cancelled) return;
            if (!isCurrentUserSession(token, userId)) return;
            const canvasStore = useCanvasStore.getState();
            const config = await fetchUserConfig(token).catch(() => null);
            if (cancelled || !isCurrentUserSession(token, userId)) return;
            if (!config) {
                await canvasStore.loadAccountProjects(token, userId, false);
                if (!cancelled && isCurrentUserSession(token, userId)) await useAssetStore.getState().hydrateAccountAssets(token, userId, false);
                return;
            }
            const syncEnabled = config.syncCapabilities?.userData === true;
            await canvasStore.loadAccountProjects(token, userId, syncEnabled);
            if (cancelled || !isCurrentUserSession(token, userId)) return;
            await useAssetStore.getState().hydrateAccountAssets(token, userId, syncEnabled);
        })();
        return () => {
            cancelled = true;
        };
    }, [isReady, token, user?.id]);

    return (
        <Suspense fallback={<div className="h-dvh bg-background" aria-hidden />}>
            <AppWorkspaceShell>
                {isProtectedPage && (!isReady || !token || !user?.id) ? (
                    <main className="flex h-full flex-col items-center justify-center gap-4 text-muted-foreground">
                        {!isReady ? <p>正在确认登录状态...</p> : <>
                            <p>请先登录后使用此功能。</p>
                            <button type="button" className="rounded-xl border border-border px-4 py-2 text-sm transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring" onClick={requestLogin}>登录以继续</button>
                            <Link href="/" className="text-sm underline underline-offset-4">返回首页</Link>
                        </>}
                    </main>
                ) : pathname === "/canvas" || isCanvasDetailPage ? children : <WorkspacePage fluid={!['/asset-library', '/assets', '/skills'].includes(pathname)}>{children}</WorkspacePage>}
            </AppWorkspaceShell>
        </Suspense>
    );
}
