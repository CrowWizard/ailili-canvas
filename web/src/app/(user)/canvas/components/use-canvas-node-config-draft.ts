import { useCallback, useEffect, useRef, useState } from "react";
import { getErrorMessage } from "@/lib/error-message";
import type { CanvasNodeData, CanvasNodeMetadata } from "../types";

export function useCanvasNodeConfigDraft(node: CanvasNodeData, save: (nodeId: string, patch: Partial<CanvasNodeMetadata>) => Promise<void>) {
    const [draft, setDraft] = useState<Partial<CanvasNodeMetadata>>({});
    const [error, setError] = useState("");
    const draftRef = useRef(draft);
    const pendingRef = useRef<Promise<void>>(Promise.resolve());
    const nodeIdRef = useRef(node.id);

    useEffect(() => {
        nodeIdRef.current = node.id;
        draftRef.current = {};
        pendingRef.current = Promise.resolve();
        setDraft({});
        setError("");
    }, [node.id]);

    const updateConfig = useCallback((id: string, patch: Partial<CanvasNodeMetadata>) => {
        const next = { ...draftRef.current, ...patch };
        draftRef.current = next;
        setDraft(next);
        setError("");
        const request = save(id, next);
        pendingRef.current = request;
        void request.then(() => {
            if (pendingRef.current !== request || nodeIdRef.current !== id) return;
            draftRef.current = {};
            setDraft({});
            setError("");
        }, (cause) => {
            if (pendingRef.current === request && nodeIdRef.current === id) setError(getErrorMessage(cause, "配置保存失败，输入已保留"));
        });
        return request;
    }, [save]);

    const flush = useCallback(async () => {
        try {
            if (Object.keys(draftRef.current).length) await updateConfig(node.id, draftRef.current);
            else await pendingRef.current;
            return true;
        } catch {
            return false;
        }
    }, [node.id, updateConfig]);

    return { node: Object.keys(draft).length ? { ...node, metadata: { ...node.metadata, ...draft } } : node, updateConfig, flush, error };
}
