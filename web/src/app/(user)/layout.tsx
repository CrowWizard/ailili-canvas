"use client";

import { useEffect, type ReactNode } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { AppTopNav } from "@/components/layout/app-top-nav";
import { isCurrentUserSession } from "@/lib/user-scoped-storage";
import { beginAccountSyncSession } from "@/services/account-sync-session";
import { useUserStore } from "@/stores/use-user-store";
import { App } from "antd";
import { getErrorMessage } from "@/lib/error-message";

const protectedPrefixes = ["/canvas", "/asset-library", "/assets", "/image", "/prompts", "/skills", "/video", "/workflows"];

export default function UserLayout({ children }: { children: ReactNode }) {
    const { message } = App.useApp();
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
            await Promise.all([
                canvasStore.loadAccountProjects(token, userId, true),
                useAssetStore.getState().hydrateAccountAssets(token, userId, true),
            ]);
        })().catch((error) => { if (!cancelled) message.error(getErrorMessage(error, "读取账号数据失败")); });
        return () => {
            cancelled = true;
        };
    }, [isReady, message, token, user?.id]);

    return (
        <div className="flex h-dvh flex-col overflow-hidden bg-background text-foreground">
            <AppTopNav />
            {isCanvasDetailPage ? <div className="h-16 shrink-0" aria-hidden="true" /> : null}
            <div className="min-h-0 flex-1 overflow-hidden">
                {isProtectedPage && (!isReady || !token || !user?.id) ? (
                    <div className="flex h-full flex-col items-center justify-center gap-4 text-stone-500 dark:text-stone-400">
                        {!isReady ? <p>正在确认登录状态...</p> : <>
                            <p>请先登录后使用此功能。</p>
                            <button type="button" className="rounded-md border border-stone-300 px-4 py-2 text-sm dark:border-stone-700" onClick={requestLogin}>登录以继续</button>
                            <Link href="/" className="text-sm underline underline-offset-4">返回首页</Link>
                        </>}
                    </div>
                ) : children}
            </div>
        </div>
    );
}
