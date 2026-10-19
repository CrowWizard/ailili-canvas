"use client";
import { ControlledImage, ControlledVideo } from "@/components/controlled-media";

import { memo, useEffect, useMemo, useRef, useState, type CSSProperties, type PointerEvent as ReactPointerEvent, type ReactNode } from "react";
import { Dropdown, Input, Pagination, Spin, Tooltip } from "antd";
import { useQuery } from "@tanstack/react-query";
import { ChevronDown, Clapperboard, FileText, Group, Image as ImageIcon, ListFilter, Music2, PanelLeftClose, Plus, Search, Settings2, Type, Video } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";

import { AssetFormModal } from "@/components/assets/asset-form-modal";
import { canvasThemes, type CanvasTheme } from "@/lib/canvas-theme";
import { cn } from "@/lib/utils";
import { fetchAssetLibrary, type AssetLibraryItem } from "@/services/api/assets";
import { useAssetStore, type Asset } from "@/stores/use-asset-store";
import { useThemeStore } from "@/stores/use-theme-store";

import { CanvasNodeType, type CanvasNodeData } from "../types";
import { isCanvasImageNodeType } from "../utils/canvas-panorama";
import type { InsertAssetPayload } from "./asset-picker-modal";

export const CANVAS_ASSET_DRAG_TYPE = "application/x-infinite-canvas-asset";

const PANEL_MOTION_SECONDS = 0.5;
const PANEL_EASE = [0.22, 1, 0.36, 1] as const;
const PANEL_MIN_WIDTH = 220;
const PANEL_MAX_WIDTH = 480;
const ASSET_PAGE_SIZE = 12;

type PanelTab = "canvas" | "assets";

type Props = {
    header: ReactNode;
    nodes: CanvasNodeData[];
    selectedNodeIds: Set<string>;
    open: boolean;
    width: number;
    onCollapse: () => void;
    onWidthChange: (width: number) => void;
    onFocusNode: (nodeId: string) => void;
    onAssetDragStart: (payload: InsertAssetPayload) => void;
    onAssetDragEnd: () => void;
};

const NODE_TYPE_ICON = {
    [CanvasNodeType.Image]: ImageIcon,
    [CanvasNodeType.Panorama]: ImageIcon,
    [CanvasNodeType.Video]: Video,
    [CanvasNodeType.VideoCompose]: Video,
    [CanvasNodeType.Audio]: Music2,
    [CanvasNodeType.Text]: Type,
    [CanvasNodeType.Config]: Settings2,
    [CanvasNodeType.Director]: Clapperboard,
    [CanvasNodeType.Group]: Group,
};
const NODE_TYPE_LABEL = {
    [CanvasNodeType.Image]: "图片",
    [CanvasNodeType.Panorama]: "全景图",
    [CanvasNodeType.Video]: "视频",
    [CanvasNodeType.VideoCompose]: "视频合成",
    [CanvasNodeType.Audio]: "音频",
    [CanvasNodeType.Text]: "文本",
    [CanvasNodeType.Config]: "生成配置",
    [CanvasNodeType.Director]: "导演台",
    [CanvasNodeType.Group]: "组",
};

const NODE_FILTER_OPTIONS = [
    { label: "全部类型", value: "all" },
    { label: "图片", value: CanvasNodeType.Image },
    { label: "全景图", value: CanvasNodeType.Panorama },
    { label: "文本", value: CanvasNodeType.Text },
    { label: "配置", value: CanvasNodeType.Config },
    { label: "视频", value: CanvasNodeType.Video },
    { label: "视频合成", value: CanvasNodeType.VideoCompose },
    { label: "音频", value: CanvasNodeType.Audio },
    { label: "导演台", value: CanvasNodeType.Director },
    { label: "组", value: CanvasNodeType.Group },
];

const ASSET_TYPE_OPTIONS = [
    { label: "全部", value: "" },
    { label: "文本", value: "text" },
    { label: "图片", value: "image" },
    { label: "视频", value: "video" },
    { label: "音频", value: "audio" },
];

