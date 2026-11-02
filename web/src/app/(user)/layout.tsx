"use client";

import { Suspense, useEffect } from "react";
import type { ReactNode, SyntheticEvent } from "react";
import { usePathname } from "next/navigation";

import { AppWorkspaceShell } from "@/components/layout/app-workspace-shell";
import { WorkspacePage } from "@/components/layout/workspace-page";
import { isCurrentUserSession } from "@/lib/user-scoped-storage";
import { beginAccountSyncSession } from "@/services/account-sync-session";
import { useUserStore } from "@/stores/use-user-store";
import { App } from "antd";
import { getErrorMessage } from "@/lib/error-message";
import { subscribeBusinessChanges } from "@/services/business-events";

const protectedPrefixes = ["/canvas", "/asset-library", "/assets", "/anatomy", "/image", "/prompts", "/skills", "/techniques", "/video", "/workflows"];

export default function UserLayout({ children }: { children: ReactNode }) {
    const { message } = App.useApp();
    const pathname = usePathname();
    const user = useUserStore((state) => state.user);
    const isReady = useUserStore((state) => state.isReady);
    const token = useUserStore((state) => state.token);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const requestLogin = useUserStore((state) => state.requestLogin);
    const isProtectedPage = protectedPrefixes.some((prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`));
    const isVisitorHome = pathname === "/" && (!isReady || !token || !user?.id);
    const isCanvasDetailPage = /^\/canvas\/[^/]+/.test(pathname);

    const interceptVisitorAction = (event: SyntheticEvent) => {
        const account = useUserStore.getState();
        if (!isProtectedPage || (account.isReady && account.token && account.user?.id)) return;
        event.preventDefault();
        event.stopPropagation();
        if (account.isReady) requestLogin();
    };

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

    useEffect(() => subscribeBusinessChanges((change) => {
        if (change.resource !== "canvas") return;
        void import("@/app/(user)/canvas/stores/use-canvas-store")
            .then(({ useCanvasStore }) => useCanvasStore.getState().refreshRemoteProjects())
            .catch((error) => message.error(getErrorMessage(error, "读取最新画布失败，当前编辑已保留")));
    }), [message]);

    return (
        <Suspense fallback={<div className="h-dvh bg-background" aria-hidden />}>
            {isVisitorHome ? <WorkspacePage fluid>{children}</WorkspacePage> : <AppWorkspaceShell>
                <div key={`${sessionVersion}:${user?.id || "visitor"}`} className="h-full min-h-0 min-w-0"
                    onPointerDownCapture={interceptVisitorAction} onClickCapture={interceptVisitorAction}
                    onKeyDownCapture={(event) => { if (event.key !== "Tab") interceptVisitorAction(event); }}
                    onBeforeInputCapture={interceptVisitorAction} onPasteCapture={interceptVisitorAction}
                    onDropCapture={interceptVisitorAction} onSubmitCapture={interceptVisitorAction}>
                    {isProtectedPage && !isReady ? <div role="status" className="p-6 text-muted-foreground">正在确认登录状态...</div>
                        : pathname === "/canvas" || isCanvasDetailPage ? children
                            : <WorkspacePage fluid={!['/asset-library', '/assets', '/skills', '/anatomy', '/techniques'].includes(pathname)}>{children}</WorkspacePage>}
                </div>
            </AppWorkspaceShell>}
        </Suspense>
    );
}
