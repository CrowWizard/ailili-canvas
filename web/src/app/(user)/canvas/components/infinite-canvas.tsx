"use client";

import React, { useEffect, useRef, useState } from "react";

import { canvasThemes, type CanvasBackgroundMode } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import type { ViewportTransform } from "../types";

type InfiniteCanvasProps = {
    containerRef: React.RefObject<HTMLDivElement | null>;
    viewport: ViewportTransform;
    tool: "select" | "pan";
    backgroundMode?: CanvasBackgroundMode;
    onViewportChange: (viewport: ViewportTransform) => void;
    onCanvasMouseDown?: (event: React.PointerEvent<HTMLDivElement>) => void;
    onCanvasDeselect?: () => void;
    onCanvasDoubleClick?: (event: React.MouseEvent<HTMLDivElement>) => void;
    onContextMenu?: (event: React.MouseEvent) => void;
    onDrop?: (event: React.DragEvent<HTMLDivElement>) => void;
    children: React.ReactNode;
};

export function InfiniteCanvas({ containerRef, viewport, tool, backgroundMode = "dots", onViewportChange, onCanvasMouseDown, onCanvasDeselect, onCanvasDoubleClick, onContextMenu, onDrop, children }: InfiniteCanvasProps) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const panState = useRef({
        isPanning: false,
        startX: 0,
        startY: 0,
        initialX: 0,
        initialY: 0,
        hasMoved: false,
        startedOnBackground: false,
    });
    const scaleRef = useRef(viewport.k);
    const viewportRef = useRef(viewport);
    const onViewportChangeRef = useRef(onViewportChange);
    const frameRef = useRef<number | null>(null);
    const nextViewportRef = useRef<ViewportTransform | null>(null);
    const [isSpacePressed, setIsSpacePressed] = useState(false);
    const [isPanning, setIsPanning] = useState(false);
    viewportRef.current = viewport;
    onViewportChangeRef.current = onViewportChange;

    useEffect(() => {
        scaleRef.current = viewport.k;
    }, [viewport.k]);

    useEffect(
        () => () => {
            if (frameRef.current) cancelAnimationFrame(frameRef.current);
        },
        [],
    );

    useEffect(() => {
        const handleKeyDown = (event: KeyboardEvent) => {
            if (event.code !== "Space") return;
            const target = event.target instanceof Element ? event.target : null;
            if (event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement || event.target instanceof HTMLSelectElement || target?.closest("[contenteditable='true']")) return;
            event.preventDefault();
            setIsSpacePressed(true);
        };

        const handleKeyUp = (event: KeyboardEvent) => {
            if (event.code === "Space") {
                const target = event.target instanceof Element ? event.target : null;
                if (!(event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement || event.target instanceof HTMLSelectElement || target?.closest("[contenteditable='true']"))) event.preventDefault();
                setIsSpacePressed(false);
            }
        };

        const handleBlur = () => {
            setIsSpacePressed(false);
            panState.current.isPanning = false;
            setIsPanning(false);
            document.body.style.cursor = "";
        };

        window.addEventListener("keydown", handleKeyDown);
        window.addEventListener("keyup", handleKeyUp);
        window.addEventListener("blur", handleBlur);
        return () => {
            window.removeEventListener("keydown", handleKeyDown);
            window.removeEventListener("keyup", handleKeyUp);
            window.removeEventListener("blur", handleBlur);
        };
    }, []);

    useEffect(() => {
        const container = containerRef.current;
        if (!container) return;
        const handleWheel = (event: WheelEvent) => {
            const target = event.target instanceof Element ? event.target : null;
            if (target?.closest(".ant-modal,.ant-popover,.ant-dropdown,.ant-select-dropdown,.ant-picker-dropdown")) return;
            const pinchZoom = event.ctrlKey || event.metaKey;
            if (!pinchZoom && target?.closest("[data-canvas-no-zoom]")) return;
            event.preventDefault();
            const current = viewportRef.current;
            if (pinchZoom) {
                const factor = Math.pow(1.1, -event.deltaY / 100);
                const newScale = Math.min(Math.max(current.k * factor, 0.05), 5);
                const rect = container.getBoundingClientRect();
                const mouseX = event.clientX - rect.left;
                const mouseY = event.clientY - rect.top;
                onViewportChangeRef.current({
                    x: mouseX - ((mouseX - current.x) / current.k) * newScale,
                    y: mouseY - ((mouseY - current.y) / current.k) * newScale,
                    k: newScale,
                });
                return;
            }
            onViewportChangeRef.current({
                x: current.x - event.deltaX,
                y: current.y - event.deltaY,
                k: current.k,
            });
        };
        container.addEventListener("wheel", handleWheel, { passive: false, capture: true });
        return () => container.removeEventListener("wheel", handleWheel, { capture: true });
    }, [containerRef]);

    const handlePanPointerDownCapture = (event: React.PointerEvent<HTMLDivElement>) => {
        const target = event.target instanceof Element ? event.target : null;
        if (target?.closest("[data-connection-create-menu],.ant-modal,.ant-popover,.ant-dropdown,.ant-select-dropdown,.ant-picker-dropdown,.canvas-image-settings-popover")) return;
        if (target?.closest("input,textarea,select,button,a,[contenteditable='true'],.ant-btn,.ant-select,.ant-picker,.ant-slider,.ant-input")) return;
        const isBackgroundClick = !target?.closest("[data-node-id],[data-connection-id]");
        const temporaryTool = isSpacePressed;
        const activeTool = temporaryTool ? (tool === "select" ? "pan" : "select") : tool;
        const shouldPan = event.button === 1 || (event.button === 0 && activeTool === "pan");
        if (!shouldPan) return;
        event.preventDefault();
        event.stopPropagation();
        event.currentTarget.setPointerCapture(event.pointerId);
        panState.current = {
            isPanning: true,
            startX: event.clientX,
            startY: event.clientY,
            initialX: viewport.x,
            initialY: viewport.y,
            hasMoved: false,
            startedOnBackground: isBackgroundClick,
        };
        setIsPanning(true);
        document.body.style.cursor = "grabbing";
    };

    const handlePointerDown = (event: React.PointerEvent<HTMLDivElement>) => {
        const target = event.target instanceof Element ? event.target : null;
        if (target?.closest("[data-canvas-no-zoom],[data-connection-create-menu],.ant-modal,.ant-popover,.ant-dropdown,.ant-select-dropdown,.ant-picker-dropdown,.canvas-image-settings-popover")) return;
        const isBackgroundClick = !target?.closest("[data-node-id],[data-connection-id]");
        if (event.button === 0 && isBackgroundClick && document.activeElement instanceof HTMLElement && (document.activeElement.isContentEditable || document.activeElement instanceof HTMLMediaElement)) document.activeElement.blur();
        const temporaryTool = isSpacePressed;
        const activeTool = temporaryTool ? (tool === "select" ? "pan" : "select") : tool;
        if (event.button === 1 || (event.button === 0 && activeTool === "pan")) return;
        if (event.button === 0 && isBackgroundClick) {
            event.preventDefault();
            event.currentTarget.setPointerCapture(event.pointerId);
            onCanvasMouseDown?.(event);
        }
    };

    const handleDoubleClick = (event: React.MouseEvent<HTMLDivElement>) => {
        const target = event.target instanceof Element ? event.target : null;
        if (target?.closest("[data-canvas-no-zoom],[data-node-id],[data-connection-id],[data-connection-create-menu]")) return;
        onCanvasDoubleClick?.(event);
    };

    useEffect(() => {
        const handlePointerMove = (event: PointerEvent) => {
            if (!panState.current.isPanning) return;
            if (event.buttons === 0) {
                panState.current.isPanning = false;
                setIsPanning(false);
                document.body.style.cursor = "";
                return;
            }
            const dx = event.clientX - panState.current.startX;
            const dy = event.clientY - panState.current.startY;
            if (Math.abs(dx) > 3 || Math.abs(dy) > 3) {
                panState.current.hasMoved = true;
            }

            nextViewportRef.current = {
                x: panState.current.initialX + dx,
                y: panState.current.initialY + dy,
                k: scaleRef.current,
            };
            if (frameRef.current) return;
            frameRef.current = requestAnimationFrame(() => {
                frameRef.current = null;
                if (nextViewportRef.current) onViewportChange(nextViewportRef.current);
            });
        };

        const handlePointerUp = () => {
            if (!panState.current.isPanning) return;

            if (!panState.current.hasMoved && panState.current.startedOnBackground) {
                onCanvasDeselect?.();
            }
            panState.current.isPanning = false;
            setIsPanning(false);
            document.body.style.cursor = "";
        };

        window.addEventListener("pointermove", handlePointerMove);
        window.addEventListener("pointerup", handlePointerUp);
        window.addEventListener("pointercancel", handlePointerUp);
        return () => {
            window.removeEventListener("pointermove", handlePointerMove);
            window.removeEventListener("pointerup", handlePointerUp);
            window.removeEventListener("pointercancel", handlePointerUp);
            document.body.style.cursor = "";
        };
    }, [onCanvasDeselect, onViewportChange]);

    useEffect(() => {
        const container = containerRef.current;
        if (!container) return;
        const preventPageScroll = (event: WheelEvent) => {
            const target = event.target instanceof Element ? event.target : null;
            if (target?.closest("[data-canvas-no-zoom],.ant-modal,.ant-popover,.ant-dropdown,.ant-select-dropdown,.ant-picker-dropdown") && !event.ctrlKey && !event.metaKey) return;
            event.preventDefault();
        };
        container.addEventListener("wheel", preventPageScroll, { passive: false });
        return () => container.removeEventListener("wheel", preventPageScroll);
    }, [containerRef]);

    const temporaryTool = isSpacePressed;
    const activeTool = temporaryTool ? (tool === "select" ? "pan" : "select") : tool;
    const cursor = isPanning ? "grabbing" : activeTool === "pan" ? "grab" : undefined;

    return (
        <div
            ref={containerRef}
            className="relative h-full w-full select-none overflow-hidden"
            style={{ background: theme.canvas.background, cursor }}
            onPointerDownCapture={handlePanPointerDownCapture}
            onPointerDown={handlePointerDown}
            onDoubleClick={handleDoubleClick}
            onContextMenu={onContextMenu}
            onDragOver={(event) => event.preventDefault()}
            onDrop={onDrop}
        >
            <CanvasGrid viewport={viewport} mode={backgroundMode} containerRef={containerRef} />
            <div
                className="absolute origin-top-left"
                style={{ transform: `translate(${viewport.x}px, ${viewport.y}px) scale(${viewport.k})`, "--canvas-inverse-scale": 1 / viewport.k } as React.CSSProperties}
            >
                {children}
            </div>
        </div>
    );
}

