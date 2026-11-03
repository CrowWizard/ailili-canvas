"use client";

import { memo, useCallback, useEffect, useId, useMemo, useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from "react";
import { Clapperboard, Focus, Globe2, Group, ImageIcon, Info, Layers3, Minus, Music2, Plus, Settings2, Type, Video, X } from "lucide-react";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import { NODE_DEFAULT_SIZE } from "../constants";
import type { CanvasProject } from "../stores/use-canvas-store";
import { CanvasNodeType, type CanvasNodeData, type CanvasNodeMetadata, type ViewportTransform } from "../types";
import { getNodeBounds } from "../utils/canvas-group";
import { InfiniteCanvas } from "./infinite-canvas";
import styles from "./read-only-canvas.module.css";

const NODE_ICONS = {
    [CanvasNodeType.Image]: ImageIcon,
    [CanvasNodeType.Panorama]: Globe2,
    [CanvasNodeType.Text]: Type,
    [CanvasNodeType.Config]: Settings2,
    [CanvasNodeType.Video]: Video,
    [CanvasNodeType.VideoCompose]: Layers3,
    [CanvasNodeType.Audio]: Music2,
    [CanvasNodeType.Director]: Clapperboard,
    [CanvasNodeType.Group]: Group,
};

const SETTINGS: readonly [keyof CanvasNodeMetadata, string][] = [
    ["generationMode", "生成类型"], ["generationType", "图片方式"], ["model", "模型"],
    ["size", "尺寸 / 比例"], ["quality", "图片质量"], ["count", "数量"],
    ["seconds", "视频时长"], ["vquality", "视频质量"], ["mode", "模式"],
    ["negativePrompt", "反向提示词"], ["generateAudio", "生成音频"],
    ["characterOrientation", "角色朝向"], ["watermark", "水印"],
    ["audioVoice", "音色"], ["audioFormat", "音频格式"], ["audioSpeed", "语速"],
    ["audioInstructions", "声音指令"], ["grokTtsVoice", "Grok 音色"],
    ["grokTtsLanguage", "Grok 语言"], ["grokTtsFormat", "Grok 音频格式"], ["grokTtsSpeed", "Grok 语速"],
    ["glmTtsVoice", "GLM 音色"], ["glmTtsFormat", "GLM 音频格式"], ["glmTtsSpeed", "GLM 语速"],
    ["mimoTtsVoice", "MiMo 音色"], ["mimoTtsFormat", "MiMo 音频格式"],
    ["mimoVoiceDesignPrompt", "声音设计"], ["geminiTtsVoice", "Gemini 音色"],
    ["multiShot", "多镜头"], ["shotType", "镜头类型"], ["panoramaProjection", "全景投影"],
    ["naturalWidth", "媒体原始宽度"], ["naturalHeight", "媒体原始高度"],
    ["durationMs", "媒体时长（毫秒）"], ["mimeType", "媒体类型"],
];

const PROMPTS: readonly [keyof CanvasNodeMetadata, string][] = [
    ["composerContent", "创作内容"], ["prompt", "提示词"], ["sequencePrompt", "分镜内容"],
    ["panoramaSourcePrompt", "全景描述"], ["panoramaFinalPrompt", "全景提示词"],
    ["imagePromptCompiled", "实际图片提示词"],
];

// Only publication media routes are allowed; private storage access stays unavailable.
function publicMediaUrl(source?: string) {
	if (!source) return undefined;
	try {
		const url = new URL(source, window.location.origin);
		if (url.origin !== window.location.origin || url.username || url.password) return undefined;
		return /^\/api\/showcase\/[^/]+\/files\/[^/]+\/(?:content|thumbnail)$/.test(url.pathname) ? `${url.pathname}${url.search}` : undefined;
	} catch {
		return undefined;
	}
}

function publicThumbnailUrl(source: string | undefined, size: 160 | 640 | 1600) {
	const safeSource = publicMediaUrl(source);
	if (!safeSource) return undefined;
	const url = new URL(safeSource, window.location.origin);
	url.pathname = url.pathname.replace(/\/(?:content|thumbnail)$/, "/thumbnail");
	url.searchParams.set("size", String(size));
	return `${url.pathname}${url.search}`;
}

function nodeTitle(node: CanvasNodeData) {
    return node.title || NODE_DEFAULT_SIZE[node.type]?.title || "画布节点";
}

function directorSnapshot(value: unknown) {
    if (!value || typeof value !== "object" || Array.isArray(value)) return null;
    const project = value as Record<string, unknown>;
    // The public API recursively sanitizes these scene fields. Do not expose
    // arbitrary editor metadata, runtime state, captures or service settings.
    return Object.fromEntries(["version", "scene", "assets", "objects", "cameras", "activeCameraId", "panoramaAssetId", "timeline"]
        .filter((key) => project[key] !== undefined)
        .map((key) => [key, project[key]]));
}

export function ReadOnlyCanvas({ project, footerActions }: { project: CanvasProject; footerActions?: ReactNode }) {
    const colorTheme = useThemeStore((state) => state.theme);
    const theme = canvasThemes[colorTheme];
    const containerRef = useRef<HTMLDivElement>(null);
    const dialogRef = useRef<HTMLDialogElement>(null);
    const fittingRef = useRef(true);
    const [viewport, setViewport] = useState<ViewportTransform>({ x: 0, y: 0, k: 1 });
    const [selectedId, setSelectedId] = useState<string | null>(null);
    const markerId = useId().replace(/:/g, "");
    const hintId = useId();
    const dialogTitleId = useId();
    const scene = useMemo(() => {
        const nodesById = new Map(project.nodes.map((node) => [node.id, node]));
        const bounds = project.nodes.length ? getNodeBounds(project.nodes) : null;
        if (bounds) bounds.top -= 36;
        const connections = project.connections.flatMap((connection) => {
            const from = nodesById.get(connection.fromNodeId);
            const to = nodesById.get(connection.toNodeId);
            if (!from || !to) return [];
            const startX = from.position.x + from.width;
            const startY = from.position.y + from.height / 2;
            const endX = to.position.x;
            const endY = to.position.y + to.height / 2;
            const bend = Math.max(Math.abs(endX - startX) / 2, 50);
            if (bounds) {
                bounds.left = Math.min(bounds.left, endX - bend);
                bounds.right = Math.max(bounds.right, startX + bend);
            }
            return [{ id: connection.id, path: `M ${startX} ${startY} C ${startX + bend} ${startY}, ${endX - bend} ${endY}, ${endX} ${endY}` }];
        });
        return { nodesById, bounds, connections };
    }, [project.nodes, project.connections]);
    const selectedNode = selectedId ? scene.nodesById.get(selectedId) : undefined;

    const fit = useCallback(() => {
        const container = containerRef.current;
        if (!container) return;
        fittingRef.current = true;
        const { width, height } = container.getBoundingClientRect();
        if (!width || !height) return;
        const bounds = scene.bounds;
        if (!bounds) {
            setViewport({ x: width / 2, y: height / 2, k: 1 });
            return;
        }
        const k = Math.min(1, Math.max(1, width - 80) / Math.max(1, bounds.right - bounds.left), Math.max(1, height - 160) / Math.max(1, bounds.bottom - bounds.top));
        setViewport({ x: width / 2 - (bounds.left + bounds.right) / 2 * k, y: (height - 24) / 2 - (bounds.top + bounds.bottom) / 2 * k, k });
    }, [scene.bounds]);

    useEffect(() => {
        fit();
        const container = containerRef.current;
        if (!container) return;
        const observer = new ResizeObserver(() => {
            if (fittingRef.current) fit();
        });
        observer.observe(container);
        return () => observer.disconnect();
    }, [fit, project.id]);

    useEffect(() => {
        const dialog = dialogRef.current;
        if (!dialog) return;
        if (selectedNode && !dialog.open) dialog.showModal();
        if (!selectedNode && dialog.open) dialog.close();
    }, [selectedNode]);

    const changeViewport = useCallback((next: ViewportTransform) => {
        fittingRef.current = false;
        setViewport(next);
    }, []);

    const zoom = useCallback((factor: number) => {
        const container = containerRef.current;
        if (!container) return;
        fittingRef.current = false;
        const { width, height } = container.getBoundingClientRect();
        setViewport((current) => {
            const k = Math.min(5, Math.max(Math.min(0.05, current.k), current.k * factor));
            return { x: width / 2 - (width / 2 - current.x) / current.k * k, y: height / 2 - (height / 2 - current.y) / current.k * k, k };
        });
    }, []);

    const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
        if (event.target !== event.currentTarget) return;
        const movement: Record<string, [number, number]> = { ArrowLeft: [64, 0], ArrowRight: [-64, 0], ArrowUp: [0, 64], ArrowDown: [0, -64] };
        const delta = movement[event.key];
        if (delta) {
            event.preventDefault();
            fittingRef.current = false;
            setViewport((current) => ({ ...current, x: current.x + delta[0], y: current.y + delta[1] }));
        } else if (event.key === "+" || event.key === "=") {
            event.preventDefault();
            zoom(1.25);
        } else if (event.key === "-") {
            event.preventDefault();
            zoom(0.8);
        }
    };

    const variables = {
        "--readonly-panel": theme.node.panel,
        "--readonly-fill": theme.node.fill,
        "--readonly-border": theme.node.stroke,
        "--readonly-text": theme.node.text,
        "--readonly-muted": theme.node.muted,
        "--readonly-hover": theme.toolbar.itemHover,
        "--readonly-mask": theme.overlay.mask,
        colorScheme: colorTheme,
    } as CSSProperties;

    return (
        <div
            className={styles.root}
            style={variables}
            role="region"
            aria-label={`${project.title || "作品"}，只读画布`}
            aria-describedby={hintId}
            tabIndex={0}
            onKeyDown={handleKeyDown}
            onKeyDownCapture={(event) => { if (event.code === "Space") event.stopPropagation(); }}
            onKeyUpCapture={(event) => { if (event.code === "Space") event.stopPropagation(); }}
            onPointerDownCapture={(event) => {
                if (event.target instanceof Element && event.target.closest("[data-readonly-content]")) event.stopPropagation();
            }}
        >
            <InfiniteCanvas containerRef={containerRef} viewport={viewport} tool="pan" backgroundMode={project.backgroundMode} onViewportChange={changeViewport}>
                <svg className={styles.connections} aria-hidden="true">
                    <defs><marker id={markerId} markerWidth="7" markerHeight="7" refX="6" refY="3.5" orient="auto"><path d="M 0 0 L 7 3.5 L 0 7 Z" fill={theme.node.muted} /></marker></defs>
                    {scene.connections.map((connection) => <path key={connection.id} data-connection-id={connection.id} d={connection.path} fill="none" stroke={theme.node.muted} strokeWidth="2" strokeOpacity="0.82" markerEnd={`url(#${markerId})`} />)}
                </svg>
                {project.nodes.filter((node) => node.type === CanvasNodeType.Group).map((node) => <ReadonlyNode key={node.id} node={node} onInspect={setSelectedId} />)}
                {project.nodes.filter((node) => node.type !== CanvasNodeType.Group).map((node) => <ReadonlyNode key={node.id} node={node} onInspect={setSelectedId} />)}
            </InfiniteCanvas>
            {!project.nodes.length ? <div className={styles.empty}>此作品的画布暂无节点</div> : null}
            <div className={styles.bottomDock}>
            <p className={styles.hint} id={hintId}>只读预览 · 拖动空白处移动 · 双指缩放 / Ctrl + 滚轮<span className={styles.keyboardHint}> · 聚焦画布后用方向键移动、+ / − 缩放</span></p>
            <div className={styles.toolbar} role="group" aria-label="画布视图控制">
                <button type="button" onClick={() => zoom(0.8)} aria-label="缩小画布" title="缩小画布" disabled={viewport.k <= 0.05}><Minus size={17} aria-hidden="true" /></button>
                <output className={styles.zoom} aria-label="当前缩放比例">{Math.round(viewport.k * 100)}%</output>
                <button type="button" onClick={() => zoom(1.25)} aria-label="放大画布" title="放大画布" disabled={viewport.k >= 5}><Plus size={17} aria-hidden="true" /></button>
                <span className={styles.divider} aria-hidden="true" />
                <button type="button" className={styles.fitButton} onClick={fit}><Focus size={17} aria-hidden="true" />适应画布</button>
            </div>
            {footerActions}
            </div>
            <dialog ref={dialogRef} className={styles.dialog} aria-labelledby={dialogTitleId} onClose={() => setSelectedId(null)} onCancel={() => setSelectedId(null)} onClick={(event) => { if (event.target === event.currentTarget) setSelectedId(null); }}>
                {selectedNode ? <>
                    <header className={styles.dialogHeader}>
                        <div><span className={styles.eyebrow}>{NODE_DEFAULT_SIZE[selectedNode.type]?.title || "节点"} · 只读快照</span><h2 id={dialogTitleId}>{nodeTitle(selectedNode)}</h2></div>
                        <button type="button" onClick={() => setSelectedId(null)} aria-label="关闭节点详情" autoFocus><X size={20} aria-hidden="true" /></button>
                    </header>
                    <div className={styles.dialogContent} data-readonly-content data-canvas-no-zoom>
                        <NodeBody node={selectedNode} expanded />
                        <section className={styles.detailsSection}><h3>节点信息</h3><dl className={styles.settings}><dt>画布位置</dt><dd>{selectedNode.position.x}, {selectedNode.position.y}</dd><dt>节点尺寸</dt><dd>{selectedNode.width} × {selectedNode.height}</dd></dl></section>
                        {selectedNode.type !== CanvasNodeType.Config && selectedNode.type !== CanvasNodeType.Director ? <SnapshotSettings node={selectedNode} /> : null}
                        <RelatedNodes node={selectedNode} nodesById={scene.nodesById} />
                    </div>
                </> : null}
            </dialog>
        </div>
    );
}

