"use client";

import { memo } from "react";
import { Bot, Check, CircleAlert, LoaderCircle, Square } from "lucide-react";
import { theme } from "antd";
import type { AnatomyChatMessage } from "../use-anatomy-chat";

export const AnatomyChatReply = memo(function AnatomyChatReply({ message }: { message: AnatomyChatMessage }) {
    const { token } = theme.useToken();
    if (message.role === "user") return <div className="flex justify-end"><div className="max-w-[88%] whitespace-pre-wrap break-words rounded-xl px-3 py-2 text-sm leading-6" style={{ background: token.colorPrimaryBg, color: token.colorText }}>{message.text}</div></div>;
    const latest = message.events.at(-1);
    const running = message.status === "running";
    return <article className="min-w-0 space-y-3 py-2 text-sm leading-6" aria-label="图解 Agent 回复">
        <header className="flex items-center gap-2 text-xs text-[var(--workspace-muted)]"><Bot className="size-3.5" /><span>图解 Agent</span></header>
        {message.events.length > 0 ? <details className="border-l border-[var(--workspace-border)] pl-3">
            <summary className="cursor-pointer text-xs text-[var(--workspace-muted)]">制作过程 · {message.events.length} 项</summary>
            <ol className="mt-2 space-y-2">
                {message.events.map((event, index) => <li key={index} className="flex items-start gap-2 text-xs text-[var(--workspace-muted)]">
                    {event.status === "warning" || event.status === "error" ? <CircleAlert className="mt-1 size-3 shrink-0" style={{ color: event.status === "error" ? token.colorError : token.colorWarning }} /> : event.status === "success" ? <Check className="mt-1 size-3 shrink-0" style={{ color: token.colorSuccess }} /> : <span className="mt-1.5 size-1.5 shrink-0 rounded-full bg-current opacity-40" />}
                    <span className="min-w-0 whitespace-pre-wrap break-words">{event.message}{event.entityName ? `：${event.entityName}` : ""}{event.round ? ` [第${event.round}/${event.roundTotal || "?"}轮]` : ""}{event.entityTotal && event.entityIndex ? `（${event.entityIndex}/${event.entityTotal}）` : ""}</span>
                </li>)}
            </ol>
        </details> : null}
        {running ? <div role="status" className="flex items-start gap-2 text-xs text-[var(--workspace-muted)]"><LoaderCircle className="mt-0.5 size-3.5 shrink-0 animate-spin" /><span>{latest?.message || "正在准备制作…"}{latest?.entityName ? `：${latest.entityName}` : ""}</span></div> : <div role={message.status === "error" ? "alert" : undefined} className="flex items-start gap-2 whitespace-pre-wrap break-words" style={message.status === "error" ? { color: token.colorError } : undefined}>
            {message.status === "error" ? <CircleAlert className="mt-1 size-4 shrink-0" /> : message.status === "cancelled" ? <Square className="mt-1 size-3 shrink-0" /> : null}
            <span>{message.text}</span>
        </div>}
    </article>;
});
