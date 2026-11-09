"use client";

import { App, Empty, Pagination, Spin, Table, Tag, Typography } from "antd";
import { useEffect, useState } from "react";

import { getErrorMessage } from "@/lib/error-message";
import { fetchUserCreditLogs, type UserCreditLog } from "@/services/api/promotion";
import { useUserStore } from "@/stores/use-user-store";

const pageSize = 10;
const typeLabels: Record<string, string> = {
    showcase_purchase: "作品克隆支出", showcase_income: "作品克隆收入",
    admin_adjust: "后台调整", ai_consume: "旧版模型消费", ai_settle: "结算", ai_refund: "失败解除冻结", ai_freeze: "预冻结",
    ai_unfreeze: "解除冻结", registration_reward: "注册奖励", phone_verification_reward: "手机验证奖励",
    invite_reward: "邀请奖励", check_in: "每日签到", transfer_out: "转出积分", transfer_in: "收到转入",
    recharge: "充值卡兑换", commission: "代理佣金",
};

export function UserCreditHistory() {
    const { message } = App.useApp();
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id || "");
    const [items, setItems] = useState<UserCreditLog[]>([]);
    const [total, setTotal] = useState(0);
    const [page, setPage] = useState(1);
    const [loading, setLoading] = useState(false);

    useEffect(() => {
        if (!token || !userId) return;
        let current = true;
        setLoading(true);
        fetchUserCreditLogs({ page, pageSize }).then((result) => {
            if (!current) return;
            setItems(result.items || []);
            setTotal(result.total);
        }).catch((error) => {
            if (current) message.error(getErrorMessage(error, "读取算力点明细失败"));
        }).finally(() => { if (current) setLoading(false); });
        return () => { current = false; };
    }, [message, page, token, userId]);

    const columns = [
        { title: "类型", dataIndex: "type", width: 120, render: (type: string) => <Tag>{typeLabels[type] || type}</Tag> },
        { title: "余额变动 / 花费", dataIndex: "amount", width: 140, render: (amount: number, item: UserCreditLog) => <Typography.Text type={item.type === "ai_settle" || amount < 0 ? "danger" : amount > 0 ? "success" : "secondary"}>{item.type === "ai_settle" ? `花费 ${amount}` : `${amount > 0 ? "+" : ""}${amount}`} 点</Typography.Text> },
        { title: "冻结变化", dataIndex: "frozenChange", width: 120, render: (value: number) => { const amount = value || 0; return <Typography.Text type={amount > 0 ? "warning" : "secondary"}>{amount > 0 ? "+" : ""}{amount} 点</Typography.Text>; } },
        { title: "总余额", dataIndex: "balance", width: 100, render: (value: number) => `${value.toLocaleString()} 点` },
        { title: "冻结余额", dataIndex: "frozenBalance", width: 100, render: (value: number) => `${value.toLocaleString()} 点` },
        { title: "说明", dataIndex: "remark", render: (value: string) => <Typography.Text type="secondary">{value || "—"}</Typography.Text> },
        { title: "时间", dataIndex: "createdAt", width: 170, render: (value: string) => value ? new Date(value).toLocaleString("zh-CN", { hour12: false }) : "—" },
    ];

    return <div className="h-full overflow-auto p-4 sm:p-6">
        <h2 className="mb-1 text-base font-semibold">算力点明细</h2>
        <p className="mb-4 text-xs text-muted-foreground">记录总余额与冻结余额的变化。</p>
        <Spin spinning={loading}>
            <Table<UserCreditLog> rowKey="id" size="small" columns={columns} dataSource={items} pagination={false} scroll={{ x: 850 }} locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无算力点记录" /> }} />
        </Spin>
        {total > pageSize ? <Pagination className="mt-4 text-right" current={page} pageSize={pageSize} total={total} showSizeChanger={false} onChange={setPage} /> : null}
    </div>;
}