const ReadonlyNode = memo(function ReadonlyNode({ node, onInspect }: { node: CanvasNodeData; onInspect: (id: string) => void }) {
    const Icon = NODE_ICONS[node.type] || Info;
    const isGroup = node.type === CanvasNodeType.Group;
    return (
        <article className={`${styles.node} ${isGroup ? styles.group : ""}`} data-node-id={node.id} data-node-type={node.type} style={{ left: node.position.x, top: node.position.y, width: node.width, height: node.height }} aria-label={nodeTitle(node)}>
            <header className={styles.nodeHeader}>
                <Icon size={14} aria-hidden="true" />
                <span className={styles.nodeTitle} data-readonly-content>{nodeTitle(node)}</span>
                <button type="button" onClick={() => onInspect(node.id)} aria-label={`查看${nodeTitle(node)}的详情`} title="查看节点详情"><Info size={15} aria-hidden="true" /></button>
            </header>
            {!isGroup ? <div className={styles.nodeBody}><NodeBody node={node} /></div> : null}
        </article>
    );
});

function NodeBody({ node, expanded = false }: { node: CanvasNodeData; expanded?: boolean }) {
    const metadata = node.metadata;
    if (node.type === CanvasNodeType.Text) return <div data-readonly-content data-canvas-no-zoom className={styles.text} style={!expanded ? { fontSize: metadata?.fontSize || 14 } : undefined}>{metadata?.content || metadata?.prompt || "暂无文字内容"}</div>;
    if (node.type === CanvasNodeType.Config) return <div className={styles.snapshot} data-readonly-content data-canvas-no-zoom><SnapshotSettings node={node} includeContent /></div>;
    if (node.type === CanvasNodeType.Director) {
        const snapshot = directorSnapshot(metadata?.directorProject);
        return <div className={styles.snapshot} data-readonly-content data-canvas-no-zoom><p className={styles.snapshotLabel}>导演台场景快照 · 不加载可编辑导演台</p>{snapshot && Object.keys(snapshot).length ? <pre className={styles.json}>{JSON.stringify(snapshot, null, 2)}</pre> : <p className={styles.muted}>此快照没有保存导演台场景</p>}<SnapshotSettings node={node} includeContent /></div>;
    }
    if (node.type === CanvasNodeType.Group) return <div className={styles.snapshot}><p className={styles.muted}>{metadata?.groupKind === "video-sequence" ? "视频分镜组" : metadata?.imageGroup ? "图片组" : "节点组"} · 组内节点按原始画布位置展示</p>{metadata?.content ? <p className={styles.prose}>{metadata.content}</p> : null}<SnapshotSettings node={node} /></div>;
    const src = publicMediaUrl(metadata?.content);
    const type = node.type === CanvasNodeType.Audio ? "audio" : node.type === CanvasNodeType.Video || node.type === CanvasNodeType.VideoCompose ? "video" : "image";
    const thumbnail = publicThumbnailUrl(src, 640);
    return <>
        <PublicMedia key={`${type}:${src || ""}`} type={type} src={type === "image" ? thumbnail : src} poster={thumbnail} title={nodeTitle(node)} expanded={expanded} />
        {expanded && node.type === CanvasNodeType.Panorama ? <p className={styles.muted}>全景图以原始等距柱状图展示，保持完整比例。</p> : null}
        {!src && metadata?.prompt ? <p className={styles.emptyPrompt} data-readonly-content data-canvas-no-zoom>{metadata.prompt}</p> : null}
    </>;
}

