"use client";
import Link from "next/link";

import { getErrorMessage } from "@/lib/error-message";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Button, Card, Col, Flex, Form, Input, InputNumber, Modal, Row, Select, Space, Switch, Table, Tag, Typography, theme } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import dayjs from "dayjs";

import { fetchAdminBilling, resolveAdminBilling, manuallyUnfreezeAdminBilling, type AdminBillingCharge, type BillingStatus, type BillingUsage, type ModelPrice, type ResolveBillingInput } from "@/services/api/billing";
import { useUserStore } from "@/stores/use-user-store";
import { refreshUserCredits } from "@/services/refresh-user-credits";
import { modelTypeLabels } from "@/lib/model-pricing";
import { BillingAIResults, billingStatusLabels } from "./billing-display";

const statuses = billingStatusLabels;
const statusColors: Record<BillingStatus, string> = { reserved: "processing", awaiting_usage: "warning", awaiting_payment: "error", settled: "success", refunded: "default" };
type ResolutionForm = { reason: string; usage: Partial<BillingUsage> };

function canManuallyUnfreeze(bill: AdminBillingCharge) {
    const created = Date.parse(bill.createdAt);
    return Number.isFinite(created) && Date.now() - created >= 60 * 60 * 1000 && (bill.status === "reserved" || bill.status === "awaiting_usage");
}

function BillingUsageSource({ snapshot }: { snapshot: string }) {
    try {
        const usage = JSON.parse(snapshot || "{}") as Partial<BillingUsage> | null;
        if (usage?.requested === true) return <Tag color="cyan">请求参数计量</Tag>;
        if (usage?.estimated === true) return <Tag color="gold">本地 Token 估算</Tag>;
        if (usage?.reported === true) return <Tag color="blue">供应商报告</Tag>;
        return <Tag>未记录用量来源</Tag>;
    } catch {
        return <Tag color="warning">用量快照无法解析</Tag>;
    }
}