function CanvasGrid({ viewport, mode, containerRef }: { viewport: ViewportTransform; mode: CanvasBackgroundMode; containerRef: React.RefObject<HTMLDivElement | null> }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const highlightRef = useRef<HTMLDivElement | null>(null);
    const pointerRef = useRef({ clientX: 0, clientY: 0, active: false });

    useEffect(() => {
        const container = containerRef.current;
        const highlight = highlightRef.current;
        if (mode !== "dots" || !container || !highlight) return;

        let frame: number | null = null;
        const updateHighlight = () => {
            frame = null;
            const pointer = pointerRef.current;
            if (!pointer.active) return;
            const rect = container.getBoundingClientRect();
            const x = pointer.clientX - rect.left;
            const y = pointer.clientY - rect.top;
            highlight.style.setProperty("--dot-pointer-x", `${x}px`);
            highlight.style.setProperty("--dot-pointer-y", `${y}px`);
            highlight.style.opacity = x >= 0 && y >= 0 && x < rect.width && y < rect.height ? "1" : "0";
        };
        const scheduleHighlight = () => {
            if (!pointerRef.current.active || frame !== null) return;
            frame = requestAnimationFrame(updateHighlight);
        };
        const clearHighlight = () => {
            pointerRef.current.active = false;
            if (frame !== null) cancelAnimationFrame(frame);
            frame = null;
            highlight.style.opacity = "0";
        };
        const handlePointer = (event: PointerEvent) => {
            if (event.pointerType !== "mouse") {
                clearHighlight();
                return;
            }
            const pointer = pointerRef.current;
            pointer.clientX = event.clientX;
            pointer.clientY = event.clientY;
            pointer.active = true;
            scheduleHighlight();
        };
        const observer = new ResizeObserver(scheduleHighlight);
        observer.observe(container);
        container.addEventListener("pointermove", handlePointer, { capture: true, passive: true });
        container.addEventListener("pointerenter", handlePointer, { passive: true });
        container.addEventListener("pointerleave", clearHighlight);
        container.addEventListener("pointercancel", clearHighlight);
        window.addEventListener("blur", clearHighlight);
        window.addEventListener("resize", scheduleHighlight, { passive: true });
        window.addEventListener("scroll", scheduleHighlight, { capture: true, passive: true });
        return () => {
            clearHighlight();
            observer.disconnect();
            container.removeEventListener("pointermove", handlePointer, true);
            container.removeEventListener("pointerenter", handlePointer);
            container.removeEventListener("pointerleave", clearHighlight);
            container.removeEventListener("pointercancel", clearHighlight);
            window.removeEventListener("blur", clearHighlight);
            window.removeEventListener("resize", scheduleHighlight);
            window.removeEventListener("scroll", scheduleHighlight, true);
        };
    }, [containerRef, mode]);

    if (mode === "blank") return null;

    const gridSize = mode === "dots" ? Math.max(8, 16 * viewport.k) : 48 * viewport.k;
    const x = viewport.x % gridSize;
    const y = viewport.y % gridSize;
    const dotSize = 0.65;
    const backgroundImage =
        mode === "dots" ? `radial-gradient(circle, ${theme.canvas.dot} ${dotSize}px, transparent ${dotSize + 0.2}px)` : `linear-gradient(${theme.canvas.line} 1px, transparent 1px), linear-gradient(90deg, ${theme.canvas.line} 1px, transparent 1px)`;
    const gridStyle = {
        backgroundSize: `${gridSize}px ${gridSize}px`,
        backgroundPosition: `${x}px ${y}px`,
    };
    const highlightMask = "radial-gradient(circle 180px at var(--dot-pointer-x, -1000px) var(--dot-pointer-y, -1000px), #000 0%, rgba(0,0,0,.65) 30%, rgba(0,0,0,.2) 65%, transparent 100%)";

    return (
        <>
            <div className="pointer-events-none absolute inset-0 opacity-40" style={{ ...gridStyle, backgroundImage }} />
            {mode === "dots" && (
                <div
                    ref={highlightRef}
                    className="pointer-events-none absolute inset-0"
                    style={{
                        ...gridStyle,
                        opacity: 0,
                        backgroundImage: `radial-gradient(circle, ${theme.canvas.dotHighlight} ${dotSize}px, transparent ${dotSize + 0.2}px)`,
                        maskImage: highlightMask,
                        WebkitMaskImage: highlightMask,
                    }}
                />
            )}
        </>
    );
}
