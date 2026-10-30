"use client";

import { getErrorMessage } from "@/lib/error-message";
import { memo, useMemo, useState, type CSSProperties } from "react";
import { Bot, Check, ChevronDown, Circle, CircleAlert, Clock3, Copy, RotateCcw, Square } from "lucide-react";
import { Button, Tooltip, theme as antdTheme } from "antd";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import { useCopyText } from "@/hooks/use-copy-text";
import { canvasThemes } from "@/lib/canvas-theme";
import { cn } from "@/lib/utils";
import { useAgentSkillStore } from "@/stores/use-agent-skill-store";
import { useThemeStore } from "@/stores/use-theme-store";
import type { CanvasAgentBlock, CanvasAgentBlockStatus, CanvasAgentPlanItem, CanvasAssistantMessage, CanvasNodeData } from "../types";
import { LogoLoader } from "@/components/logo-loader";

const STATUS_LABEL: Record<CanvasAgentBlockStatus, string> = { running: "正在执行", waiting: "等待确认", success: "已完成", error: "失败", cancelled: "已停止", interrupted: "已中断" };
const PLAN_LABEL: Record<CanvasAgentPlanItem["status"], string> = { pending: "待执行", running: "进行中", waiting: "等待中", completed: "已完成", failed: "失败", cancelled: "已停止" };
const PLAN_BLOCK_STATUS: Record<CanvasAgentPlanItem["status"], CanvasAgentBlockStatus | "pending"> = { pending: "pending", running: "running", waiting: "waiting", completed: "success", failed: "error", cancelled: "cancelled" };

function StatusIcon({ status }: { status: CanvasAgentBlockStatus | "pending" }) {
    const { token } = antdTheme.useToken();
    if (status === "running") return <LogoLoader size={14} label={STATUS_LABEL.running} />;
    if (status === "success") return <Check aria-label={STATUS_LABEL.success} className="size-3.5 shrink-0" style={{ color: token.colorSuccess }} />;
    if (status === "error" || status === "interrupted") return <CircleAlert aria-label={STATUS_LABEL[status]} className="size-3.5 shrink-0" style={{ color: token.colorError }} />;
    if (status === "waiting") return <Clock3 aria-label={STATUS_LABEL.waiting} className="size-3.5 shrink-0" style={{ color: token.colorWarning }} />;
    if (status === "cancelled") return <Square aria-label={STATUS_LABEL.cancelled} className="size-3 shrink-0 opacity-60" />;
    return <Circle aria-label="待执行" className="size-3.5 shrink-0 opacity-45" />;
}

function NodeLinks({ nodeIds, nodeById, onFocusNode }: { nodeIds?: string[]; nodeById: Map<string, CanvasNodeData>; onFocusNode?: (nodeId: string) => void }) {
    const nodes = nodeIds?.flatMap((id) => { const node = nodeById.get(id); return node ? [node] : []; });
    if (!nodes?.length) return null;
    return <div className="mt-1 flex flex-wrap gap-x-2 gap-y-1 text-xs">{nodes.map((node) => <button key={node.id} type="button" className="max-w-full truncate text-left underline decoration-dotted underline-offset-4 opacity-70 hover:opacity-100" onClick={() => onFocusNode?.(node.id)} disabled={!onFocusNode} title={`定位「${node.title}」`}>{node.title || "未命名节点"}</button>)}</div>;
}