export function CanvasSidePanel({ header, nodes, selectedNodeIds, open, width, onCollapse, onWidthChange, onFocusNode, onAssetDragStart, onAssetDragEnd }: Props) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const reducedMotion = useReducedMotion();
    const [tab, setTab] = useState<PanelTab>("canvas");
    const [mounted, setMounted] = useState(open);
    const [closing, setClosing] = useState(false);
    const [resizing, setResizing] = useState(false);

    useEffect(() => {
        if (open) {
            setMounted(true);
            setClosing(false);
            return;
        }
        setClosing(true);
        const timer = window.setTimeout(() => {
            setMounted(false);
            setClosing(false);
        }, PANEL_MOTION_SECONDS * 1000);
        return () => window.clearTimeout(timer);
    }, [open]);

    const startResize = (event: ReactPointerEvent<HTMLButtonElement>) => {
        event.preventDefault();
        const startX = event.clientX;
        const startWidth = width;
        const onMove = (moveEvent: PointerEvent) => onWidthChange(Math.min(PANEL_MAX_WIDTH, Math.max(PANEL_MIN_WIDTH, startWidth + moveEvent.clientX - startX)));
        const onUp = () => {
            window.removeEventListener("pointermove", onMove);
            window.removeEventListener("pointerup", onUp);
            setResizing(false);
        };
        setResizing(true);
        window.addEventListener("pointermove", onMove);
        window.addEventListener("pointerup", onUp);
    };

    if (!mounted) return null;

    return (
        <motion.div
            className="absolute inset-y-0 left-0 z-40 flex h-full max-w-[calc(100vw_-_3rem)] shrink-0 lg:relative lg:z-[60] lg:max-w-none"
            initial={{ width: 0, opacity: 0 }}
            animate={{ width: open ? width + 1 : 0, opacity: open ? 1 : 0 }}
            transition={{ duration: resizing || reducedMotion ? 0 : PANEL_MOTION_SECONDS, ease: PANEL_EASE }}
            style={{ overflow: "clip", pointerEvents: closing ? "none" : undefined }}
        >
            <motion.aside
                className="relative flex h-full max-w-[calc(100vw_-_3rem)] shrink-0 flex-col overflow-hidden border-r lg:max-w-none"
                initial={{ x: reducedMotion ? 0 : -48 }}
                animate={{ x: closing ? -28 : 0 }}
                transition={{ duration: resizing || reducedMotion ? 0 : PANEL_MOTION_SECONDS, ease: PANEL_EASE }}
                style={{ width, background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.node.text }}
                data-canvas-no-zoom
            >
                <div className="h-11 shrink-0 border-b" style={{ borderColor: theme.toolbar.border }}>
                    {header}
                </div>
                <div className="flex shrink-0 items-center gap-1 px-3 py-2">
                    <PanelTabButton label="画布" active={tab === "canvas"} theme={theme} onClick={() => setTab("canvas")} />
                    <PanelTabButton label="资产" active={tab === "assets"} theme={theme} onClick={() => setTab("assets")} />
                </div>
                <div className="min-h-0 flex-1 overflow-hidden pt-2">
                    {tab === "canvas" ? (
                        <CanvasNodesTab nodes={nodes} selectedNodeIds={selectedNodeIds} onFocusNode={onFocusNode} theme={theme} />
                    ) : (
                        <CanvasAssetsTab theme={theme} onAssetDragStart={onAssetDragStart} onAssetDragEnd={onAssetDragEnd} />
                    )}
                </div>
                <div className="flex h-[76px] shrink-0 items-center justify-between px-2 text-xs" style={{ color: theme.node.muted, boxShadow: `inset 0 1px 0 ${theme.toolbar.border}` }}>
                    <Tooltip title="收起左侧面板">
                        <button type="button" aria-label="收起左侧面板" onClick={onCollapse} className="grid size-9 place-items-center rounded-full transition-colors hover:bg-[var(--canvas-hover)]" style={{ color: theme.node.text, "--canvas-hover": theme.toolbar.itemHover } as CSSProperties}>
                            <PanelLeftClose className="size-5" aria-hidden />
                        </button>
                    </Tooltip>
                    <span className="px-1">共 {nodes.length} 节点</span>
                </div>
                <button type="button" className="absolute inset-y-0 right-0 z-40 w-4 translate-x-1/2 cursor-col-resize" onPointerDown={startResize} aria-label="调整左侧面板宽度" />
            </motion.aside>
        </motion.div>
    );
}

