"use client";

import { Space, Tag, Typography } from "antd";
import type { AdminAIResult, AdminBillingCharge, BillingStatus } from "@/services/api/billing";

export const billingStatusLabels: Record<BillingStatus, string> = { reserved: "已冻结", awaiting_usage: "待核算用量", awaiting_payment: "待补足余额", settled: "已结算", refunded: "已解除冻结（退款）" };
const resultLabels: Record<AdminAIResult["result"], string> = { not_accepted: "未受理", processing: "处理中", success: "成功", failed: "失败", unknown: "结果未知" };
const resultColors: Record<AdminAIResult["result"], string> = { not_accepted: "default", processing: "processing", success: "success", failed: "error", unknown: "warning" };

export function BillingAIResults({ bill }: { bill: Pick<AdminBillingCharge, "aiResults" | "status"> }) {
    if (!bill.aiResults.length) return <Typography.Text type="secondary">无关联 AI 请求结果</Typography.Text>;
    return <Space direction="vertical" size={4}>{bill.aiResults.map((item) => {
        const detail = item.error || item.response || (item.result === "success" ? "请求已成功完成" : "暂无可用结果");
        return <Space direction="vertical" size={0} key={`${item.kind}-${item.id}`}>
            <Space wrap><Tag color={resultColors[item.result]}>{resultLabels[item.result]}</Tag>{item.kind === "request" ? <Typography.Text>{item.model || "未记录模型"} · {item.endpoint || "AI 请求"}{item.status ? ` · HTTP ${item.status}` : ""}</Typography.Text> : <Typography.Text>{item.model || "视频任务"} · {item.progress !== undefined ? `${item.progress}%` : item.providerStatus || "任务结果"}</Typography.Text>}{item.hasVideo ? <Typography.Text>已有视频结果</Typography.Text> : null}</Space>
            <Typography.Text type="secondary" copyable>{item.id}</Typography.Text>
            <Typography.Text type="secondary" className="block max-w-[360px] truncate" title={detail}>{detail}</Typography.Text>
            {item.result === "success" && bill.status !== "settled" && bill.status !== "refunded" ? <Typography.Text type="warning">AI 请求成功，账单待结算</Typography.Text> : null}
        </Space>;
    })}</Space>;
}
