"use client";

import { DeleteOutlined, EditOutlined, PlusOutlined, ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import { ProTable, type ProColumns } from "@ant-design/pro-components";
import { Button, Card, Col, Form, Input, InputNumber, Modal, Row, Select, Space, Tabs, Tag, Tooltip, Typography } from "antd";
import dayjs from "dayjs";
import { useEffect, useState } from "react";

import type { AdminCreditLog } from "@/services/api/admin";
import { useAdminCreditLogs } from "./use-admin-credit-logs";
import { BillingReconciliation } from "./billing-reconciliation";
import { BillingVideoResults, billingStatusLabels } from "./billing-display";

type CreditLogFormValues = Partial<AdminCreditLog>;

const creditLogTypeLabels: Record<string, string> = {
    showcase_purchase: "作品克隆支出",
    showcase_income: "作品克隆收入",
    admin_adjust: "后台调整",
    ai_consume: "模型消费",
    ai_refund: "失败返还",
    ai_freeze: "模型预冻结",
    ai_unfreeze: "解除冻结",
	registration_reward: "注册奖励",
	phone_verification_reward: "手机验证奖励",
	check_in: "每日签到",
    transfer_out: "转出积分",
    transfer_in: "收到转入",
    recharge: "充值卡兑换",
    commission: "代理佣金",
};

export default function AdminCreditLogsPage() {
    const { logs, keyword, type, changeType, page, pageSize, total, isLoading, searchLogs, changePage, changePageSize, resetFilters, refreshLogs, saveLog: saveAdminLog, deleteLog } = useAdminCreditLogs();
    const [form] = Form.useForm<CreditLogFormValues>();
    const [keywordText, setKeywordText] = useState(keyword);
    const [editingLog, setEditingLog] = useState<Partial<AdminCreditLog> | null>(null);
    const [deletingLog, setDeletingLog] = useState<AdminCreditLog | null>(null);
    const [activeTab, setActiveTab] = useState("logs");
    const [billingId, setBillingId] = useState("");

    useEffect(() => setKeywordText(keyword), [keyword]);

    useEffect(() => {
        if (editingLog) form.setFieldsValue({ type: "admin_adjust", amount: 0, balance: 0, ...editingLog });
    }, [editingLog, form]);

    const saveLog = async () => {
        const value = await form.validateFields();
        await saveAdminLog({ ...editingLog, ...value });
        setEditingLog(null);
    };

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
            title: "变动",
            dataIndex: "amount",
            width: 100,
            render: (_, item) => <Typography.Text type={item.amount >= 0 ? "success" : "danger"}>{item.amount}</Typography.Text>,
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
            title: "视频生成结果",
            width: 270,
            render: (_, item) => item.billing ? <BillingVideoResults bill={item.billing} /> : <Typography.Text type="secondary">无关联视频任务，结果未知</Typography.Text>,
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
        {
            title: "操作",
            key: "actions",
            width: 96,
            align: "right",
            render: (_, item) => (
                <Space size={4}>
                    <Tooltip title="编辑">
                        <Button type="text" size="small" aria-label="编辑日志" icon={<EditOutlined />} onClick={() => setEditingLog(item)} />
                    </Tooltip>
                    <Tooltip title="删除">
                        <Button danger type="text" size="small" aria-label="删除日志" icon={<DeleteOutlined />} onClick={() => setDeletingLog(item)} />
                    </Tooltip>
                </Space>
            ),
        },
    ];

    return (
        <section className="admin-page">
            <Tabs activeKey={activeTab} onChange={setActiveTab} items={[{ key: "logs", label: "算力点流水" }, { key: "billing", label: "模型账单核对" }]} />
            {activeTab === "billing" ? <BillingReconciliation initialKeyword={billingId} /> : (
            <Space direction="vertical" size={16} style={{ width: "100%" }}>
                <Card variant="borderless" className="admin-query">
                    <Form layout="vertical">
                        <Row gutter={16} align="bottom">
                            <Col xs={24} md={12} xl={8}>
                                <Form.Item label="关键词">
                                    <Input.Search value={keywordText} placeholder="搜索昵称、用户名、用户 ID、备注或账单 ID" allowClear enterButton={<SearchOutlined aria-label="搜索算力点日志" />} onSearch={() => searchLogs(keywordText)} onChange={(event) => setKeywordText(event.target.value)} />
                                </Form.Item>
                            </Col>
                            <Col xs={24} md={12} xl={6}>
                                <Form.Item label="流水类型"><Select value={type} onChange={changeType} options={[{ value: "", label: "全部流水" }, { value: "freeze", label: "全部冻结相关流水" }, { value: "ai_freeze", label: "预冻结" }, { value: "ai_unfreeze", label: "结算解除冻结" }, { value: "ai_refund", label: "退款解除冻结" }]} /></Form.Item>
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
                    toolBarRender={() => [
                        <Button key="add" type="primary" icon={<PlusOutlined />} onClick={() => setEditingLog({ type: "admin_adjust", amount: 0, balance: 0 })}>
                            新增
                        </Button>,
                    ]}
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

            <Modal title={editingLog?.id ? "编辑日志" : "新增日志"} open={Boolean(editingLog)} width={680} onCancel={() => setEditingLog(null)} onOk={() => void saveLog()} okText="保存" cancelText="取消" destroyOnHidden>
                <Form form={form} layout="vertical" requiredMark={false}>
                    <Row gutter={14}>
                        <Col xs={24} sm={12}>
                            <Form.Item name="userId" label="用户" extra="填写用户 ID" rules={[{ required: true, message: "请输入用户 ID" }]}>
                                <Input />
                            </Form.Item>
                        </Col>
                        <Col xs={24} sm={12}>
                            <Form.Item name="type" label="类型" rules={[{ required: true, message: "请输入类型" }]}>
                                <Input />
                            </Form.Item>
                        </Col>
                        <Col xs={24} sm={12}>
                            <Form.Item name="amount" label="变动数量" rules={[{ required: true, message: "请输入变动数量" }]}>
                                <InputNumber precision={0} style={{ width: "100%" }} />
                            </Form.Item>
                        </Col>
                        <Col xs={24} sm={12}>
                            <Form.Item name="balance" label="变动后余额" rules={[{ required: true, message: "请输入变动后余额" }]}>
                                <InputNumber min={0} precision={0} style={{ width: "100%" }} />
                            </Form.Item>
                        </Col>
                        <Col xs={24} sm={12}>
                            <Form.Item name="frozenChange" label="冻结变动"><InputNumber precision={0} style={{ width: "100%" }} /></Form.Item>
                        </Col>
                        <Col xs={24} sm={12}>
                            <Form.Item name="frozenBalance" label="冻结余额"><InputNumber min={0} precision={0} style={{ width: "100%" }} /></Form.Item>
                        </Col>
                        <Col xs={24} sm={12}>
                            <Form.Item name="relatedId" label="关联 ID">
                                <Input />
                            </Form.Item>
                        </Col>
                        <Col xs={24} sm={12}>
                            <Form.Item name="createdAt" label="创建时间">
                                <Input placeholder="不填则新增时自动生成" />
                            </Form.Item>
                        </Col>
                        <Col span={24}>
                            <Form.Item name="remark" label="备注">
                                <Input.TextArea rows={3} />
                            </Form.Item>
                        </Col>
                        <Col span={24}>
                            <Form.Item name="extra" label="扩展信息">
                                <Input.TextArea rows={3} />
                            </Form.Item>
                        </Col>
                    </Row>
                </Form>
            </Modal>

            <Modal
                title="删除日志"
                open={Boolean(deletingLog)}
                onCancel={() => setDeletingLog(null)}
                onOk={async () => {
                    if (!deletingLog) return;
                    await deleteLog(deletingLog.id);
                    setDeletingLog(null);
                }}
                okText="删除"
                okButtonProps={{ danger: true }}
                cancelText="取消"
            >
                确定删除这条算力点日志吗？
            </Modal>
        </section>
    );
}