function PanelTabButton({ label, active, theme, onClick }: { label: string; active: boolean; theme: CanvasTheme; onClick: () => void }) {
    return (
        <button type="button" onClick={onClick} aria-pressed={active} className="rounded-md px-3 py-1 text-xs font-medium transition-colors" style={{ color: active ? theme.node.text : theme.node.muted, background: active ? theme.toolbar.activeBg : "transparent" }}>
            {label}
        </button>
    );
}

function CanvasNodesTab({ nodes, selectedNodeIds, onFocusNode, theme }: { nodes: CanvasNodeData[]; selectedNodeIds: Set<string>; onFocusNode: (nodeId: string) => void; theme: CanvasTheme }) {
    const [keyword, setKeyword] = useState("");
    const [searchOpen, setSearchOpen] = useState(false);
    const [typeFilter, setTypeFilter] = useState<string>("all");
    const [collapsedGroups, setCollapsedGroups] = useState<Set<string>>(new Set());
    const searchActive = searchOpen || Boolean(keyword.trim());
    const typeLabel = NODE_FILTER_OPTIONS.find((option) => option.value === typeFilter)?.label || "全部类型";
    const rowRefs = useRef<Record<string, HTMLButtonElement | null>>({});
    const statusColors: Record<string, string> = { success: theme.status.success, loading: theme.status.warning, error: theme.status.danger };
    const statusLabels: Record<string, string> = { success: "已完成", loading: "进行中", error: "失败" };

    const filtered = useMemo(() => {
        const query = keyword.trim().toLowerCase();
        const matches = (node: CanvasNodeData) =>
            (typeFilter === "all" || node.type === typeFilter) && (!query || [node.title, NODE_TYPE_LABEL[node.type], node.metadata?.content, node.metadata?.prompt].filter(Boolean).join(" ").toLowerCase().includes(query));
        const matchedIds = new Set(nodes.filter(matches).map((node) => node.id));
        const visibleGroupIds = new Set<string>();
        nodes.forEach((node) => {
            let groupId = node.metadata?.groupId;
            while (groupId) {
                visibleGroupIds.add(groupId);
                groupId = nodes.find((parent) => parent.id === groupId)?.metadata?.groupId;
            }
        });
        const visible = nodes.filter((node) => matches(node) || (node.type === CanvasNodeType.Group && visibleGroupIds.has(node.id)));
        return visible.filter((node) => {
            let groupId = node.metadata?.groupId;
            while (groupId) {
                if (collapsedGroups.has(groupId) && !matchedIds.has(node.id)) return false;
                groupId = nodes.find((parent) => parent.id === groupId)?.metadata?.groupId;
            }
            return true;
        });
    }, [collapsedGroups, keyword, nodes, typeFilter]);

    useEffect(() => {
        const selectedId = Array.from(selectedNodeIds)[0];
        if (selectedId) rowRefs.current[selectedId]?.scrollIntoView({ block: "nearest", behavior: "smooth" });
    }, [selectedNodeIds]);

    return (
        <div className="flex h-full min-w-0 flex-col">
            <div className="flex shrink-0 items-center gap-1 px-3 pb-2">
                {searchOpen ? (
                    <Input
                        autoFocus
                        aria-label="搜索节点"
                        size="small"
                        allowClear
                        className="min-w-0 flex-1"
                        placeholder="搜索节点"
                        value={keyword}
                        onChange={(event) => setKeyword(event.target.value)}
                        onKeyDown={(event) => {
                            if (event.key === "Escape") {
                                event.stopPropagation();
                                setSearchOpen(false);
                            }
                        }}
                    />
                ) : (
                    <span className="h-7 min-w-0 flex-1 truncate px-1 text-xs font-medium leading-7">{typeLabel}</span>
                )}
                <Tooltip title={searchOpen ? "收起节点搜索" : "搜索节点"}>
                    <button
                        type="button"
                        aria-label="搜索节点"
                        aria-expanded={searchOpen}
                        aria-pressed={searchActive}
                        onClick={() => setSearchOpen((value) => !value)}
                        className="grid size-7 shrink-0 place-items-center rounded-md transition-colors hover:bg-[var(--canvas-hover)]"
                        style={{ color: searchActive ? theme.node.text : theme.node.muted, background: searchActive ? theme.toolbar.activeBg : undefined, "--canvas-hover": theme.toolbar.itemHover } as CSSProperties}
                    >
                        <Search className="size-3.5" aria-hidden />
                    </button>
                </Tooltip>
                <Dropdown
                    trigger={["click"]}
                    menu={{
                        items: NODE_FILTER_OPTIONS.map((option) => ({ key: option.value, label: option.label })),
                        selectable: true,
                        selectedKeys: [typeFilter],
                        onClick: ({ key }) => setTypeFilter(key),
                    }}
                >
                    <button
                        type="button"
                        aria-label="筛选节点类型"
                        aria-pressed={typeFilter !== "all"}
                        title={`节点类型：${typeLabel}`}
                        className="grid size-7 shrink-0 place-items-center rounded-md transition-colors hover:bg-[var(--canvas-hover)]"
                        style={{ color: typeFilter !== "all" ? theme.node.text : theme.node.muted, background: typeFilter !== "all" ? theme.toolbar.activeBg : undefined, "--canvas-hover": theme.toolbar.itemHover } as CSSProperties}
                    >
                        <ListFilter className="size-3.5" aria-hidden />
                    </button>
                </Dropdown>
            </div>
            <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
                {filtered.length ? (
                    <div className="space-y-1.5">
                        {filtered.map((node) => {
                            const Icon = NODE_TYPE_ICON[node.type] || FileText;
                            const hasImage = isCanvasImageNodeType(node.type) && node.metadata?.content;
                            const active = selectedNodeIds.has(node.id);
                            let depth = 0;
                            let groupId = node.metadata?.groupId;
                            while (groupId) {
                                depth += 1;
                                groupId = nodes.find((parent) => parent.id === groupId)?.metadata?.groupId;
                            }
                            return (
                                <div
                                    key={node.id}
                                    className={cn("flex w-full items-center rounded-lg transition", active ? "" : "hover:bg-[var(--canvas-hover)]")}
                                    style={active ? { background: theme.toolbar.activeBg } : ({ "--canvas-hover": theme.toolbar.itemHover } as CSSProperties)}
                                >
                                    <button
                                        ref={(element) => {
                                            rowRefs.current[node.id] = element;
                                        }}
                                        type="button"
                                        onClick={() => {
                                            if (node.type === CanvasNodeType.Group) {
                                                setCollapsedGroups((previous) => {
                                                    const next = new Set(previous);
                                                    if (next.has(node.id)) next.delete(node.id);
                                                    else next.add(node.id);
                                                    return next;
                                                });
                                            } else onFocusNode(node.id);
                                        }}
                                        className="flex min-w-0 flex-1 items-center gap-3 px-2 py-2 text-left"
                                        style={{ paddingLeft: `${8 + depth * 16}px` }}
                                    >
                                        <span className="grid size-10 shrink-0 place-items-center overflow-hidden rounded-md">
                                            {hasImage ? <ControlledImage src={node.metadata?.content} alt={node.title} className="size-full object-cover" /> : <Icon className="size-5 opacity-60" />}
                                        </span>
                                        <span className="min-w-0 flex-1 space-y-0.5">
                                            <span className="block truncate text-sm font-medium leading-snug">{node.title || NODE_TYPE_LABEL[node.type] || "未命名节点"}</span>
                                            <span className="block truncate text-xs leading-snug opacity-50">{node.type === CanvasNodeType.Text ? node.metadata?.content || node.metadata?.prompt || "" : NODE_TYPE_LABEL[node.type] || node.type}</span>
                                        </span>
                                        {node.metadata?.status && node.metadata.status !== "idle" ? <span className="size-1.5 shrink-0 rounded-full" role="img" aria-label={statusLabels[node.metadata.status] || node.metadata.status} title={statusLabels[node.metadata.status] || node.metadata.status} style={{ background: statusColors[node.metadata.status] || "transparent" }} /> : null}
                                    </button>
                                </div>
                            );
                        })}
                    </div>
                ) : (
                    <div className="px-2 pt-3 text-left text-xs" style={{ color: theme.node.faint }}>{nodes.length ? "无匹配节点" : "画布暂无节点"}</div>
                )}
            </div>
        </div>
    );
}

