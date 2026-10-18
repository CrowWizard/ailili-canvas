"use client";

import { Maximize2 } from "lucide-react";
import { ControlledImage } from "@/components/controlled-media";
import { CanvasNodeType } from "../types";
import type { CanvasProject } from "../stores/use-canvas-store";

export function CanvasProjectPreview({ project }: { project: Pick<CanvasProject, "nodes"> }) {
    const image = project.nodes.find((node) => node.type === CanvasNodeType.Image && node.metadata?.content);
    const text = project.nodes.find((node) => node.type === CanvasNodeType.Text && node.metadata?.content)?.metadata?.content;
    return image ? <ControlledImage src={image.metadata?.content} storageKey={image.metadata?.storageKey} alt="" loading="lazy" className="h-full w-full object-cover" />
        : text ? <span className="line-clamp-4 px-4 text-left text-xs leading-5 text-muted-foreground">{text}</span>
        : <Maximize2 className="size-7 text-muted-foreground" aria-hidden />;
}
