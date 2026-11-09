"use client";

import { getErrorMessage } from "@/lib/error-message";
import { DeleteOutlined, EyeOutlined, ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import { App, Button, Card, Flex, Form, Input, InputNumber, Modal, Space, Switch, Table, Tag, Typography, theme } from "antd";
import { useEffect, useMemo, useState } from "react";

import { deleteAdminAICallLogs, fetchAdminAICallLogs, fetchAdminSettings, saveAdminPrivateSettings, type AdminAICallLog } from "@/services/api/admin";
import { useUserStore } from "@/stores/use-user-store";
import { aiLogResponseDetail } from "./log-detail";

export default function AdminAICallLogsPage() {
    const token = useUserStore((state) => state.token);
    const { message } = App.useApp();
    const [keyword, setKeyword] = useState("");
    const [billingId, setBillingId] = useState("");
    const [page, setPage] = useState(1);
    const [pageSize, setPageSize] = useState(20);
    const [total, setTotal] = useState(0);
    const [logs, setLogs] = useState<AdminAICallLog[]>([]);
    const [loading, setLoading] = useState(false);
    const [clearDays, setClearDays] = useState(7);
    const [clearing, setClearing] = useState(false);
    const [detail, setDetail] = useState<{ title: string; value: string } | null>(null);
    const [localDirectReportEnabled, setLocalDirectReportEnabled] = useState(false);
    const [savingLocalDirectReport, setSavingLocalDirectReport] = useState(false);
    useEffect(() => {
        setBillingId(new URLSearchParams(window.location.search).get("billingId") || "");
    }, []);

    const loadLogs = async () => {
        if (!token) return;
        setLoading(true);
        try {
            const result = await fetchAdminAICallLogs(token, { keyword, billingId, page, pageSize });
            setLogs(result.items);
            setTotal(result.total);
        } catch (error) {
            message.error(getErrorMessage(error, "读取 AI 调用日志失败"));
        } finally {
            setLoading(false);
        }
    };

    useEffect(() => {
        void loadLogs();
    }, [token, page, pageSize, billingId]);

    useEffect(() => {
        if (!token) return;
        fetchAdminSettings(token)
            .then((settings) => setLocalDirectReportEnabled(settings.private.aiLog?.localDirectReportEnabled === true))
            .catch(() => undefined);
    }, [token]);

    const clearLogs = async () => {
        if (!token) return;
        setClearing(true);
        try {
            const result = await deleteAdminAICallLogs(token, clearDays);
            message.success(`已清理 ${result.deletedRecords} 条日志记录`);
            setPage(1);
            await loadLogs();
        } catch (error) {
            message.error(getErrorMessage(error, "清理 AI 调用日志失败"));
        } finally {
            setClearing(false);
        }
    };

    const updateLocalDirectReport = async (checked: boolean) => {
        if (!token) return;
        setSavingLocalDirectReport(true);
        try {
            const settings = await fetchAdminSettings(token);
            await saveAdminPrivateSettings(token, {
                ...settings.private,
                aiLog: {
                    ...settings.private.aiLog,
                    localDirectReportEnabled: checked,
                },
            });
            setLocalDirectReportEnabled(checked);
            message.success(checked ? "已开启本地直连日志上报" : "已关闭本地直连日志上报");
        } catch (error) {
            message.error(getErrorMessage(error, "保存本地直连日志设置失败"));
        } finally {
            setSavingLocalDirectReport(false);
        }
    };

    const columns = useMemo(
        () => [
            { title: "时间", dataIndex: "createdAt", width: 170, render: (value: string) => formatTime(value) },
            { title: "用户", dataIndex: "userDisplayName", width: 150, render: (_: string, item: AdminAICallLog) => item.userDisplayName || item.userId || "-" },
            { title: "账单 ID", dataIndex: "billingId", width: 220, render: (value: string) => value ? <Typography.Text copyable>{value}</Typography.Text> : <Typography.Text type="secondary">-</Typography.Text> },
            { title: "接口", dataIndex: "endpoint", width: 170 },
            { title: "模型", dataIndex: "model", width: 180, ellipsis: true },
            { title: "渠道", dataIndex: "channelName", width: 150, ellipsis: true, render: (_: string, item: AdminAICallLog) => item.channelName || item.channelId || "-" },
            { title: "状态", dataIndex: "status", width: 90, render: (status: number) => <Tag color={status >= 200 && status < 400 ? "success" : "error"}>{status || "失败"}</Tag> },
            { title: "耗时", dataIndex: "durationMs", width: 110, render: (value: number) => formatDuration(value) },
            { title: "扣点", dataIndex: "credits", width: 80 },
            {
                title: "操作",
                key: "actions",
                width: 240,
                render: (_: unknown, item: AdminAICallLog) => (
                    <Space size={6}>
                        <Button size="small" icon={<EyeOutlined />} onClick={() => setDetail({ title: "请求详情", value: item.requestBody })}>
                            请求详情
                        </Button>
                        <Button size="small" icon={<EyeOutlined />} onClick={() => setDetail(aiLogResponseDetail(item))}>
                            返回详情
                        </Button>
                        {item.metadata ? <Button size="small" icon={<EyeOutlined />} onClick={() => setDetail({ title: "调用诊断", value: item.metadata || "" })}>诊断</Button> : null}
                    </Space>
                ),
            },
        ],
        [],
    );

    return (
        <section className="admin-page">
            <Flex vertical gap={16} className="w-full">
                <Card variant="borderless" className="admin-query">
                    <Form
                        layout="vertical"
                        onFinish={() => {
                            setPage(1);
                            void loadLogs();
                        }}
                    >
                        <div className="flex flex-wrap items-center gap-3">
                            <Input aria-label="搜索 AI 调用日志" className="min-w-0 basis-full md:basis-72 md:flex-1 lg:max-w-[460px]" value={keyword} placeholder="搜索用户、模型、渠道、接口或错误；Anatomy 可输入 /anatomy/generate" onChange={(event) => setKeyword(event.target.value)} />
                            <Input aria-label="账单 ID 筛选" className="min-w-0 basis-full md:basis-72 lg:max-w-[360px]" value={billingId} placeholder="精确筛选账单 ID" onChange={(event) => { setBillingId(event.target.value); setPage(1); }} />
                            <Button htmlType="submit" type="primary" icon={<SearchOutlined />}>
                                查询
                            </Button>
                            <Button icon={<ReloadOutlined />} onClick={() => { setKeyword(""); setBillingId(""); setPage(1); void loadLogs(); }}>
                                重置
                            </Button>
                            <div className="flex h-8 items-center gap-2 rounded-md px-3" style={{ border: "1px solid var(--ant-color-border-secondary)" }}>
                                <Typography.Text className="whitespace-nowrap text-sm">本地直连日志</Typography.Text>
                                <Switch aria-label="本地直连日志上报" size="small" checked={localDirectReportEnabled} loading={savingLocalDirectReport} onChange={(checked) => void updateLocalDirectReport(checked)} />
                            </div>
                            <div className="flex h-8 items-center gap-2">
                                <Typography.Text className="whitespace-nowrap text-sm">清理超过</Typography.Text>
                                <InputNumber aria-label="日志保留天数" min={1} value={clearDays} style={{ width: 80 }} onChange={(value) => setClearDays(Number(value) || 7)} />
                                <Typography.Text type="secondary" className="shrink-0">天前</Typography.Text>
                            </div>
                            <Button danger icon={<DeleteOutlined />} loading={clearing} onClick={() => void clearLogs()} className="ml-0 lg:ml-auto">
                                清理旧日志
                            </Button>
                        </div>
                    </Form>
                </Card>
                <Card variant="borderless" title={<span>AI 调用日志 <Tag>{total} 条</Tag></span>}>
                    <Table
                        rowKey="id"
                        size="small"
                        loading={loading}
                        columns={columns}
                        dataSource={logs}
                        scroll={{ x: 1380 }}
                        pagination={{
                            current: page,
                            pageSize,
                            total,
                            showSizeChanger: true,
                            onChange: (nextPage, nextPageSize) => {
                                setPage(nextPage);
                                setPageSize(nextPageSize);
                            },
                        }}
                    />
                </Card>
            </Flex>
            <Modal title={detail?.title || "AI 调用详情"} open={Boolean(detail)} width="min(1100px, 92vw)" footer={null} onCancel={() => setDetail(null)} destroyOnHidden>
                <LogBlock value={detail?.value || ""} />
            </Modal>
        </section>
    );
}

function LogBlock({ value }: { value: string }) {
    const { token } = theme.useToken();
    return (
        <pre style={{ maxHeight: "72vh", whiteSpace: "pre-wrap", overflowWrap: "anywhere", overflow: "auto", borderRadius: 6, border: `1px solid ${token.colorBorderSecondary}`, background: token.colorFillQuaternary, color: token.colorText, padding: 12, fontSize: 13, lineHeight: 1.6 }}>{value || "-"}</pre>
    );
}

function formatTime(value: string) {
    if (!value) return "-";
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

function formatDuration(value: number) {
    if (!Number.isFinite(value) || value <= 0) return "-";
    return value >= 1000 ? `${(value / 1000).toFixed(2)}s` : `${value}ms`;
}
