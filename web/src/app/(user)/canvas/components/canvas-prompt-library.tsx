"use client";

import { useState } from "react";
import { Button, Tooltip } from "antd";
import { BookOpen, ChevronRight } from "lucide-react";

import { PromptSelectDialog } from "@/components/prompts/prompt-select-dialog";
import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";

export function CanvasPromptLibrary({ onSelect, inline = false, open: controlledOpen, onOpenChange }: { onSelect: (prompt: string) => void; inline?: boolean; open?: boolean; onOpenChange?: (open: boolean) => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const [localOpen, setLocalOpen] = useState(false);
    const open = controlledOpen ?? localOpen;
    const setOpen = (next: boolean) => onOpenChange ? onOpenChange(next) : setLocalOpen(next);

    return (
        <>
            <Tooltip title="提示词库">
                <Button
                    type="text"
                    className={inline ? "!h-7 !rounded-lg !px-2 !text-xs" : "!h-8 !w-8 !min-w-8 shrink-0 !rounded-full !bg-transparent !p-0"}
                    style={{ color: theme.node.text, background: inline ? theme.toolbar.activeBg : "transparent" }}
                    icon={<BookOpen className="size-3.5" />}
                    onClick={() => setOpen(true)}
                    aria-label="提示词库"
                >
                    {inline ? (
                        <span className="inline-flex items-center gap-0.5">
                            快捷提示词
                            <ChevronRight className="size-3" />
                        </span>
                    ) : null}
                </Button>
            </Tooltip>
            <PromptSelectDialog open={open} onOpenChange={setOpen} onSelect={onSelect} />
        </>
    );
}