const CanvasAssetsTab = memo(function CanvasAssetsTab({ theme, onAssetDragStart, onAssetDragEnd }: { theme: CanvasTheme; onAssetDragStart: (payload: InsertAssetPayload) => void; onAssetDragEnd: () => void }) {
    const [source, setSource] = useState<"mine" | "library">("mine");
    const [keyword, setKeyword] = useState("");
    const [type, setType] = useState("");
    const [searchOpen, setSearchOpen] = useState(false);
    const [formOpen, setFormOpen] = useState(false);
    const searchActive = searchOpen || Boolean(keyword.trim());
    const typeLabel = ASSET_TYPE_OPTIONS.find((option) => option.value === type)?.label || "全部";

    return (
        <div className="flex h-full min-w-0 flex-col">
            <div className="flex shrink-0 items-center gap-1 px-3 pb-2">
                {searchOpen ? (
                    <Input
                        autoFocus
                        aria-label="搜索素材"
                        size="small"
                        allowClear
                        className="min-w-0 flex-1"
                        placeholder="搜索素材"
                        value={keyword}
                        onChange={(event) => setKeyword(event.target.value)}
                        onKeyDown={(event) => {
                            if (event.key === "Escape") {
                                event.stopPropagation();
                                setSearchOpen(false);
                            }
                        }}
                    />
                ) : (
                    <Dropdown
                        trigger={["click"]}
                        menu={{
                            items: [{ key: "mine", label: "我的素材" }, { key: "library", label: "素材库" }],
                            selectable: true,
                            selectedKeys: [source],
                            onClick: ({ key }) => setSource(key as "mine" | "library"),
                        }}
                    >
                        <button type="button" aria-label="素材来源" className="flex h-7 min-w-0 flex-1 items-center gap-1 rounded-md px-1 text-xs font-medium transition-colors hover:bg-[var(--canvas-hover)]" style={{ "--canvas-hover": theme.toolbar.itemHover } as CSSProperties}>
                            <span className="truncate">{source === "mine" ? "我的素材" : "素材库"}</span>
                            <ChevronDown className="size-3 shrink-0" style={{ color: theme.node.muted }} aria-hidden />
                        </button>
                    </Dropdown>
                )}
                <Tooltip title={searchOpen ? "收起素材搜索" : "搜索素材"}>
                    <button
                        type="button"
                        aria-label="搜索素材"
                        aria-expanded={searchOpen}
                        aria-pressed={searchActive}
                        onClick={() => setSearchOpen((value) => !value)}
                        className="grid size-7 shrink-0 place-items-center rounded-md transition-colors hover:bg-[var(--canvas-hover)]"
                        style={{ color: searchActive ? theme.node.text : theme.node.muted, background: searchActive ? theme.toolbar.activeBg : undefined, "--canvas-hover": theme.toolbar.itemHover } as CSSProperties}
                    >
                        <Search className="size-3.5" aria-hidden />
                    </button>
                </Tooltip>
                <Dropdown
                    trigger={["click"]}
                    menu={{
                        items: ASSET_TYPE_OPTIONS.map((option) => ({ key: option.value || "all", label: option.label })),
                        selectable: true,
                        selectedKeys: [type || "all"],
                        onClick: ({ key }) => setType(key === "all" ? "" : key),
                    }}
                >
                    <button
                        type="button"
                        aria-label="筛选素材类型"
                        title={`素材类型：${typeLabel}`}
                        className="grid size-7 shrink-0 place-items-center rounded-md transition-colors hover:bg-[var(--canvas-hover)]"
                        style={{ color: type ? theme.node.text : theme.node.muted, background: type ? theme.toolbar.activeBg : undefined, "--canvas-hover": theme.toolbar.itemHover } as CSSProperties}
                    >
                        <ListFilter className="size-3.5" aria-hidden />
                    </button>
                </Dropdown>
                {source === "mine" ? (
                    <Tooltip title="添加素材">
                        <button type="button" aria-label="添加素材" onClick={() => setFormOpen(true)} className="grid size-7 shrink-0 place-items-center rounded-md transition-colors hover:bg-[var(--canvas-hover)]" style={{ color: theme.node.muted, "--canvas-hover": theme.toolbar.itemHover } as CSSProperties}>
                            <Plus className="size-3.5" aria-hidden />
                        </button>
                    </Tooltip>
                ) : null}
            </div>
            {source === "mine" ? (
                <MyAssetsTab theme={theme} keyword={keyword} type={type} onAssetDragStart={onAssetDragStart} onAssetDragEnd={onAssetDragEnd} />
            ) : (
                <LibraryAssetsTab theme={theme} keyword={keyword} type={type} onAssetDragStart={onAssetDragStart} onAssetDragEnd={onAssetDragEnd} />
            )}
            <AssetFormModal open={formOpen} onClose={() => setFormOpen(false)} />
        </div>
    );
});

