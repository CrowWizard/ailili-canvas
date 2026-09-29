import { nanoid } from "nanoid";

import { NODE_DEFAULT_SIZE } from "../constants";
import { CanvasNodeType, type CanvasConnection, type CanvasNodeData } from "../types";

export function migrateLegacyVideoSequences(nodes: CanvasNodeData[], connections: CanvasConnection[]) {
    const migratedNodes = [...nodes];
    const migratedConnections = [...connections];

    for (const group of migratedNodes) {
        if (group.type !== CanvasNodeType.Group || group.metadata?.groupKind !== "video-sequence") continue;
        const oldOutputId = group.metadata.sequenceOutputId;
        const oldOutput = oldOutputId ? migratedNodes.find((node) => node.id === oldOutputId) : undefined;
        if (!oldOutput) continue;

        const isLegacyComposer = oldOutput.type === CanvasNodeType.VideoCompose && !oldOutput.metadata?.composeOutputNodeId;
        const isLegacyVideoOutput = oldOutput.type === CanvasNodeType.Video && Boolean(oldOutput.metadata?.composeSourceIds?.length);
        if (!isLegacyComposer && !isLegacyVideoOutput) continue;

        const shotIds = group.metadata.sequenceShotIds || oldOutput.metadata?.composeSourceOrder || oldOutput.metadata?.composeSourceIds || [];
        const composeId = isLegacyComposer ? oldOutput.id : nanoid();
        const outputId = isLegacyComposer ? nanoid() : oldOutput.id;
        const outputSpec = NODE_DEFAULT_SIZE[CanvasNodeType.Video];
        const outputNode: CanvasNodeData = isLegacyComposer
            ? {
                  id: outputId,
                  type: CanvasNodeType.Video,
                  title: "Grok分镜成片",
                  position: { x: oldOutput.position.x + oldOutput.width + 96, y: oldOutput.position.y },
                  width: oldOutput.width || outputSpec.width,
                  height: oldOutput.height || outputSpec.height,
                  metadata: {
                      content: oldOutput.metadata?.content,
                      thumbnailUrl: oldOutput.metadata?.thumbnailUrl,
                      storageKey: oldOutput.metadata?.storageKey,
                      bytes: oldOutput.metadata?.bytes,
                      mimeType: oldOutput.metadata?.mimeType,
                      durationMs: oldOutput.metadata?.durationMs,
                      status: oldOutput.metadata?.status || "idle",
                      errorDetails: oldOutput.metadata?.errorDetails,
                      progress: oldOutput.metadata?.progress,
                      sequenceGroupId: group.id,
                      sequenceStatus: oldOutput.metadata?.sequenceStatus,
                      sequenceOutput: true,
                  },
              }
            : {
                  ...oldOutput,
                  type: CanvasNodeType.Video,
                  title: oldOutput.title || "Grok分镜成片",
                  metadata: {
                      ...oldOutput.metadata,
                      composeSourceIds: undefined,
                      composeSourceOrder: undefined,
                      composeOutputNodeId: undefined,
                      sequenceGroupId: group.id,
                      sequenceStatus: oldOutput.metadata?.status === "success" ? "success" : group.metadata.sequenceStatus,
                      sequenceOutput: true,
                  },
              };
        const composeBase = oldOutput.metadata;
        const composeNode: CanvasNodeData = {
            id: composeId,
            type: CanvasNodeType.VideoCompose,
            title: "Grok分镜合成",
            position: isLegacyComposer ? oldOutput.position : { x: outputNode.position.x - outputSpec.width - 96, y: outputNode.position.y },
            width: isLegacyComposer ? oldOutput.width : outputSpec.width,
            height: isLegacyComposer ? oldOutput.height : outputSpec.height,
            metadata: {
                status: composeBase?.status || "loading",
                errorDetails: composeBase?.errorDetails,
                progress: composeBase?.progress,
                startedAt: composeBase?.startedAt,
                sequenceGroupId: group.id,
                sequenceStatus: composeBase?.sequenceStatus || group.metadata.sequenceStatus,
                composeSourceIds: [...shotIds],
                composeSourceOrder: [...(composeBase?.composeSourceOrder || shotIds)],
                composeOutputNodeId: outputId,
            },
        };

        const shotIdSet = new Set(shotIds);
        const rewired = migratedConnections.flatMap((connection) => {
            if (connection.toNodeId === oldOutput.id && shotIdSet.has(connection.fromNodeId)) {
                if (connection.toNodeId === composeId) return [connection];
                return [{ ...connection, toNodeId: composeId }];
            }
            if (isLegacyComposer && connection.fromNodeId === oldOutput.id && connection.toNodeId !== outputId) {
                return [{ ...connection, fromNodeId: outputId }];
            }
            if (connection.fromNodeId === outputId && shotIdSet.has(connection.toNodeId)) return [];
            return [connection];
        });
        if (!rewired.some((connection) => connection.fromNodeId === composeId && connection.toNodeId === outputId)) {
            rewired.push({ id: nanoid(), fromNodeId: composeId, toNodeId: outputId });
        }
        migratedConnections.splice(0, migratedConnections.length, ...rewired);

        if (isLegacyComposer) migratedNodes.push(outputNode);
        else migratedNodes.push(composeNode);
        const groupIndex = migratedNodes.findIndex((node) => node.id === group.id);
        migratedNodes[groupIndex] = {
            ...group,
            metadata: { ...group.metadata, sequenceOutputId: outputId, sequenceComposeId: composeId },
        };
        if (isLegacyComposer) {
            const composeIndex = migratedNodes.findIndex((node) => node.id === composeId);
            migratedNodes[composeIndex] = composeNode;
        }
    }

    return { nodes: migratedNodes, connections: migratedConnections };
}