function PublicMedia({ type, src, poster, title, expanded }: { type: "image" | "video" | "audio"; src?: string; poster?: string; title: string; expanded: boolean }) {
    const [failed, setFailed] = useState(false);
    const [retryThumbnail, setRetryThumbnail] = useState(false);
    const [thumbnailRevision, setThumbnailRevision] = useState(0);
    useEffect(() => {
        if (!retryThumbnail || type !== "image" || !src) return;
        let active = true;
        let timer: number | undefined;
        const checkThumbnail = async (attempt: number) => {
            try {
                const response = await fetch(src, { method: "HEAD", cache: "no-store" });
                if (!active) return;
                if (response.status === 200) {
                    setThumbnailRevision((revision) => revision + 1);
                    setRetryThumbnail(false);
                    setFailed(false);
                    return;
                }
                if (response.status !== 202 || attempt >= 14) {
                    setRetryThumbnail(false);
                    return;
                }
            } catch {
                if (attempt >= 14) {
                    setRetryThumbnail(false);
                    return;
                }
            }
            timer = window.setTimeout(() => void checkThumbnail(attempt + 1), 2000);
        };
        void checkThumbnail(0);
        return () => {
            active = false;
            if (timer !== undefined) window.clearTimeout(timer);
        };
    }, [retryThumbnail, src, type]);
    if (!src || failed) return <div className={styles.mediaEmpty} role="status"><span>{failed ? "媒体暂时无法加载" : "此节点没有公开媒体"}</span>{failed && src ? <a href={src} target="_blank" rel="noreferrer">在新窗口打开</a> : null}</div>;
    const className = `${styles.media} ${expanded ? styles.expandedMedia : ""}`;
    if (type === "image") return <img src={thumbnailRevision ? `${src}&previewRevision=${thumbnailRevision}` : src} alt={title} loading="lazy" draggable={false} className={className} onError={() => { setFailed(true); setRetryThumbnail(true); }} />;
    if (type === "video") return <video src={src} poster={poster} controls playsInline preload="none" aria-label={title} className={className} data-readonly-content data-canvas-no-zoom onError={() => setFailed(true)} />;
    return <div className={styles.audio} data-readonly-content data-canvas-no-zoom><Music2 size={28} aria-hidden="true" /><span>{title}</span><audio src={src} controls preload="metadata" aria-label={title} onError={() => setFailed(true)} /></div>;
}

