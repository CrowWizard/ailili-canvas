"use client";

import { App } from "antd";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect } from "react";

import { LoginPanel } from "@/components/layout/login-panel";
import { BRAND } from "@/constant/brand";
import { getErrorMessage } from "@/lib/error-message";
import { useUserStore } from "@/stores/use-user-store";

// Only allow same-site relative destinations, never protocol-relative or backslash URLs.
function safeRedirect(value: string | null): string {
    const cleaned = (value ?? "").replace(/[\t\n\r]/g, "");
    if (!cleaned.startsWith("/") || cleaned.startsWith("//") || cleaned.startsWith("/\\")) return "/";
    return cleaned;
}

export default function LoginPage() {
    return <Suspense fallback={null}><LoginContent /></Suspense>;
}

function LoginContent() {
    const { message } = App.useApp();
    const router = useRouter();
    const searchParams = useSearchParams();
    const redirect = safeRedirect(searchParams.get("redirect"));
    const isReady = useUserStore((state) => state.isReady);
    const loggedIn = useUserStore((state) => Boolean(state.token && state.user?.id));

    useEffect(() => {
        if (loggedIn) router.replace(redirect);
    }, [loggedIn, redirect, router]);

    useEffect(() => {
        const error = searchParams.get("error");
        if (error) message.error(getErrorMessage(error));
        if (!searchParams.has("token")) return;
        const cleaned = new URL(window.location.href);
        cleaned.searchParams.delete("token");
        window.history.replaceState(null, "", `${cleaned.pathname}${cleaned.search}${cleaned.hash}`);
    }, [message, searchParams]);

    if (loggedIn || !isReady) return <main className="flex h-dvh items-center justify-center bg-background text-sm text-muted-foreground" role="status" aria-busy="true">正在确认登录状态…</main>;

    return (
        <main className="h-dvh overflow-y-auto bg-background" aria-label={`${BRAND.name}登录`}>
            <LoginPanel onSuccess={() => { router.replace(redirect); router.refresh(); }} />
        </main>
    );
}