function MyAssetsTab({ theme, keyword, type, onAssetDragStart, onAssetDragEnd }: { theme: CanvasTheme; keyword: string; type: string; onAssetDragStart: (payload: InsertAssetPayload) => void; onAssetDragEnd: () => void }) {
    const assets = useAssetStore((state) => state.assets);
    const filtered = useMemo(() => {
        const query = keyword.trim().toLowerCase();
        return assets.filter((asset) => (!type || asset.kind === type) && (!query || [asset.title, ...(asset.tags || [])].join(" ").toLowerCase().includes(query)));
    }, [assets, keyword, type]);

    return (
        <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
            {filtered.length ? (
                <div className="grid grid-cols-2 gap-2 px-1 pt-1">
                    {filtered.map((asset) => (
                        <AssetDragCard key={asset.id} asset={asset} theme={theme} onAssetDragStart={onAssetDragStart} onAssetDragEnd={onAssetDragEnd} />
                    ))}
                </div>
            ) : (
                <div className="px-2 pt-3 text-left text-xs" style={{ color: theme.node.faint }}>暂无素材</div>
            )}
        </div>
    );
}

function LibraryAssetsTab({ theme, keyword, type, onAssetDragStart, onAssetDragEnd }: { theme: CanvasTheme; keyword: string; type: string; onAssetDragStart: (payload: InsertAssetPayload) => void; onAssetDragEnd: () => void }) {
    const [page, setPage] = useState(1);
    const query = useQuery({
        queryKey: ["canvas-side-library-assets", keyword, type, page],
        queryFn: () => fetchAssetLibrary({ keyword, type, page, pageSize: ASSET_PAGE_SIZE }),
        retry: false,
    });
    const items = query.data?.items || [];

    useEffect(() => setPage(1), [keyword, type]);

    return (
        <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
            {query.isLoading ? (
                <div className="flex justify-center pt-16">
                    <Spin size="small" />
                </div>
            ) : items.length ? (
                <div className="grid grid-cols-2 gap-2 px-1 pt-1">
                    {items.map((asset) => (
                        <LibraryAssetDragCard key={asset.id} asset={asset} theme={theme} onAssetDragStart={onAssetDragStart} onAssetDragEnd={onAssetDragEnd} />
                    ))}
                </div>
            ) : (
                <div className="px-2 pt-3 text-left text-xs" style={{ color: theme.node.faint }}>暂无素材</div>
            )}
            {query.data?.total && query.data.total > ASSET_PAGE_SIZE ? (
                <Pagination className="mt-3 flex justify-center" size="small" simple current={page} pageSize={ASSET_PAGE_SIZE} total={query.data.total} showSizeChanger={false} onChange={setPage} />
            ) : null}
        </div>
    );
}

