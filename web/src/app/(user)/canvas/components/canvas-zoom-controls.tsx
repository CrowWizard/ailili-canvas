import type { CSSProperties, ReactNode } from "react";
import { Compass, Focus, HelpCircle, PanelLeftClose, PanelLeftOpen } from "lucide-react";
import { useState } from "react";
import { Modal, Tooltip } from "antd";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";

type CanvasZoomControlsProps = {
    scale: number;
    onScaleChange: (scale: number) => void;
    onReset: () => void;
    isMiniMapOpen: boolean;
    onToggleMiniMap: () => void;
    sidePanelOpen: boolean;
    onToggleSidePanel: () => void;
};

export function CanvasZoomControls({ scale, onScaleChange, onReset, isMiniMapOpen, onToggleMiniMap, sidePanelOpen, onToggleSidePanel }: CanvasZoomControlsProps) {
    const [shortcutsOpen, setShortcutsOpen] = useState(false);
    const colorTheme = useThemeStore((state) => state.theme);
    const theme = canvasThemes[colorTheme];
    const iconButtonStyle = { color: theme.node.text, "--canvas-hover": theme.toolbar.itemHover } as CSSProperties;
    const iconButtonClass = "grid size-9 place-items-center rounded-full transition hover:bg-[var(--canvas-hover)]";

    return (
        <div className="absolute bottom-5 left-5 z-50 flex items-center gap-1" onMouseDown={(event) => event.stopPropagation()} onPointerDown={(event) => event.stopPropagation()}>
            <Tooltip title={sidePanelOpen ? "收起左侧面板" : "展开左侧面板"}>
                <button
                    type="button"
                    className={iconButtonClass}
                    style={sidePanelOpen ? { ...iconButtonStyle, background: theme.toolbar.itemHover } : iconButtonStyle}
                    onClick={onToggleSidePanel}
                    aria-label={sidePanelOpen ? "收起左侧面板" : "展开左侧面板"}
                >
                    {sidePanelOpen ? <PanelLeftClose className="size-5" /> : <PanelLeftOpen className="size-5" />}
                </button>
            </Tooltip>
            <Tooltip title={isMiniMapOpen ? "关闭小地图" : "打开小地图"}>
                <button
                    type="button"
                    className={iconButtonClass}
                    style={isMiniMapOpen ? { ...iconButtonStyle, background: theme.toolbar.itemHover } : iconButtonStyle}
                    onClick={onToggleMiniMap}
                    aria-label={isMiniMapOpen ? "关闭小地图" : "打开小地图"}
                >
                    <Compass className="size-5" />
                </button>
            </Tooltip>
            <Tooltip title="重置视图">
                <button type="button" className={iconButtonClass} style={iconButtonStyle} onClick={onReset} aria-label="重置视图">
                    <Focus className="size-5" />
                </button>
            </Tooltip>
            <Tooltip title="放大/缩小画布">
                <input
                    type="range"
                    min="5"
                    max="500"
                    step="1"
                    value={Math.round(scale * 100)}
                    className="mx-1 w-24"
                    style={{ accentColor: theme.node.activeStroke }}
                    onChange={(event) => onScaleChange(Number(event.target.value) / 100)}
                    aria-label="放大/缩小画布"
                />
            </Tooltip>
            <span className="w-10 text-right text-xs tabular-nums" style={{ color: theme.node.muted }}>
                {Math.round(scale * 100)}%
            </span>
            <Tooltip title="快捷键">
                <button
                    type="button"
                    className={iconButtonClass}
                    style={shortcutsOpen ? { ...iconButtonStyle, background: theme.toolbar.itemHover } : iconButtonStyle}
                    onClick={() => setShortcutsOpen(true)}
                    aria-label="快捷键"
                >
                    <HelpCircle className="size-5" />
                </button>
            </Tooltip>
            <Modal title="快捷键" open={shortcutsOpen} onCancel={() => setShortcutsOpen(false)} footer={null} centered>
                <div className="space-y-3 border-t pt-4 text-sm" style={{ borderColor: theme.node.stroke }}>
                    <Shortcut label="Space + 拖动" value="临时反转选择/移动工具" />
                    <Shortcut label="滚轮" value="移动画布" />
                    <Shortcut label="Ctrl / Cmd + 滚轮" value="缩放画布" />
                    <Shortcut label="拖动" value="使用当前工具操作画布" />
                    <Shortcut label="Shift / Ctrl / Cmd + 点击" value="追加选择节点" />
                    <Shortcut label="Ctrl / Cmd + G" value="创建组" />
                    <Shortcut label="Ctrl / Cmd + C / V" value="复制 / 粘贴节点" />
                    <Shortcut label="Delete / Backspace" value="删除选中" />
                </div>
            </Modal>
        </div>
    );
}

function Shortcut({ label, value }: { label: ReactNode; value: string }) {
    return (
        <div className="flex items-center justify-between gap-4">
            <span className="text-base font-medium">{label}</span>
            <span className="opacity-60">{value}</span>
        </div>
    );
}
