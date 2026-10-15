"use client";

import { useEffect, type ReactNode } from "react";
import { usePathname, useRouter } from "next/navigation";

import { AppTopNav } from "@/components/layout/app-top-nav";
import { isCurrentUserSession } from "@/lib/user-scoped-storage";
import { beginAccountSyncSession } from "@/services/account-sync-session";
import { fetchUserConfig } from "@/services/api/user-config";
import { useUserStore } from "@/stores/use-user-store";

const protectedPrefixes = ["/", "/asset-library", "/assets", "/canvas", "/image", "/prompts", "/skills", "/video", "/workflows"];

export default function UserLayout({ children }: { children: ReactNode }) {
    const pathname = usePathname();
    const router = useRouter();
    const user = useUserStore((state) => state.user);
    const isReady = useUserStore((state) => state.isReady);
    const isCanvasPath = pathname === "/canvas" || pathname.startsWith("/canvas/");
    const isProtectedPage = !isCanvasPath && protectedPrefixes.some((prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`));
    const isCanvasDetailPage = /^\/canvas\/[^/]+/.test(pathname);

    useEffect(() => {
        if (!isReady || !isProtectedPage || user) return;
        router.replace(`/login?redirect=${encodeURIComponent(pathname)}`);
    }, [isProtectedPage, isReady, pathname, router, user]);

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
            if (!user?.id) {
                if (isCanvasPath) {
                    await useCanvasStore.persist.rehydrate();
                    if (!cancelled) useCanvasStore.setState({ hydrated: true });
                }
                return;
            }
            const token = useUserStore.getState().token;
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
    }, [isCanvasPath, isReady, user?.id]);

    return (
        <div className="flex h-dvh flex-col overflow-hidden bg-background text-foreground">
            <AppTopNav />
            {isCanvasDetailPage ? <div className="h-16 shrink-0" aria-hidden="true" /> : null}
            <div className="min-h-0 flex-1 overflow-hidden">{isProtectedPage && (!isReady || !user) ? null : children}</div>
        </div>
    );
}
