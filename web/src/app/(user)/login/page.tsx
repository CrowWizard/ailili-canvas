"use client";

import { App } from "antd";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect } from "react";

import { LoginForm } from "@/components/layout/login-form";
import { getErrorMessage } from "@/lib/error-message";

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

    useEffect(() => {
        const error = searchParams.get("error");
        if (error) message.error(getErrorMessage(error));
        if (!searchParams.has("token")) return;
        const cleaned = new URL(window.location.href);
        cleaned.searchParams.delete("token");
        window.history.replaceState(null, "", `${cleaned.pathname}${cleaned.search}${cleaned.hash}`);
    }, [message, searchParams]);

    return (
        <main className="flex h-full min-h-0 items-center justify-center overflow-y-auto bg-background bg-[radial-gradient(#e5e7eb_1px,transparent_1px)] px-6 py-10 [background-size:16px_16px] dark:bg-[radial-gradient(rgba(245,245,244,.16)_1px,transparent_1px)]">
            <section className="w-full max-w-[420px]">
                <LoginForm onSuccess={() => { router.replace(redirect); router.refresh(); }} />
            </section>
        </main>
    );
}
