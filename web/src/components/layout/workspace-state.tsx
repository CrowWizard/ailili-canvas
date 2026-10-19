import type { ReactNode } from "react";
import { FolderOpen, SearchX, TriangleAlert } from "lucide-react";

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
            <div className="workspace-collection-grid" aria-hidden>
                {Array.from({ length: 6 }, (_, index) => (
                    <div key={index} className="overflow-hidden rounded-2xl border border-[var(--workspace-border)]">
                        <div className="aspect-[4/3] animate-pulse bg-[var(--workspace-surface-muted)] motion-reduce:animate-none" />
                        <div className="space-y-3 p-4">
                            <div className="h-4 w-2/3 rounded bg-[var(--workspace-surface-muted)]" />
                            <div className="h-3 w-4/5 rounded bg-[var(--workspace-surface-muted)]" />
                            <div className="h-7 w-24 rounded bg-[var(--workspace-surface-muted)]" />
                        </div>
                    </div>
                ))}
            </div>
        </section>
    );
}
