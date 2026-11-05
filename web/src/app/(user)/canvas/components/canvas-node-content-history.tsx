"use client";

import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import dayjs from "dayjs";

import { getErrorMessage } from "@/lib/error-message";
import { canvasThemes } from "@/lib/canvas-theme";
import { listCanvasFlowVersions } from "@/services/api/canvas-tasks";
import { useThemeStore } from "@/stores/use-theme-store";
import { useUserStore } from "@/stores/use-user-store";
import type { CanvasNodeData } from "../types";
import { useCanvasStore } from "../stores/use-canvas-store";
import { canvasNodeContentChanged } from "../utils/canvas-project-state";

export function CanvasNodeContentHistory({ projectId, nodeId }: { projectId: string; nodeId: string }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const graphVersion = useCanvasStore((state) => state.projects.find((project) => project.id === projectId)?.graphVersion || 0);
    const contentRevision = useCanvasStore((state) => state.projects.find((project) => project.id === projectId)?.flowRevision || 0);
    const query = useQuery({
        queryKey: ["canvas-node-content-history", userId, sessionVersion, projectId, graphVersion, contentRevision],
        queryFn: () => listCanvasFlowVersions(token!, projectId, graphVersion),
        enabled: Boolean(token && userId),
        retry: false,
        gcTime: 0,
        refetchOnWindowFocus: false,
    });
    const records = useMemo(() => {
        const ordered = [...(query.data || [])].sort((a, b) => a.revision - b.revision);
        const result: { revision: number; createdAt: string; title: string; action: string }[] = [];
        let previous: CanvasNodeData | undefined;
        for (const version of ordered) {
            const node = (version.data.nodes as CanvasNodeData[]).find((item) => item.id === nodeId);
            if (canvasNodeContentChanged(previous, node)) {
                result.push({
                    revision: version.revision,
                    createdAt: version.createdAt,
                    title: node?.title || previous?.title || "未命名节点",
                    action: !node ? "删除节点" : previous ? "更新节点内容" : version === ordered[0] ? "首次保存" : "创建节点",
                });
            }
            previous = node;
        }
        return result.reverse();
    }, [nodeId, query.data]);

    return <section aria-label="已保存内容变更" className="space-y-3">
        <div>
            <h3 className="font-medium">已保存内容变更</h3>
            <p className="text-xs opacity-60">来自服务端内容版本，不包含拖动、缩放、运行进度或未保存编辑，也不是完整点击日志。</p>
        </div>
        {!token || !userId ? <p role="alert">请先登录后查看操作记录</p> : query.isPending ? <p role="status">正在读取操作记录…</p> : query.isError ? <p role="alert" style={{ color: theme.status.danger }}>{getErrorMessage(query.error, "读取操作记录失败")}</p> : records.length ? records.map((record) => <article key={record.revision} className="space-y-1 rounded-lg border p-3" style={{ borderColor: theme.node.stroke }}>
            <div className="flex items-center justify-between gap-3"><strong>{record.action}</strong><span className="text-xs opacity-60">版本 {record.revision}</span></div>
            <p className="break-all text-sm">{record.title}</p>
            <time dateTime={record.createdAt} className="text-xs opacity-60">{dayjs(record.createdAt).format("YYYY-MM-DD HH:mm:ss")}</time>
        </article>) : <p className="py-6 text-center opacity-60">暂无已保存的内容变更记录</p>}
    </section>;
}
