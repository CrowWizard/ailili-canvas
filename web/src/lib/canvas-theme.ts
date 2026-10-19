export type CanvasColorTheme = "light" | "dark";
export type CanvasBackgroundMode = "dots" | "lines" | "blank";

export const canvasThemes = {
    light: {
        // 页面背景与画布纹理
        canvas: {
            background: "#f4f2ed",
            dot: "rgba(68,64,60,.22)",
            dotHighlight: "rgba(68,64,60,.56)",
            line: "rgba(68,64,60,.12)",
            selectionStroke: "#1c1917",
            selectionFill: "rgba(28,25,23,.06)",
        },
        // 节点、面板、边框与弱文字
        node: {
            label: "#57534e",
            fill: "#e7e5df",
            panel: "#fbfaf7",
            stroke: "#d6d3ca",
            activeStroke: "#1c1917",
            placeholder: "#8a8479",
            text: "#292524",
            muted: "#78716c",
            faint: "#a8a29e",
        },
        // 工具栏与主交互色
        toolbar: {
            panel: "#fbfaf7",
            border: "#d6d3ca",
            item: "#57534e",
            itemHover: "#e7e5df",
            activeBg: "#e7e5df",
            activeText: "#292524",
        },
        action: { background: "#292524", foreground: "#fbfaf7", hover: "#44403c" },
        status: { success: "#15803d", warning: "#a16207", danger: "#b91c1c", info: "#1d4ed8" },
        overlay: { mask: "rgba(28,25,23,.56)", shadow: "0 8px 24px rgba(28,25,23,.10)" },
    },
    dark: {
        canvas: {
            background: "#181715",
            dot: "rgba(245,245,244,.16)",
            dotHighlight: "rgba(245,245,244,.48)",
            line: "rgba(245,245,244,.10)",
            selectionStroke: "#fafaf9",
            selectionFill: "rgba(250,250,249,.10)",
        },
        node: {
            label: "#d6d3d1",
            fill: "#292524",
            panel: "#1f1d1a",
            stroke: "#44403c",
            activeStroke: "#fafaf9",
            placeholder: "#a8a29e",
            text: "#f5f5f4",
            muted: "#d6d3d1",
            faint: "#78716c",
        },
        toolbar: {
            panel: "#1f1d1a",
            border: "#44403c",
            item: "#d6d3d1",
            itemHover: "#292524",
            activeBg: "#3a3631",
            activeText: "#f5f5f4",
        },
        action: { background: "#e7e5df", foreground: "#1f1d1a", hover: "#fafaf9" },
        status: { success: "#86b89a", warning: "#dbc18c", danger: "#f1958d", info: "#a3bced" },
        overlay: { mask: "rgba(12,11,10,.72)", shadow: "0 8px 24px rgba(0,0,0,.24)" },
    },
} as const;

export type CanvasTheme = (typeof canvasThemes)[CanvasColorTheme];
