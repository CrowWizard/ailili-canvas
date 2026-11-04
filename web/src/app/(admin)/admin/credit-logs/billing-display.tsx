"use client";

import { Space, Tag, Typography } from "antd";
import type { AdminBillingCharge, AdminVideoResult, BillingStatus } from "@/services/api/billing";

export const billingStatusLabels: Record<BillingStatus, string> = { reserved: "已冻结", awaiting_usage: "待核算用量", awaiting_payment: "待补足余额", settled: "已结算", refunded: "已解除冻结（退款）" };
const resultLabels: Record<AdminVideoResult["result"], string> = { not_accepted: "未受理（无上游任务 ID）", processing: "处理中", success: "成功", failed: "失败", unknown: "未知" };
const resultColors: Record<AdminVideoResult["result"], string> = { not_accepted: "default", processing: "processing", success: "success", failed: "error", unknown: "warning" };

export function BillingVideoResults({ bill }: { bill: Pick<AdminBillingCharge, "type" | "videoTasks" | "status"> }) {
    if (!bill.videoTasks.length) return <Typography.Text type="secondary">{bill.type === "video" ? "无关联视频任务，结果未知" : "非视频账单，无关联视频任务"}</Typography.Text>;
    return <Space direction="vertical" size={4}>{bill.videoTasks.map((task) => <Space direction="vertical" size={0} key={task.id}>
        <Space wrap><Tag color={resultColors[task.result]}>{resultLabels[task.result]}</Tag>{task.result === "processing" ? <Typography.Text>{task.progress}%</Typography.Text> : null}{task.hasVideo ? <Typography.Text>已有视频结果</Typography.Text> : null}</Space>
        <Typography.Text type="secondary" copyable>{task.id}</Typography.Text>
        <Typography.Text type="secondary">任务：{task.status || "未知"} · 供应商：{task.providerStatus || "未记录"}</Typography.Text>
        {task.result === "success" && bill.status !== "settled" && bill.status !== "refunded" ? <Typography.Text type="warning">生成成功，账单待结算</Typography.Text> : null}
    </Space>)}</Space>;
}
