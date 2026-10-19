"use client";

import { useMemo } from "react";
import { Clapperboard, Globe2, Group, ImageIcon, Layers3, Maximize2, Music2, Settings2, Type, Video } from "lucide-react";
import { ControlledImage } from "@/components/controlled-media";
import { NODE_DEFAULT_SIZE } from "../constants";
import { CanvasNodeType } from "../types";
import type { CanvasProject } from "../stores/use-canvas-store";
import { getNodeBounds } from "../utils/canvas-group";
import { isCanvasImageNodeType } from "../utils/canvas-panorama";
import styles from "../canvas-library.module.css";

const nodeIcons = {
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

export function CanvasProjectPreview({ project }: { project: Pick<CanvasProject, "nodes" | "connections" | "cover"> }) {
    const cover = project.cover;
    const image = cover?.mode === "canvas" ? undefined : project.nodes.find((node) => (!cover || node.id === cover.nodeId) && isCanvasImageNodeType(node.type) && (node.metadata?.content || node.metadata?.storageKey));
    return image ? <ControlledImage src={image.metadata?.content} storageKey={image.metadata?.storageKey} thumbnail={640} alt="" loading="lazy" draggable={false} className={styles.coverImage} /> : <CanvasGraphPreview project={project} />;
}

function CanvasGraphPreview({ project }: { project: Pick<CanvasProject, "nodes" | "connections"> }) {
    const scene = useMemo(() => {
        if (!project.nodes.length) return null;
        const bounds = getNodeBounds(project.nodes);
        const contentWidth = bounds.right - bounds.left;
        const contentHeight = bounds.bottom - bounds.top;
        const padding = Math.max(40, Math.max(contentWidth, contentHeight) * 0.08);
        const width = Math.max(contentWidth + padding * 2, (contentHeight + padding * 2) * 1.6);
        const height = width / 1.6;
        const left = (bounds.left + bounds.right - width) / 2;
        const top = (bounds.top + bounds.bottom - height) / 2;
        const nodesById = new Map(project.nodes.map((node) => [node.id, node]));
        const connections = project.connections.flatMap((connection) => {
            const from = nodesById.get(connection.fromNodeId);
            const to = nodesById.get(connection.toNodeId);
            if (!from || !to) return [];
            const startX = from.position.x + from.width;
            const startY = from.position.y + from.height / 2;
            const endX = to.position.x;
            const endY = to.position.y + to.height / 2;
            const bend = Math.max(60, Math.abs(endX - startX) / 2);
            return [{ id: connection.id, path: `M ${startX} ${startY} C ${startX + bend} ${startY}, ${endX - bend} ${endY}, ${endX} ${endY}` }];
        });
        return { left, top, width, height, connections };
    }, [project.nodes, project.connections]);

    if (!scene) return <Maximize2 className="size-7 text-muted-foreground" aria-hidden />;

    return (
        <span className={styles.preview} aria-hidden="true">
            <span className={styles.scene} style={{ fontSize: `${Math.min(3.6, 1600 / scene.width)}cqw` }}>
                <svg className={styles.connections} viewBox={`${scene.left} ${scene.top} ${scene.width} ${scene.height}`} fill="none">
                    {scene.connections.map((connection) => <path key={connection.id} d={connection.path} stroke="currentColor" strokeWidth="1" vectorEffect="non-scaling-stroke" />)}
                </svg>
                {project.nodes.map((node) => {
                    const Icon = nodeIcons[node.type];
                    const image = isCanvasImageNodeType(node.type) && (node.metadata?.content || node.metadata?.storageKey);
                    const text = node.type === CanvasNodeType.Text ? node.metadata?.content || node.metadata?.prompt
                        : node.metadata?.composerContent || node.metadata?.prompt || node.metadata?.sequencePrompt || node.metadata?.model;
                    return <span key={node.id} className={styles.node} data-type={node.type} style={{ left: `${(node.position.x - scene.left) / scene.width * 100}%`, top: `${(node.position.y - scene.top) / scene.height * 100}%`, width: `${node.width / scene.width * 100}%`, height: `${node.height / scene.height * 100}%` }}>
                        <span className={styles.nodeTitle}><Icon /><span>{node.title || NODE_DEFAULT_SIZE[node.type].title}</span></span>
                        {image ? <ControlledImage src={node.metadata?.content} storageKey={node.metadata?.storageKey} thumbnail={160} alt="" loading="lazy" draggable={false} className={styles.nodeImage} />
                            : text ? <span className={styles.nodeContent}>{text.slice(0, 240)}</span>
                                : node.type !== CanvasNodeType.Group ? <span className={styles.nodeEmpty}><Icon /></span> : null}
                    </span>;
                })}
            </span>
        </span>
    );
}