function SnapshotSettings({ node, includeContent = false }: { node: CanvasNodeData; includeContent?: boolean }) {
    const metadata = node.metadata;
    const settings = SETTINGS.flatMap(([key, label]) => {
        const value = metadata?.[key];
        return value !== undefined && value !== "" && (typeof value === "string" || typeof value === "number" || typeof value === "boolean") ? [{ key, label, value: String(value) }] : [];
    });
    const prompts = PROMPTS.flatMap(([key, label]) => typeof metadata?.[key] === "string" && metadata[key] ? [{ key, label, value: String(metadata[key]) }] : []);
    const camera = metadata?.cameraControl;
    const hasContent = includeContent && Boolean(metadata?.content);
    if (!settings.length && !prompts.length && !camera && !hasContent) return includeContent ? <p className={styles.muted}>此节点没有保存的内容或配置</p> : null;
    return <section className={styles.detailsSection}>
        <h3>内容与配置</h3>
        {hasContent ? <p className={styles.prose}>{metadata?.content}</p> : null}
        {prompts.map((prompt) => <div key={prompt.key}><h4>{prompt.label}</h4><p className={styles.prose}>{prompt.value}</p></div>)}
        {settings.length ? <dl className={styles.settings}>{settings.map((setting) => <div key={setting.key}><dt>{setting.label}</dt><dd>{setting.value}</dd></div>)}</dl> : null}
        {camera ? <div><h4>镜头设置</h4><dl className={styles.settings}><dt>启用</dt><dd>{camera.enabled ? "是" : "否"}</dd><dt>相机</dt><dd>{camera.camera}</dd><dt>镜头</dt><dd>{camera.lens}</dd><dt>焦距</dt><dd>{camera.focalLength}</dd><dt>光圈</dt><dd>{camera.aperture}</dd></dl></div> : null}
    </section>;
}

function RelatedNodes({ node, nodesById }: { node: CanvasNodeData; nodesById: Map<string, CanvasNodeData> }) {
    const metadata = node.metadata;
    const ids = metadata?.composeSourceOrder?.length ? metadata.composeSourceOrder : metadata?.composeSourceIds?.length ? metadata.composeSourceIds : metadata?.sequenceShotIds?.length ? metadata.sequenceShotIds : metadata?.batchChildIds;
    if (!ids?.length) return null;
    return <section className={styles.detailsSection}><h3>{node.type === CanvasNodeType.VideoCompose ? "合成素材顺序" : "关联节点"}</h3><ol className={styles.related}>{ids.map((id) => { const related = nodesById.get(id); return related ? <li key={id}>{nodeTitle(related)}</li> : null; })}</ol></section>;
}
