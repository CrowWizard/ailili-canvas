import type { MouseEvent as ReactMouseEvent } from "react";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import type { CanvasConnection, CanvasNodeData, ConnectionHandle, Position } from "../types";

function ConnectionArrow({ x, y, angle, color }: { x: number; y: number; angle: number; color: string }) {
    return <path d={`M ${x - 7} ${y - 4} L ${x + 7} ${y} L ${x - 7} ${y + 4} z`} fill={color} transform={`rotate(${angle} ${x} ${y})`} />;
}

export function ConnectionPath({
    connection,
    from,
    to,
    active,
    onSelect,
    onContextMenu,
}: {
    connection: CanvasConnection;
    from: CanvasNodeData;
    to: CanvasNodeData;
    active: boolean;
    onSelect: () => void;
    onContextMenu?: (event: ReactMouseEvent<SVGPathElement>) => void;
}) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const startX = from.position.x + from.width;
    const startY = from.position.y + from.height / 2;
    const endX = to.position.x;
    const endY = to.position.y + to.height / 2;
    const dx = Math.abs(endX - startX);
    const curvature = Math.max(dx * 0.5, 50);
    const control1X = startX + curvature;
    const control2X = endX - curvature;
    const pathD = `M ${startX} ${startY} C ${control1X} ${startY}, ${control2X} ${endY}, ${endX} ${endY}`;
    const arrowX = (startX + 3 * control1X + 3 * control2X + endX) / 8;
    const arrowY = (startY + 3 * startY + 3 * endY + endY) / 8;
    const arrowAngle = Math.atan2(endY - startY, endX + control2X - control1X - startX) * (180 / Math.PI);

    return (
        <g>
            <path
                data-connection-id={connection.id}
                d={pathD}
                stroke="transparent"
                strokeWidth="16"
                fill="none"
                style={{ cursor: "pointer", pointerEvents: "stroke" }}
                onClick={(event) => {
                    event.stopPropagation();
                    onSelect();
                }}
                onContextMenu={(event) => {
                    event.preventDefault();
                    event.stopPropagation();
                    onContextMenu?.(event);
                }}
            />
            <path
                d={pathD}
                stroke={active ? theme.node.activeStroke : theme.node.muted}
                strokeWidth={active ? 3 : 2}
                strokeOpacity={active ? 1 : 0.82}
                fill="none"
                strokeDasharray={active ? "8 8" : undefined}
                className={active ? "canvas-active-connection-flow" : undefined}
                style={{ filter: active ? `drop-shadow(0 0 8px ${theme.node.activeStroke}66)` : undefined, pointerEvents: "none" }}
            />
            <ConnectionArrow x={arrowX} y={arrowY} angle={arrowAngle} color={active ? theme.node.activeStroke : theme.node.muted} />
        </g>
    );
}

export function ActiveConnectionPath({ node, handle, mouseWorld, target }: { node?: CanvasNodeData; handle: ConnectionHandle; mouseWorld: Position; target?: CanvasNodeData }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    if (!node) return null;

    const startX = handle.handleType === "source" ? node.position.x + node.width : mouseWorld.x;
    const startY = handle.handleType === "source" ? node.position.y + node.height / 2 : mouseWorld.y;
    const endX = handle.handleType === "source" ? mouseWorld.x : node.position.x;
    const endY = handle.handleType === "source" ? mouseWorld.y : node.position.y + node.height / 2;
    const snappedStartX = handle.handleType === "target" && target ? target.position.x + target.width : startX;
    const snappedStartY = handle.handleType === "target" && target ? target.position.y + target.height / 2 : startY;
    const snappedEndX = handle.handleType === "source" && target ? target.position.x : endX;
    const snappedEndY = handle.handleType === "source" && target ? target.position.y + target.height / 2 : endY;
    const distance = Math.abs(snappedEndX - snappedStartX);
    const control1X = snappedStartX + distance * 0.5;
    const control2X = snappedEndX - distance * 0.5;
    const pathD = `M ${snappedStartX} ${snappedStartY} C ${control1X} ${snappedStartY}, ${control2X} ${snappedEndY}, ${snappedEndX} ${snappedEndY}`;
    const arrowX = (snappedStartX + 3 * control1X + 3 * control2X + snappedEndX) / 8;
    const arrowY = (snappedStartY + 3 * snappedStartY + 3 * snappedEndY + snappedEndY) / 8;
    const arrowAngle = Math.atan2(snappedEndY - snappedStartY, snappedEndX + control2X - control1X - snappedStartX) * (180 / Math.PI);

    return (
        <g>
            <path d={pathD} stroke={theme.node.activeStroke} strokeWidth="2" fill="none" strokeDasharray="8 8" className="canvas-active-connection-flow" />
            <ConnectionArrow x={arrowX} y={arrowY} angle={arrowAngle} color={theme.node.activeStroke} />
        </g>
    );
}