const ToolRow = memo(function ToolRow({ block, nodeById, onFocusNode }: { block: CanvasAgentBlock; nodeById: Map<string, CanvasNodeData>; onFocusNode?: (nodeId: string) => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const failed = block.status === "error" || block.status === "interrupted";
    const title = failed ? getErrorMessage(block.title, "画布操作失败") : block.title || block.tool || "画布操作";
    const text = failed && block.text ? getErrorMessage(block.text, "画布操作失败") : block.text;
    const details = typeof block.details === "string" ? block.details : block.details == null ? failed ? block.text || block.title || "" : "" : JSON.stringify(block.details, null, 2);
    return (
        <div className="min-w-0 py-1.5">
            <div className="flex items-start gap-2 text-xs leading-5"><span className="pt-0.5"><StatusIcon status={block.status} /></span><div className="min-w-0 flex-1"><div className="break-words">{title}<span className="ml-2 text-[11px]" style={{ color: theme.node.muted }}>{STATUS_LABEL[block.status]}</span></div>{text && text !== title ? <div className="mt-0.5 whitespace-pre-wrap break-words opacity-70">{text}</div> : null}{block.media ? <div className="mt-1 flex flex-wrap gap-x-2 tabular-nums" style={{ color: theme.node.muted }}><span>媒体 {block.media.completed} / {block.media.total} 完成</span><span>{block.media.pending} 待完成</span><span>{block.media.failed} 失败</span></div> : null}<NodeLinks nodeIds={block.nodeIds} nodeById={nodeById} onFocusNode={onFocusNode} />{details ? <details className="mt-1"><summary className="w-fit cursor-pointer text-[11px] opacity-60 hover:opacity-100">查看详情</summary><pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words rounded-md p-2 font-mono text-[11px] leading-5" style={{ background: theme.toolbar.itemHover }}>{details}</pre></details> : null}</div></div>
        </div>
    );
});

function ToolGroup({ blocks, nodeById, onFocusNode }: { blocks: CanvasAgentBlock[]; nodeById: Map<string, CanvasNodeData>; onFocusNode?: (nodeId: string) => void }) {
    const [expanded, setExpanded] = useState(false);
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const collapsible = blocks.length > 2;
    const failed = blocks.filter((block) => block.status === "error" || block.status === "interrupted" || (block.media?.failed ?? 0) > 0);
    const completed = blocks.filter((block) => block.status === "success" && !(block.media?.pending || block.media?.failed)).length;
    const visible = collapsible && !expanded ? blocks.filter((block) => (block.status !== "success" && block.status !== "cancelled") || (block.media?.pending ?? 0) > 0 || (block.media?.failed ?? 0) > 0) : blocks;
    return <div className="border-l pl-3" style={{ borderColor: theme.node.stroke }}>{collapsible ? <button type="button" className="flex w-full items-center gap-2 py-1.5 text-left text-xs" onClick={() => setExpanded((value) => !value)} aria-expanded={expanded}><ChevronDown className={cn("size-3.5 transition-transform", !expanded && "-rotate-90")} /><span>{(blocks[0].status === "error" || blocks[0].status === "interrupted") ? getErrorMessage(blocks[0].title, "画布操作失败") : blocks[0].title || "画布操作"} · {blocks.length} 项</span><span className="ml-auto tabular-nums opacity-55">{completed} 完成{failed.length ? ` · ${failed.length} 失败` : ""}</span></button> : null}{visible.map((block) => <ToolRow key={block.id} block={block} nodeById={nodeById} onFocusNode={onFocusNode} />)}</div>;
}

const MarkdownReply = memo(function MarkdownReply({ text, nodeById, onFocusNode }: { text: string; nodeById: Map<string, CanvasNodeData>; onFocusNode?: (nodeId: string) => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const components = useMemo<Components>(() => ({
        a: ({ node: _node, ...props }) => <a {...props} target="_blank" rel="noreferrer" className="font-medium underline underline-offset-4" />,
        p: ({ children }) => {
            const label = typeof children === "string" ? children.trim() : "";
            const node = label ? nodeById.get(label) || Array.from(nodeById.values()).find((item) => item.title === label) : undefined;
            return node && onFocusNode ? <p><button type="button" className="text-left underline decoration-dotted underline-offset-4" onClick={() => onFocusNode(node.id)}>{node.title || label}</button></p> : <p>{children}</p>;
        },
    }), [nodeById, onFocusNode]);
    return <div className={cn("min-w-0 whitespace-normal break-words [overflow-wrap:anywhere]", "[&_p]:my-2 [&_p:first-child]:mt-0 [&_p:last-child]:mb-0 [&_h1]:mb-2 [&_h1]:mt-4 [&_h1]:text-lg [&_h1]:font-semibold [&_h2]:mb-2 [&_h2]:mt-4 [&_h2]:text-base [&_h2]:font-semibold [&_h3]:my-2 [&_h3]:font-semibold [&_ul]:my-2 [&_ul]:list-disc [&_ul]:pl-5 [&_ol]:my-2 [&_ol]:list-decimal [&_ol]:pl-5 [&_li]:my-1", "[&_blockquote]:my-2 [&_blockquote]:border-l-2 [&_blockquote]:border-[color:var(--agent-markdown-border)] [&_blockquote]:pl-3 [&_blockquote]:opacity-80 [&_hr]:my-3 [&_hr]:border-[color:var(--agent-markdown-border)] [&_code]:rounded [&_code]:bg-[var(--agent-markdown-surface)] [&_code]:px-1 [&_code]:font-mono [&_code]:text-[0.85em] [&_pre]:my-2 [&_pre]:overflow-x-auto [&_pre]:rounded-md [&_pre]:bg-[var(--agent-markdown-surface)] [&_pre]:p-3 [&_pre_code]:bg-transparent [&_pre_code]:p-0 [&_table]:my-2 [&_table]:block [&_table]:max-w-full [&_table]:overflow-x-auto [&_th]:border-b [&_th]:border-[color:var(--agent-markdown-border)] [&_th]:px-2 [&_th]:py-1 [&_td]:border-b [&_td]:border-[color:var(--agent-markdown-border)] [&_td]:px-2 [&_td]:py-1")} style={{ "--agent-markdown-surface": theme.toolbar.itemHover, "--agent-markdown-border": theme.node.stroke } as CSSProperties}><ReactMarkdown remarkPlugins={[remarkGfm]} components={components} skipHtml>{text}</ReactMarkdown></div>;
});

export const CanvasAssistantProcess = memo(function CanvasAssistantProcess({ message, nodes, onFocusNode, onRetry, retryDisabled }: { message: CanvasAssistantMessage; nodes: CanvasNodeData[]; onFocusNode?: (nodeId: string) => void; onRetry: (messageId: string, resume?: boolean) => void; retryDisabled: boolean }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const { token } = antdTheme.useToken();
    const copyText = useCopyText();
    const skills = useAgentSkillStore((state) => state.skills);
    const nodeById = useMemo(() => new Map(nodes.map((node) => [node.id, node])), [nodes]);
    const segments = useMemo(() => {
        const result: (CanvasAgentBlock | CanvasAgentBlock[])[] = [];
        for (const block of message.blocks || []) {
            const previous = result[result.length - 1];
            if (block.kind === "tool") {
                if (Array.isArray(previous) && previous[0].tool === block.tool) previous.push(block);
                else result.push([block]);
            } else result.push(block);
        }
        return result;
    }, [message.blocks]);
    const planCounts = useMemo(() => {
        const counts: Record<CanvasAgentPlanItem["status"], number> = { pending: 0, running: 0, waiting: 0, completed: 0, failed: 0, cancelled: 0 };
        for (const item of message.plan || []) counts[item.status]++;
        return counts;
    }, [message.plan]);
    const running = message.status === "thinking" || message.status === "running";
    const waiting = message.status === "waiting";
    const failed = message.status === "error" || message.status === "interrupted";
    const blockedReason = message.recovery?.blockedReason ? getErrorMessage(message.recovery.blockedReason, "当前检查点暂时无法继续") : undefined;
    const canResume = failed && Boolean(message.runId && message.recovery?.canResume && !blockedReason);
    const canRetry = !running && !waiting && !message.recovery?.blockedReason;
    return <article className="min-w-0 w-full space-y-3 py-2 text-sm leading-6" aria-label="Agent 执行过程">
        <header className="flex flex-wrap items-center gap-2 text-xs" style={{ color: theme.node.muted }}><Bot className="size-3.5" /><span className="font-medium tracking-wide">Agent</span>{message.skillIds?.map((id) => { const skill = skills.find((item) => item.id === id); return <Tooltip key={id} title={skill?.description || id}><span className="text-[11px] opacity-70">{skill?.name || id}</span></Tooltip>; })}</header>
        {segments.map((segment) => {
            if (Array.isArray(segment)) return <ToolGroup key={segment[0].id} blocks={segment} nodeById={nodeById} onFocusNode={onFocusNode} />;
            const terminalNotice = segment.kind === "error" || segment.kind === "stop";
            const text = terminalNotice && segment.text ? getErrorMessage(segment.text, segment.kind === "error" ? "执行失败" : "执行已停止") : segment.text;
            return <section key={segment.id} className={cn("group min-w-0", segment.kind === "final" && "border-t pt-3")} style={{ borderColor: theme.node.stroke }}>
                {segment.kind === "final" ? <div className="mb-2 text-[11px] font-medium tracking-wider" style={{ color: theme.node.muted }}>最终答复</div> : null}
                {terminalNotice ? <div className="mb-1 flex items-center gap-2 text-xs" style={{ color: segment.kind === "error" ? token.colorError : theme.node.muted }}><StatusIcon status={segment.status} />{getErrorMessage(segment.title, segment.kind === "error" ? "执行失败" : "执行已停止")}</div> : segment.kind === "plan" ? <div className="mb-1 text-xs opacity-60">{segment.title || "计划已更新"}</div> : null}
                {text ? <MarkdownReply text={text} nodeById={nodeById} onFocusNode={onFocusNode} /> : null}
                {terminalNotice && (segment.details || segment.text) ? <details className="mt-1 text-xs"><summary className="w-fit cursor-pointer opacity-60">查看错误详情</summary><pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words">{typeof segment.details === "string" ? segment.details : segment.details ? JSON.stringify(segment.details, null, 2) : segment.text}</pre></details> : null}
                <NodeLinks nodeIds={segment.nodeIds} nodeById={nodeById} onFocusNode={onFocusNode} />
                {segment.text ? <Button type="text" size="small" className="!h-6 !px-1 opacity-50 hover:opacity-100" style={{ color: theme.node.muted }} icon={<Copy className="size-3" />} onClick={() => copyText(segment.text!)} aria-label={segment.kind === "final" ? "复制最终答复" : "复制本段"} title={segment.kind === "final" ? "复制最终答复" : "复制本段"} /> : null}
            </section>;
        })}
        {!segments.length && message.text ? <section><MarkdownReply text={message.status === "error" || message.status === "interrupted" || message.status === "cancelled" ? getErrorMessage(message.text, "执行失败") : message.text} nodeById={nodeById} onFocusNode={onFocusNode} />{message.status === "error" || message.status === "interrupted" || message.status === "cancelled" ? <details className="mt-1 text-xs"><summary className="cursor-pointer opacity-60">查看错误详情</summary><pre className="max-h-64 overflow-auto whitespace-pre-wrap break-words">{message.text}</pre></details> : null}<Button type="text" size="small" icon={<Copy className="size-3" />} onClick={() => copyText(message.text)} aria-label="复制回复" /></section> : null}
        {running || waiting ? <div role="status" className="flex items-center gap-2 text-xs" style={{ color: theme.node.muted }}><StatusIcon status={waiting ? "waiting" : "running"} /><span>{waiting ? "等待确认" : "正在执行"}</span>{message.activity && message.activity !== "正在执行" ? <span className="min-w-0 truncate opacity-65">{message.activity}</span> : null}</div> : null}
        {message.plan?.length ? <section className="border-t pt-3" style={{ borderColor: theme.node.stroke }} aria-label="执行计划"><div className="mb-2 flex items-center justify-between text-xs font-medium"><span>执行计划</span><span className="tabular-nums" style={{ color: theme.node.muted }}>{planCounts.completed} / {message.plan.length} 完成</span></div><div className="mb-2 flex flex-wrap gap-x-2 text-[11px]" style={{ color: theme.node.muted }}>{(Object.keys(planCounts) as CanvasAgentPlanItem["status"][]).filter((status) => planCounts[status] > 0).map((status) => <span key={status}>{PLAN_LABEL[status]} {planCounts[status]}</span>)}</div><ol className="space-y-2">{message.plan.map((item) => <li key={item.id} className="flex items-start gap-2 text-xs"><span className="pt-0.5"><StatusIcon status={PLAN_BLOCK_STATUS[item.status]} /></span><div className="min-w-0 flex-1"><span className="break-words">{item.title}</span><span className="ml-2 text-[11px] opacity-55">{PLAN_LABEL[item.status]}</span><NodeLinks nodeIds={item.nodeIds} nodeById={nodeById} onFocusNode={onFocusNode} /></div></li>)}</ol></section> : null}
        {blockedReason ? <div role="alert" className="rounded-md border px-2.5 py-2 text-xs" style={{ color: token.colorWarning, borderColor: token.colorWarning }}>{`无法从第 ${message.recovery?.currentStep ?? 0} 步继续：${blockedReason}`}</div> : null}
        {!running && !waiting && (canResume || canRetry || blockedReason) ? <Button type="text" size="small" disabled={retryDisabled || Boolean(blockedReason)} style={{ color: theme.node.muted }} icon={<RotateCcw className="size-3" />} onClick={() => { if (canResume) onRetry(message.id, true); else if (canRetry) onRetry(message.id); }}>{blockedReason ? "无法继续" : canResume ? "从失败步骤继续" : "重试请求"}</Button> : null}
    </article>;
});
