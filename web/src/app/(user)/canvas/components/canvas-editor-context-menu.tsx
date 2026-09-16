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
            className="canvas-prompt-context-menu fixed z-[1200] w-44 rounded-lg border border-white/10 bg-[#19191b] p-1.5 text-[#f2f2f3] shadow-[0_14px_38px_rgba(0,0,0,.42)]"
            style={{ left: Math.min(x, window.innerWidth - 184), top: Math.min(y, window.innerHeight - 150) }}
            onPointerDown={(event) => event.stopPropagation()}
        >
            {buttons.map((button, index) => (
                <div key={button.command}>
                    {index === 2 ? <div className="my-1.5 h-px bg-white/10" /> : null}
                    <button
                        type="button"
                        disabled={button.disabled}
                        className="flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-xs transition-colors hover:bg-white/10 disabled:cursor-not-allowed disabled:opacity-35"
                        style={{ color: theme.node.text }}
                        onMouseDown={(event) => event.preventDefault()}
                        onClick={() => onCommand(button.command)}
                    >
                        {button.icon}
                        <span className="flex-1">{button.label}</span>
                        <span className="text-[10px] text-white/35">{button.shortcut}</span>
                    </button>
                </div>
            ))}
        </div>,
        document.body,
    );
}
