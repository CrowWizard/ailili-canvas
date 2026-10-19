"use client";

import { useEffect } from "react";
import type { ReactNode } from "react";
import { BetweenHorizontalStart, ClipboardPaste, Copy, CopyPlus, FilePenLine, FolderPlus, GalleryHorizontal, GalleryHorizontalEnd, Plus, Redo2, Trash2, Undo2, Upload } from "lucide-react";

import type { ContextMenuState } from "../types";
import type { VideoFramePosition } from "../utils/canvas-video-frame";
import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";

export function CanvasNodeContextMenu({
    menu,
    isGroup,
    canCaptureVideoFrame,
    onClose,
    onCaptureVideoFrame,
    onDuplicate,
    onCopy,
    onRename,
    onSaveAsset,
    canCreateGroup,
    onCreateGroup,
    onDelete,
    canUndo,
    canRedo,
    canPaste,
    onUpload,
    onAddNode,
    onUndo,
    onRedo,
    onPaste,
}: {
    menu: ContextMenuState;
    isGroup: boolean;
    canCaptureVideoFrame: boolean;
    onClose: () => void;
    onCaptureVideoFrame: (position: VideoFramePosition) => void;
    onDuplicate: () => void;
    onCopy: () => void;
    onRename: () => void;
    onSaveAsset: () => void;
    canCreateGroup: boolean;
    onCreateGroup: () => void;
    onDelete: () => void;
    canUndo: boolean;
    canRedo: boolean;
    canPaste: boolean;
    onUpload: () => void;
    onAddNode: () => void;
    onUndo: () => void;
    onRedo: () => void;
    onPaste: () => void;
}) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    useEffect(() => {
        const close = (event: PointerEvent) => {
            const target = event.target;
            if (target instanceof Element && (target.closest(".canvas-node-context-menu") || target.closest(".ant-popover"))) return;
            onClose();
        };
        window.addEventListener("pointerdown", close, true);
        return () => window.removeEventListener("pointerdown", close, true);
    }, [onClose]);

    const divider = <div className="my-1.5 h-px" style={{ background: theme.node.stroke }} />;
    return (
        <div
            className="canvas-node-context-menu fixed z-[100] w-52 rounded-lg border p-1.5"
            style={{ left: menu.x, top: menu.y, background: theme.node.panel, color: theme.node.text, borderColor: theme.node.stroke, boxShadow: theme.overlay.shadow }}
            onPointerDown={(event) => event.stopPropagation()}
        >
            {menu.type === "canvas" ? (
                <>
                    <MenuButton icon={<Upload className="size-4" />} label="上传" onClick={onUpload} />
                    <MenuButton icon={<Plus className="size-4" />} label="添加节点" onClick={onAddNode} />
                    {divider}
                    <MenuButton icon={<Undo2 className="size-4" />} label="撤销" onClick={onUndo} disabled={!canUndo} shortcut="Ctrl/⌘ Z" />
                    <MenuButton icon={<Redo2 className="size-4" />} label="重做" onClick={onRedo} disabled={!canRedo} shortcut="Ctrl/⌘ Shift Z" />
                    <MenuButton icon={<ClipboardPaste className="size-4" />} label="粘贴" onClick={onPaste} disabled={!canPaste} shortcut="Ctrl/⌘ V" />
                    <MenuButton icon={<FolderPlus className="size-4" />} label="创建组" onClick={onCreateGroup} disabled={!canCreateGroup} shortcut="Ctrl/⌘ G" />
                </>
            ) : (
                <>
                    {canCaptureVideoFrame ? (
                        <>
                            <MenuButton icon={<BetweenHorizontalStart className="size-4" />} label="截取首帧" onClick={() => onCaptureVideoFrame("first")} />
                            <MenuButton icon={<GalleryHorizontalEnd className="size-4" />} label="截取尾帧" onClick={() => onCaptureVideoFrame("last")} />
                            <MenuButton icon={<GalleryHorizontal className="size-4" />} label="截取当前帧" onClick={() => onCaptureVideoFrame("current")} />
                            {divider}
                        </>
                    ) : null}
                    {menu.type === "node" ? (
                        <>
                            {!isGroup ? <MenuButton icon={<FolderPlus className="size-4" />} label="保存到素材库" onClick={onSaveAsset} /> : null}
                            <MenuButton icon={<FilePenLine className="size-4" />} label="修改节点名称" onClick={onRename} />
                            <MenuButton icon={<FolderPlus className="size-4" />} label="创建组" onClick={onCreateGroup} disabled={!canCreateGroup} shortcut="Ctrl/⌘ G" />
                            <MenuButton icon={<Copy className="size-4" />} label="复制节点" onClick={onCopy} shortcut="Ctrl/⌘ C" />
                            <MenuButton icon={<CopyPlus className="size-4" />} label="创建副本" onClick={onDuplicate} />
                            {divider}
                        </>
                    ) : null}
                    <MenuButton icon={<Trash2 className="size-4" />} label="删除" onClick={onDelete} danger />
                </>
            )}
        </div>
    );
}

function MenuButton({ icon, label, onClick, shortcut, danger = false, disabled = false }: { icon: ReactNode; label: string; onClick?: () => void; shortcut?: string; danger?: boolean; disabled?: boolean }) {
    return (
        <button
            type="button"
            disabled={disabled}
            className={`flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-xs transition-colors hover:bg-[var(--canvas-hover)] disabled:cursor-not-allowed disabled:opacity-35 ${danger ? "text-[var(--canvas-danger)]" : ""}`}
            onClick={onClick}
        >
            <span className="grid size-4 shrink-0 place-items-center">{icon}</span>
            <span className="min-w-0 flex-1 truncate">{label}</span>
            {shortcut ? <span className="shrink-0 text-[10px] text-[var(--canvas-muted)]">{shortcut}</span> : null}
        </button>
    );
}
