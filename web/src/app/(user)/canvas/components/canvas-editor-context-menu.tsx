"use client";

import { createPortal } from "react-dom";
import { CheckSquare, ClipboardPaste, Copy, Scissors } from "lucide-react";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";

export type CanvasEditorCommand = "copy" | "cut" | "paste" | "selectAll";

type CanvasEditorContextMenuProps = {
    x: number;
    y: number;
    hasSelection: boolean;
    onCommand: (command: CanvasEditorCommand) => void;
};

export function CanvasEditorContextMenu({ x, y, hasSelection, onCommand }: CanvasEditorContextMenuProps) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const buttons = [
        { label: "复制", shortcut: "Ctrl+C", icon: <Copy className="size-3.5" />, command: "copy" as const, disabled: !hasSelection },
        { label: "剪切", shortcut: "Ctrl+X", icon: <Scissors className="size-3.5" />, command: "cut" as const, disabled: !hasSelection },
        { label: "粘贴", shortcut: "Ctrl+V", icon: <ClipboardPaste className="size-3.5" />, command: "paste" as const },
        { label: "全选", shortcut: "Ctrl+A", icon: <CheckSquare className="size-3.5" />, command: "selectAll" as const },
    ];

    return createPortal(
        <div
            className="canvas-prompt-context-menu fixed z-[1200] w-44 rounded-lg border p-1.5"
            style={{ left: Math.min(x, window.innerWidth - 184), top: Math.min(y, window.innerHeight - 150), background: theme.node.panel, borderColor: theme.node.stroke, color: theme.node.text, boxShadow: theme.overlay.shadow }}
            onPointerDown={(event) => event.stopPropagation()}
        >
            {buttons.map((button, index) => (
                <div key={button.command}>
                    {index === 2 ? <div className="my-1.5 h-px" style={{ background: theme.node.stroke }} /> : null}
                    <button
                        type="button"
                        disabled={button.disabled}
                        className="flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-xs transition-colors hover:bg-[var(--canvas-hover)] disabled:cursor-not-allowed disabled:opacity-35"
                        style={{ color: theme.node.text }}
                        onMouseDown={(event) => event.preventDefault()}
                        onClick={() => onCommand(button.command)}
                    >
                        {button.icon}
                        <span className="flex-1">{button.label}</span>
                        <span className="text-[10px]" style={{ color: theme.node.muted }}>{button.shortcut}</span>
                    </button>
                </div>
            ))}
        </div>,
        document.querySelector<HTMLElement>(".canvas-surface") || document.body,
    );
}