function AssetDragCard({ asset, theme, onAssetDragStart, onAssetDragEnd }: { asset: Asset; theme: CanvasTheme; onAssetDragStart: (payload: InsertAssetPayload) => void; onAssetDragEnd: () => void }) {
    return (
        <DraggableAssetCard
            theme={theme}
            title={asset.title}
            payload={assetPayload(asset)}
            kind={asset.kind}
            imageUrl={asset.kind === "text" ? asset.coverUrl : asset.kind === "image" ? asset.coverUrl || asset.data.dataUrl : asset.kind === "video" ? asset.coverUrl || asset.data.url : ""}
            text={asset.kind === "text" ? asset.data.content : ""}
            onAssetDragStart={onAssetDragStart}
            onAssetDragEnd={onAssetDragEnd}
        />
    );
}

function LibraryAssetDragCard({ asset, theme, onAssetDragStart, onAssetDragEnd }: { asset: AssetLibraryItem; theme: CanvasTheme; onAssetDragStart: (payload: InsertAssetPayload) => void; onAssetDragEnd: () => void }) {
    return (
        <DraggableAssetCard
            theme={theme}
            title={asset.title}
            payload={libraryPayload(asset)}
            kind={asset.type}
            imageUrl={asset.coverUrl || asset.url}
            text={asset.content || asset.description}
            onAssetDragStart={onAssetDragStart}
            onAssetDragEnd={onAssetDragEnd}
        />
    );
}

