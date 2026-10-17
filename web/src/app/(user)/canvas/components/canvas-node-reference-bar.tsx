"use client";
import { ControlledAudio, ControlledImage, ControlledVideo } from "@/components/controlled-media";

import type { ReactNode } from "react";
import { AtSign, FileText, Image as ImageIcon, Music2, Plus, Video, X } from "lucide-react";
import { Popover } from "antd";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import { buildAllCanvasResourceReferences, type CanvasResourceReference } from "../utils/canvas-resource-references";
import type { CanvasNodeData } from "../types";

export function CanvasNodeReferenceBar({
    nodeId,
    connectedNodes,
    onDisconnect,
    onStartSelection,
    trailing,
    onInsertReference,
}: {
    nodeId: string;
    connectedNodes: CanvasNodeData[];
    onDisconnect?: (fromNodeId: string, toNodeId: string) => void;
    onStartSelection?: (nodeId: string) => void;
    onInsertReference?: (reference: CanvasResourceReference) => void;
    trailing?: ReactNode;
}) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const references = buildAllCanvasResourceReferences(connectedNodes);
    return (
        <div className="mb-1.5">
            <div className="thin-scrollbar flex min-h-9 items-center gap-1.5 overflow-x-auto pb-0.5">
                {references.map((reference) => (
                    <ReferenceItem key={reference.id} reference={reference} onRemove={() => onDisconnect?.(reference.nodeId, nodeId)} onInsert={() => onInsertReference?.(reference)} />
                ))}
                <button
                    type="button"
                    className="grid size-9 shrink-0 place-items-center rounded-lg border bg-transparent transition hover:opacity-70"
                    style={{ borderColor: theme.toolbar.border, color: theme.node.muted }}
                    title="从画布选择参考节点"
                    onClick={() => onStartSelection?.(nodeId)}
                >
                    <Plus className="size-3.5" />
                </button>
                {trailing}
            </div>
        </div>
    );
}

function ReferenceItem({ reference, onRemove, onInsert }: { reference: CanvasResourceReference; onRemove: () => void; onInsert: () => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const Icon = reference.kind === "image" ? ImageIcon : reference.kind === "video" ? Video : reference.kind === "audio" ? Music2 : FileText;
    const isMedia = reference.kind === "image" || reference.kind === "video";
    return (
        <Popover
            placement="topLeft"
            mouseEnterDelay={0.15}
            content={<ReferencePreview reference={reference} />}
            arrow={!isMedia}
            destroyOnHidden={reference.kind === "video"}
            styles={isMedia ? { container: { padding: 0, background: "transparent", boxShadow: "none" } } : undefined}
        >
            <div className="group relative grid size-12 shrink-0 place-items-center rounded-xl border" style={{ background: theme.toolbar.activeBg, borderColor: theme.toolbar.border }}>
                <span className="grid size-full place-items-center overflow-hidden rounded-[inherit]">
                    {reference.kind === "image" && reference.previewUrl ? (
                        <ControlledImage src={reference.previewUrl} alt="" className="size-full object-cover" title="内容是图片的缩略图" />
                    ) : reference.kind === "video" && reference.previewUrl ? (
                        <ControlledVideo src={reference.previewUrl} className="size-full object-cover" muted />
                    ) : (
                        <Icon className="size-4 opacity-65" />
                    )}
                </span>
                <button
                    type="button"
                    className="absolute left-0 top-0 grid size-5 place-items-center rounded-full border opacity-0 shadow-sm transition-opacity hover:scale-110 group-hover:opacity-100 focus-visible:opacity-100"
                    style={{ background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.node.text }}
                    aria-label={`引用${reference.title}到提示词`}
                    title="插入到提示词"
                    onMouseDown={(event) => event.preventDefault()}
                    onClick={(event) => {
                        event.stopPropagation();
                        onInsert();
                    }}
                >
                    <AtSign className="size-3" />
                </button>
                <button
                    type="button"
                    className="absolute right-0 top-0 grid size-5 place-items-center rounded-full border opacity-0 shadow-sm transition-opacity group-hover:opacity-100 focus-visible:opacity-100"
                    style={{ background: theme.toolbar.panel, borderColor: theme.toolbar.border }}
                    aria-label="断开参考连接"
                    title="断开参考连接"
                    onMouseDown={(event) => event.stopPropagation()}
                    onClick={(event) => {
                        event.stopPropagation();
                        onRemove();
                    }}
                >
                    <X className="size-3" />
                </button>
            </div>
        </Popover>
    );
}

function ReferencePreview({ reference }: { reference: CanvasResourceReference }) {
    if (reference.kind === "image" && reference.previewUrl) return <div className="space-y-1.5 rounded-lg bg-[#19191b]/95 p-2"><ControlledImage src={reference.previewUrl} alt={reference.title} className="block max-h-52 max-w-72 rounded object-contain" /><div className="text-center text-[11px] text-white/65">内容是图片的缩略图</div></div>;
    if (reference.kind === "video" && reference.previewUrl) return <ControlledVideo src={reference.previewUrl} className="block max-h-52 max-w-72 rounded-lg" autoPlay muted playsInline preload="metadata" />;
    if (reference.kind === "audio" && reference.previewUrl) return <ControlledAudio src={reference.previewUrl} className="w-72" controls />;
    return <div className="max-h-52 w-72 overflow-auto whitespace-pre-wrap text-sm">{reference.text || reference.title || "暂无内容"}</div>;
}
