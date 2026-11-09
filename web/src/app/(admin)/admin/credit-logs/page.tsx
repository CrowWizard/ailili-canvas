"use client";

import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import { ProTable, type ProColumns } from "@ant-design/pro-components";
import { Button, Card, Col, Form, Input, Row, Select, Space, Tabs, Tag, Typography } from "antd";
import dayjs from "dayjs";
import { useEffect, useState } from "react";

import type { AdminCreditLog } from "@/services/api/admin";
import { useAdminCreditLogs } from "./use-admin-credit-logs";
import { BillingReconciliation } from "./billing-reconciliation";
import { BillingAIResults, billingStatusLabels } from "./billing-display";


const creditLogTypeLabels: Record<string, string> = {
    showcase_purchase: "作品克隆支出",
    showcase_income: "作品克隆收入",
    admin_adjust: "后台调整",
    ai_consume: "模型消费（旧流水）",
    ai_settle: "结算",
    ai_refund: "失败解除冻结",
    ai_freeze: "模型预冻结",
    ai_unfreeze: "解除冻结",
    manual_unfreeze: "手动解除",
	registration_reward: "注册奖励",
	phone_verification_reward: "手机验证奖励",
	check_in: "每日签到",
    transfer_out: "转出积分",
    transfer_in: "收到转入",
    recharge: "充值卡兑换",
    commission: "代理佣金",
};

