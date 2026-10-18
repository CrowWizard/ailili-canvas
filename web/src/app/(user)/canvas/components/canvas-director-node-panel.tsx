"use client";

import { Layers3 } from "lucide-react";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";

export function CanvasDirectorNodePanel({ onOpen }: { onOpen: () => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];

    return (
        <div className="flex h-full w-full flex-col items-center justify-center gap-4 px-6 text-center" style={{ color: theme.node.text }}>
            <Layers3 className="size-11" strokeWidth={1.8} style={{ color: theme.node.muted }} />
            <p className="m-0 text-sm leading-6" style={{ color: theme.node.muted }}>在3D空间中搭建场景并进行多视角截图</p>
            <button
                type="button"
                className="rounded-lg border px-4 py-2 text-sm font-medium transition-colors hover:opacity-80"
                style={{ background: theme.toolbar.itemHover, borderColor: theme.node.stroke, color: theme.node.text }}
                onMouseDown={(event) => event.stopPropagation()}
                onClick={(event) => {
                    event.stopPropagation();
                    onOpen();
                }}
            >
                打开导演台
            </button>
        </div>
    );
}