function DraggableAssetCard({
    theme,
    title,
    payload,
    kind,
    imageUrl,
    text,
    onAssetDragStart,
    onAssetDragEnd,
}: {
    theme: CanvasTheme;
    title: string;
    payload: InsertAssetPayload;
    kind: "text" | "image" | "video" | "audio";
    imageUrl: string;
    text: string;
    onAssetDragStart: (payload: InsertAssetPayload) => void;
    onAssetDragEnd: () => void;
}) {
    return (
        <div
            draggable
            title={title}
            onDragStart={(event) => {
                event.dataTransfer.setData(CANVAS_ASSET_DRAG_TYPE, "asset");
                event.dataTransfer.effectAllowed = "copy";
                onAssetDragStart(payload);
            }}
            onDragEnd={onAssetDragEnd}
            className="group relative aspect-square cursor-grab overflow-hidden rounded-lg border transition-colors hover:border-[var(--ring)] active:cursor-grabbing"
            style={{ borderColor: theme.node.stroke, background: theme.node.panel }}
        >
            {kind === "text" ? (
                imageUrl ? (
                    <div className="flex size-full flex-col">
                        <ControlledImage src={imageUrl} alt={title} className="h-1/2 w-full object-cover" />
                        <div className="h-1/2 overflow-hidden whitespace-pre-wrap break-words p-2.5 text-[11px] leading-snug opacity-80">{text}</div>
                    </div>
                ) : (
                    <div className="size-full overflow-hidden whitespace-pre-wrap break-words p-2.5 text-[11px] leading-snug opacity-80">{text}</div>
                )
            ) : kind === "audio" ? (
                <span className="grid size-full place-items-center">
                    <Music2 className="size-8 opacity-45" />
                </span>
            ) : imageUrl ? (
                kind === "video" ? (
                    <ControlledVideo src={imageUrl + "#t=0.1"} muted playsInline preload="metadata" className="size-full object-cover transition duration-300 group-hover:scale-[1.04]" />
                ) : (
                    <ControlledImage src={imageUrl} alt={title} className="size-full object-cover transition duration-300 group-hover:scale-[1.04]" />
                )
            ) : (
                <span className="grid size-full place-items-center">
                    <FileText className="size-8 opacity-45" />
                </span>
            )}
        </div>
    );
}

function assetPayload(asset: Asset): InsertAssetPayload {
    if (asset.kind === "text") return { kind: "text", content: asset.data.content, title: asset.title, assetId: asset.id, source: "asset" };
    if (asset.kind === "image")
        return {
            kind: "image",
            dataUrl: asset.data.dataUrl,
            storageKey: asset.data.storageKey,
            title: asset.title,
            assetId: asset.id,
            width: asset.data.width,
            height: asset.data.height,
            bytes: asset.data.bytes,
            mimeType: asset.data.mimeType,
            source: "asset",
        };
    if (asset.kind === "video")
        return { kind: "video", url: asset.data.url, storageKey: asset.data.storageKey, title: asset.title, assetId: asset.id, width: asset.data.width, height: asset.data.height, bytes: asset.data.bytes, mimeType: asset.data.mimeType, source: "asset" };
    return { kind: "audio", url: asset.data.url, storageKey: asset.data.storageKey, title: asset.title, assetId: asset.id, bytes: asset.data.bytes, mimeType: asset.data.mimeType, durationMs: asset.data.durationMs, source: "asset" };
}

function libraryPayload(asset: AssetLibraryItem): InsertAssetPayload {
    if (asset.type === "text") return { kind: "text", content: asset.content, title: asset.title, assetId: asset.id, source: "library" };
    if (asset.type === "image") return { kind: "image", dataUrl: asset.url, title: asset.title, assetId: asset.id, source: "library" };
    if (asset.type === "video") return { kind: "video", url: asset.url, title: asset.title, assetId: asset.id, source: "library" };
    return { kind: "audio", url: asset.url, title: asset.title, assetId: asset.id, source: "library" };
}