export function BillingReconciliation({ initialKeyword = "" }: { initialKeyword?: string }) {
    const token = useUserStore((state) => state.token);
    const { message } = App.useApp();
    const { token: antToken } = theme.useToken();
    const queryClient = useQueryClient();
    const [status, setStatus] = useState<BillingStatus | "frozen" | undefined>(initialKeyword ? undefined : "frozen");
    const [keyword, setKeyword] = useState(initialKeyword);
    const [page, setPage] = useState(1);
    const [pageSize, setPageSize] = useState(10);
    const [selected, setSelected] = useState<{ bill: AdminBillingCharge; action: "settle" | "refund" } | null>(null);
    const [editUsage, setEditUsage] = useState(false);
    const [manualTarget, setManualTarget] = useState<AdminBillingCharge | null>(null);
    const [manualReason, setManualReason] = useState("");
    const [form] = Form.useForm<ResolutionForm>();
    const query = useQuery({ queryKey: ["admin", "billing", token, status, keyword, page, pageSize], queryFn: () => fetchAdminBilling(token, { status, keyword, page, pageSize }), enabled: Boolean(token), retry: false });
    const mutation = useMutation({
        mutationFn: ({ id, input }: { id: string; input: ResolveBillingInput }) => resolveAdminBilling(token, id, input),
        onSuccess: async () => {
            await Promise.all([queryClient.invalidateQueries({ queryKey: ["admin", "billing"] }), queryClient.invalidateQueries({ queryKey: ["admin", "credit-logs"] }), queryClient.invalidateQueries({ queryKey: ["admin", "users"] }), refreshUserCredits()]);
            message.success("账单已核对处理");
            setSelected(null);
        },
        onError: (error) => message.error(getErrorMessage(error, "账单处理失败")),
    });
    const manualUnfreeze = useMutation({
        mutationFn: (input: { bill: AdminBillingCharge; reason: string }) => manuallyUnfreezeAdminBilling(token, input.bill.id, input.reason),
        onSuccess: async () => {
            await Promise.all([queryClient.invalidateQueries({ queryKey: ["admin", "billing"] }), queryClient.invalidateQueries({ queryKey: ["admin", "credit-logs"] }), queryClient.invalidateQueries({ queryKey: ["admin", "users"] }), refreshUserCredits()]);
            message.success("已手动解除冻结"); setManualTarget(null); setManualReason("");
        },
        onError: (error) => message.error(getErrorMessage(error, "手动解除失败")),
    });
    const startResolution = (bill: AdminBillingCharge, action: "settle" | "refund") => {
        if (action === "refund" && !bill.refundAllowed) return;
        form.resetFields();
        let usage: Partial<BillingUsage> = {};
        try {
            const request = JSON.parse(bill.request || "{}") as Partial<BillingUsage>;
            const known = JSON.parse(bill.usage || "{}") as Partial<BillingUsage>;
            usage = { size: request.size, quality: request.quality, audio: request.audio };
            if (known.reported === true || known.estimated === true || known.requested === true) usage = { ...usage, ...known };
            if (bill.type === "video" && !known.outputTokensReported) delete usage.outputTokens;
            if (bill.type === "video" && !known.totalTokensReported) delete usage.totalTokens;
        } catch { /* 原始快照仍显示在账单详情，不能将解析失败当成零用量。 */ }
        form.setFieldsValue({ reason: "", usage });
        setEditUsage(bill.status !== "awaiting_payment");
        setSelected({ bill, action });
    };
    let tokenField: "outputTokens" | "totalTokens" = "outputTokens";
    let videoUnit: string = "second";
    let requestSource = false;
    if (selected) {
        try { requestSource = (JSON.parse(selected.bill.pricing) as ModelPrice).usageSource === "request"; }
        catch { /* 无效快照由服务端保留冻结，不推定计量策略。 */ }
    }
    if (selected?.bill.type === "video") {
        try {
            const pricing = JSON.parse(selected.bill.pricing) as ModelPrice;
            videoUnit = pricing.video?.unit || "second";
            tokenField = pricing.video?.tokenField === "total" ? "totalTokens" : "outputTokens";
        } catch { videoUnit = "unknown"; }
    }
    const numericFields: { name: keyof BillingUsage; label: string }[] = requestSource ? [] : selected?.bill.type === "text" ? [
        { name: "inputTokens", label: "总输入 Token（包含缓存）" }, { name: "outputTokens", label: "输出 Token（包含推理）" }, { name: "cachedInputTokens", label: "缓存输入 Token" },
    ] : selected?.bill.type === "image" ? [{ name: "images", label: "成功输出图片张数" }] : selected?.bill.type === "video" && videoUnit === "second" ? [{ name: "durationMillis", label: "实际视频时长（毫秒）" }] : selected?.bill.type === "video" && videoUnit === "token" ? [{ name: tokenField, label: tokenField === "totalTokens" ? "供应商总 Token" : "供应商输出 Token" }] : [];
    const resolve = async () => {
        if (!selected) return;
        const values = await form.validateFields();
        const input: ResolveBillingInput = { action: selected.action, reason: values.reason.trim() };
        if (selected.action === "settle" && editUsage) {
            if (selected.bill.type === "video" && videoUnit === "unknown") { message.error("价格快照无法解析，无法安全核算，请检查账单"); return; }
            const usage = values.usage || {};
            if (selected.bill.type === "text" && Number(usage.cachedInputTokens) > Number(usage.inputTokens)) { message.error("缓存输入 Token 不能大于总输入 Token"); return; }
            input.usage = {
                reported: true,
                inputTokens: usage.inputTokens ?? 0,
                outputTokens: usage.outputTokens ?? 0,
                cachedInputTokens: usage.cachedInputTokens ?? 0,
                totalTokens: usage.totalTokens ?? 0,
                outputTokensReported: typeof usage.outputTokens === "number",
                totalTokensReported: typeof usage.totalTokens === "number",
                images: usage.images ?? 0,
                durationMillis: usage.durationMillis ?? 0,
                size: usage.size?.trim() || "",
                quality: usage.quality?.trim() || "",
                audio: usage.audio || "",
            };
        }
        await mutation.mutateAsync({ id: selected.bill.id, input });
    };

    return <Flex vertical gap={16}>
        <Card variant="borderless">
        <Flex vertical gap={12}>
        <Typography.Paragraph type="secondary" style={{ margin: 0 }}>冻结只占用可用余额，不改变总余额。缺少用量、超时或余额不足会保留冻结；核对供应商结果后补录真实用量结算，或确认失败后退还。重试结算沿用原价格快照。</Typography.Paragraph>
        <Flex gap={8} wrap align="center">
            <Input.Search aria-label="搜索模型账单" defaultValue={initialKeyword} style={{ width: 320, maxWidth: "100%" }} allowClear placeholder="搜索账单 ID、昵称、用户名、用户 ID 或模型" onSearch={(value) => { setKeyword(value); setPage(1); }} />
            <Select aria-label="账单状态" style={{ width: 180 }} allowClear placeholder="全部状态" value={status} options={[{ value: "frozen", label: "全部未解除冻结" }, ...Object.entries(statuses).map(([value, label]) => ({ value, label }))]} onChange={(value) => { setStatus(value); setPage(1); }} />
            <Button icon={<ReloadOutlined />} onClick={() => void query.refetch()}>刷新账单</Button>
        </Flex>
        {query.isError ? <Typography.Text type="danger">{getErrorMessage(query.error, "账单读取失败")}</Typography.Text> : null}
        </Flex>
        </Card>
        <Card variant="borderless" title={<Space><Typography.Text strong>模型账单</Typography.Text><Tag>{query.data?.total || 0} 条</Tag></Space>}>
        <Table<AdminBillingCharge> rowKey="id" size="small" loading={query.isLoading} dataSource={query.data?.items || []} scroll={{ x: 1600 }}
            pagination={{ current: page, pageSize, total: query.data?.total || 0, showSizeChanger: true, showTotal: (total) => `共 ${total} 条`, onChange: (next, size) => { setPage(size === pageSize ? next : 1); setPageSize(size); } }}
            expandable={{ expandedRowRender: (bill) => <Flex vertical gap={8}>
                <Typography.Text copyable>账单 ID：{bill.id}</Typography.Text>
                <Link href={`/admin/ai-logs?billingId=${encodeURIComponent(bill.id)}`}>查看关联请求日志</Link>
                <Typography.Text>接口：{bill.endpoint}</Typography.Text>
                <div><Typography.Text>用量来源：</Typography.Text><BillingUsageSource snapshot={bill.usage} /></div>
                {([{ label: "价格快照", value: bill.pricing }, { label: "请求规格", value: bill.request }, { label: "已知用量", value: bill.usage }] as const).map(({ label, value }) => <div key={label}><Typography.Text strong>{label}</Typography.Text><pre style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere", maxHeight: 320, overflow: "auto", margin: "4px 0", padding: 12, borderRadius: 6, border: `1px solid ${antToken.colorBorderSecondary}`, background: antToken.colorFillQuaternary, color: antToken.colorText, fontSize: 13, lineHeight: 1.6 }}>{value || "未报告"}</pre></div>)}
                <Typography.Text type="secondary">原因：{bill.reason || "—"}</Typography.Text>
            </Flex> }}
            columns={[
                { title: "用户", dataIndex: "userId", width: 200, render: (_, bill) => <Space direction="vertical" size={0}><Typography.Text strong>{bill.userDisplayName || "未知用户"}</Typography.Text><Typography.Text type="secondary" copyable>{bill.userId}</Typography.Text></Space> },
                { title: "模型", dataIndex: "model", width: 180, render: (_, bill) => <Space direction="vertical" size={0}><Typography.Text>{bill.model}</Typography.Text><Typography.Text type="secondary">{modelTypeLabels[bill.type]}</Typography.Text></Space> },
                { title: "状态", width: 130, render: (_, bill) => <Tag color={statusColors[bill.status]}>{statuses[bill.status]}</Tag> },
                { title: "AI生成结果", width: 360, render: (_, bill) => <BillingAIResults bill={bill} /> },
                { title: "用量来源", width: 150, render: (_, bill) => <BillingUsageSource snapshot={bill.usage} /> },
                { title: "预冻结", dataIndex: "reservedCredits", width: 100 },
                { title: "实际应付", width: 100, render: (_, bill) => ["settled", "awaiting_payment"].includes(bill.status) ? bill.actualCredits : "待核算" },
                { title: "更新时间", width: 170, render: (_, bill) => dayjs(bill.updatedAt).format("YYYY-MM-DD HH:mm:ss") },
                { title: "核对处理", width: 300, render: (_, bill) => ["awaiting_usage", "awaiting_payment", "reserved"].includes(bill.status) ? <Space direction="vertical" size={4}>
                    <Space wrap><Button size="small" onClick={() => startResolution(bill, "settle")}>{bill.status === "awaiting_payment" ? "重试结算" : "补录用量结算"}</Button>
                    <Button size="small" danger disabled={!bill.refundAllowed || mutation.isPending} onClick={() => startResolution(bill, "refund")}>解除冻结</Button></Space>
                    {!bill.refundAllowed ? <Typography.Text type="secondary">{bill.refundBlockedReason}</Typography.Text> : null}
                    <Button size="small" disabled={manualUnfreeze.isPending || !canManuallyUnfreeze(bill)} onClick={() => { setManualTarget(bill); setManualReason(""); }}>手动解除（满一小时）</Button>
                </Space> : <Typography.Text type="secondary">{bill.status === "refunded" ? "已解除冻结" : "已结算，不可按冻结退款"}</Typography.Text> },
            ]} />
        </Card>
        <Modal title={selected?.action === "refund" ? "确认解除此账单的冻结" : "核对用量并结算"} open={Boolean(selected)} onCancel={() => { if (!mutation.isPending) setSelected(null); }} onOk={() => void resolve()} confirmLoading={mutation.isPending} maskClosable={!mutation.isPending} closable={!mutation.isPending} cancelButtonProps={{ disabled: mutation.isPending }} okText={selected?.action === "refund" ? "确认解除冻结" : "确认结算"} okButtonProps={{ danger: selected?.action === "refund" }} cancelText="取消" width={680}>
            <Typography.Paragraph>模型：{selected?.bill.model} · 原预冻结：{selected?.bill.reservedCredits} 点</Typography.Paragraph>
            <Typography.Paragraph copyable>账单：{selected?.bill.id} · 用户：{selected?.bill.userDisplayName || selected?.bill.userId}</Typography.Paragraph>
            {selected ? <Typography.Paragraph>已记录用量来源：<BillingUsageSource snapshot={selected.bill.usage} /></Typography.Paragraph> : null}
            {requestSource && selected?.action === "settle" ? <Typography.Paragraph type="warning">此账单使用请求参数计量。确认生成成功后，按原请求快照结算，无需补录数量或时长；填写成功依据，不能仅凭任务已受理确认结算。</Typography.Paragraph> : null}
            {selected?.action === "refund" ? <Typography.Paragraph type="warning">此操作仅解除该账单占用的冻结余额，不增加总余额，也不取消供应商任务。请确认失败或不应收费的依据，并填写原因；视频处理中、成功或结果未知时不允许直接解除。</Typography.Paragraph> : null}
            <Form form={form} layout="vertical">
                {selected?.action === "settle" && selected.bill.status === "awaiting_payment" ? <Form.Item label="修正已记录用量" extra="关闭时直接重试已记录用量的结算；开启后请按核对的供应商真实用量补录。用户需先补足可用余额。"><Switch checked={editUsage} onChange={setEditUsage} /></Form.Item> : null}
                {selected?.action === "settle" && editUsage ? <Row gutter={16}>
                    {numericFields.map(({ name, label }) => <Col xs={24} sm={12} key={name}><Form.Item name={["usage", name]} label={label} rules={[{ required: true, type: "integer", min: 0, max: Number.MAX_SAFE_INTEGER, message: "请填真实非负整数用量，明确 0 也必须填写" }]}><InputNumber min={0} precision={0} max={Number.MAX_SAFE_INTEGER} style={{ width: "100%" }} /></Form.Item></Col>)}
                    {!requestSource && (selected.bill.type === "image" || selected.bill.type === "video") ? <>
                        <Col xs={24} sm={12}><Form.Item name={["usage", "size"]} label="实际规格（沿用请求可留空）"><Input placeholder="720p / 1024x1024 / auto" /></Form.Item></Col>
                        {selected.bill.type === "image" ? <Col xs={24} sm={12}><Form.Item name={["usage", "quality"]} label="实际质量"><Input placeholder="high / auto" /></Form.Item></Col> : <Col xs={24} sm={12}><Form.Item name={["usage", "audio"]} label="实际音频档位"><Select allowClear options={[{ value: "on", label: "有音频" }, { value: "off", label: "无音频" }, { value: "any", label: "不限音频" }]} /></Form.Item></Col>}
                    </> : null}
                </Row> : null}
                <Form.Item name="reason" label="核对原因（留存审计）" rules={[{ required: true, whitespace: true, message: "请填写核对依据和处理原因" }]}><Input.TextArea rows={3} placeholder="供应商确认的结果、用量来源及处理原因" /></Form.Item>
            </Form>
        </Modal>
        <Modal title="确认手动解除冻结" open={Boolean(manualTarget)} confirmLoading={manualUnfreeze.isPending} onCancel={() => setManualTarget(null)} onOk={() => manualTarget && manualUnfreeze.mutate({ bill: manualTarget, reason: manualReason.trim() })} okText="确认解除" cancelText="取消" okButtonProps={{ danger: true, disabled: !manualReason.trim() }}>
            <Typography.Paragraph type="warning">仅解除该账单冻结，不增加总余额。服务端会再次校验账单已满一小时。</Typography.Paragraph>
            <Typography.Paragraph>账单：{manualTarget?.id} · 冻结：{manualTarget?.reservedCredits} 算力点</Typography.Paragraph>
            <Input.TextArea value={manualReason} onChange={(event) => setManualReason(event.target.value)} rows={3} maxLength={1000} placeholder="填写核对依据和手动解除原因（必填）" />
        </Modal>
    </Flex>;
}
