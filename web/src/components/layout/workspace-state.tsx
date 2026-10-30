import type { ReactNode } from "react";
import { FolderOpen, SearchX, TriangleAlert } from "lucide-react";
import { LogoLoader } from "@/components/logo-loader";

export function WorkspaceState({ title, description, variant = "empty", action }: { title: string; description: string; variant?: "empty" | "no-results" | "error"; action?: ReactNode }) {
    const Icon = variant === "error" ? TriangleAlert : variant === "no-results" ? SearchX : FolderOpen;
    return (
        <section className="flex min-h-72 flex-col items-center justify-center gap-3 rounded-2xl bg-[var(--workspace-surface-muted)] px-6 py-12 text-center" role={variant === "error" ? "alert" : "status"}>
            <Icon className="mb-1 size-7 text-[var(--workspace-muted)]" aria-hidden />
            <h2 className="text-base font-semibold">{title}</h2>
            <p className="max-w-lg break-words text-sm leading-6 text-[var(--workspace-muted)]">{description}</p>
            {action ? <div className="mt-2 flex flex-wrap justify-center gap-2">{action}</div> : null}
        </section>
    );
}

export function WorkspaceLoadingState({ label = "正在加载素材" }: { label?: string }) {
    return (
        <section aria-busy="true" aria-label={label} role="status">
            <span className="sr-only">{label}，请稍候。</span>
            <div className="flex min-h-40 items-center justify-center text-sm text-[var(--workspace-muted)]">
                <LogoLoader size={34} label={label} />
            </div>
        </section>
    );
}