export default function AdminCreditLogsPage() {
    const { logs, keyword, type, changeType, page, pageSize, total, isLoading, searchLogs, changePage, changePageSize, resetFilters, refreshLogs } = useAdminCreditLogs();
    const [keywordText, setKeywordText] = useState(keyword);
    const [activeTab, setActiveTab] = useState("logs");
    const [billingId, setBillingId] = useState("");

    useEffect(() => setKeywordText(keyword), [keyword]);


    const columns: ProColumns<AdminCreditLog>[] = [
        {
            title: "用户",
            dataIndex: "userId",
            width: 200,
            render: (_, item) => <Typography.Text>{item.userDisplayName || item.userId || "-"}</Typography.Text>,
        },
        {
            title: "类型",
            dataIndex: "type",
            width: 140,
            render: (_, item) => <Tag>{creditLogTypeLabels[item.type] || item.type || "-"}</Tag>,
        },
        {
            title: "变动 / 花费",
            dataIndex: "amount",
            width: 100,
            render: (_, item) => <Typography.Text type={item.type === "ai_settle" || item.amount < 0 ? "danger" : item.amount > 0 ? "success" : "secondary"}>{item.type === "ai_settle" ? `花费 ${item.amount}` : item.amount > 0 ? `+${item.amount}` : item.amount}</Typography.Text>,
        },
        {
            title: "总余额",
            dataIndex: "balance",
            width: 100,
        },
        {
            title: "冻结变动",
            dataIndex: "frozenChange",
            width: 110,
            render: (_, item) => item.frozenChange ?? 0,
        },
        {
            title: "冻结余额",
            dataIndex: "frozenBalance",
            width: 110,
            render: (_, item) => item.frozenBalance ?? 0,
        },
        {
            title: "关联账单 / 当前状态",
            width: 240,
            render: (_, item) => item.billing ? <Space direction="vertical" size={4}><Typography.Text copyable>{item.billing.id}</Typography.Text><Tag>{billingStatusLabels[item.billing.status]}</Tag><Button size="small" onClick={() => { setBillingId(item.billing!.id); setActiveTab("billing"); }}>核对账单 / 解除冻结</Button></Space> : <Typography.Text type="secondary">无关联账单{item.relatedId ? `（关联 ID：${item.relatedId}）` : ""}</Typography.Text>,
        },
        {
            title: "AI生成结果",
            width: 360,
            render: (_, item) => item.billing ? <BillingAIResults bill={item.billing} /> : <Typography.Text type="secondary">无关联 AI 请求结果</Typography.Text>,
        },
        {
            title: "备注",
            dataIndex: "remark",
            ellipsis: true,
            render: (_, item) => <Typography.Text type="secondary">{item.remark || "-"}</Typography.Text>,
        },
        {
            title: "创建时间",
            dataIndex: "createdAt",
            width: 180,
            render: (_, item) => <Typography.Text type="secondary">{item.createdAt ? dayjs(item.createdAt).format("YYYY-MM-DD HH:mm:ss") : "-"}</Typography.Text>,
        },

    ];

    return (
        <section className="admin-page">
            <Tabs activeKey={activeTab} onChange={setActiveTab} items={[{ key: "logs", label: "算力点流水" }, { key: "billing", label: "模型账单核对" }]} />
            {activeTab === "billing" ? <BillingReconciliation initialKeyword={billingId} /> : (
            <Space direction="vertical" size={16} style={{ width: "100%" }}>
                <Card variant="borderless" className="admin-query">
                    <Form layout="vertical">
                        <Typography.Paragraph type="secondary" style={{ marginBottom: 12 }}>预冻结单独记录。成功后只写一条“结算”，变动列显示最终花费，冻结变动列显示释放的预冻结额度；失败解除冻结不增加总余额。
                        </Typography.Paragraph>
                        <Row gutter={16} align="bottom">
                            <Col xs={24} md={12} xl={8}>
                                <Form.Item label="关键词">
                                    <Input.Search value={keywordText} placeholder="搜索昵称、用户名、用户 ID、备注或账单 ID" allowClear enterButton={<SearchOutlined aria-label="搜索算力点日志" />} onSearch={() => searchLogs(keywordText)} onChange={(event) => setKeywordText(event.target.value)} />
                                </Form.Item>
                            </Col>
                            <Col xs={24} md={12} xl={6}>
                                <Form.Item label="流水类型"><Select value={type} onChange={changeType} options={[{ value: "", label: "全部流水" }, { value: "freeze", label: "全部冻结相关流水" }, { value: "ai_freeze", label: "预冻结" }, { value: "ai_settle", label: "结算" }, { value: "ai_consume", label: "旧版模型消费" }, { value: "ai_unfreeze", label: "解除冻结" }, { value: "ai_refund", label: "失败解除冻结" }, { value: "manual_unfreeze", label: "手动解除" }]} /></Form.Item>
                            </Col>
                            <Col>
                                <Form.Item>
                                    <Space>
                                        <Button
                                            onClick={() => {
                                                setKeywordText("");
                                                resetFilters();
                                            }}
                                        >
                                            重置
                                        </Button>
                                        <Button type="primary" icon={<ReloadOutlined />} onClick={() => searchLogs(keywordText)}>
                                            查询
                                        </Button>
                                    </Space>
                                </Form.Item>
                            </Col>
                        </Row>
                    </Form>
                </Card>
                <ProTable<AdminCreditLog>
                    rowKey="id"
                    columns={columns}
                    dataSource={logs}
                    loading={isLoading}
                    search={false}
                    defaultSize="small"
                    tableLayout="fixed"
                    scroll={{ x: 1850 }}
                    cardProps={{ variant: "borderless" }}
                    headerTitle={
                        <Space>
                            <Typography.Text strong>算力点日志</Typography.Text>
                            <Tag>{total} 条</Tag>
                        </Space>
                    }
                    options={{ density: true, setting: true, reload: () => void refreshLogs() }}
                    toolBarRender={() => []}
                    pagination={{
                        current: page,
                        pageSize,
                        total,
                        showSizeChanger: true,
                        pageSizeOptions: [10, 20, 50, 100],
                        showTotal: (value) => `共 ${value} 条`,
                        onChange: (nextPage, nextPageSize) => (nextPageSize !== pageSize ? changePageSize(nextPageSize) : changePage(nextPage)),
                    }}
                />
            </Space>
            )}

        </section>
    );
}
