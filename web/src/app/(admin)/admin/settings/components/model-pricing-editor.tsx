"use client";

import { getErrorMessage } from "@/lib/error-message";
import { DeleteOutlined, PlusOutlined } from "@ant-design/icons";
import { App, Button, Col, Form, Input, InputNumber, Modal, Row, Select, Space, Table, Tag, Typography } from "antd";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";

import { describeModelPrice, modelPriceError, modelTypeLabels, normalizeModelPrice, usageSourceLabels, videoUnitLabels } from "@/lib/model-pricing";
import { fetchAdminModels, type AdminModelCost } from "@/services/api/admin";
import type { ModelType } from "@/services/api/billing";
import { useUserStore } from "@/stores/use-user-store";

const integerRules = [{ required: true, type: "integer" as const, min: 0, max: Number.MAX_SAFE_INTEGER, message: "请输入非负整数（允许 0）" }];
const requiredRules = [{ required: true, whitespace: true, message: "请输入规格；通用规则请显式填写 auto" }];

export function ModelPricingEditor({ models, value, onChange }: { models: string[]; value: AdminModelCost[]; onChange: (prices: AdminModelCost[]) => void }) {
    const token = useUserStore((state) => state.token);
    const { message } = App.useApp();
    const catalog = useQuery({ queryKey: ["admin", "models", token], queryFn: () => fetchAdminModels(token), enabled: Boolean(token) });
    const [editing, setEditing] = useState<{ model: string; type: ModelType } | null>(null);
    const [form] = Form.useForm<AdminModelCost>();
    const videoUnit = Form.useWatch(["video", "unit"], form);
    const imageUnit = Form.useWatch(["image", "unit"], form);
    const rows = Array.from(new Set([...models, ...value.map((price) => price.model)])).map((model) => {
        const entry = catalog.data?.find((item) => item.modelId === model);
        return { model, type: entry?.modelType, price: value.find((price) => price.model === model) };
    });
    const save = async () => {
        const price = normalizeModelPrice(await form.validateFields());
        const error = modelPriceError(price);
        if (error) { message.error(getErrorMessage(error)); return; }
        onChange([...value.filter((item) => item.model !== price.model), price]);
        setEditing(null);
    };

    return <>
        <Typography.Title level={5} style={{ marginTop: 0, fontSize: 14 }}>模型算力点</Typography.Title>
        <Typography.Paragraph type="secondary">按模型管理中的真实类型配置。未定价的模型不可调用；填写 0 才表示明确免费。实际用量合并后向上取整到整数点，预冻结不是固定费用或消费上限。</Typography.Paragraph>
        {catalog.isError ? <Typography.Paragraph type="danger">模型目录读取失败：{getErrorMessage(catalog.error, "请刷新重试")}</Typography.Paragraph> : null}
        <Table rowKey="model" pagination={false} size="small" loading={catalog.isLoading} dataSource={rows} scroll={{ x: 640 }} columns={[
            { title: "模型", dataIndex: "model", width: 220 },
            { title: "类型", width: 85, render: (_, row) => row.type ? modelTypeLabels[row.type] : <Tag color="warning">未登记</Tag> },
            { title: "当前定价", render: (_, row) => row.price && row.price.type === row.type ? describeModelPrice(row.price) : <Tag>未定价</Tag> },
            { title: "操作", width: 140, render: (_, row) => <Space size={4}>
                <Button size="small" disabled={!row.type} onClick={() => {
                    if (!row.type) return;
                    setEditing({ model: row.model, type: row.type });
                }}>配置</Button>
                {row.price ? <Button size="small" danger type="text" aria-label={`移除 ${row.model} 定价`} icon={<DeleteOutlined />} onClick={() => onChange(value.filter((price) => price.model !== row.model))} /> : null}
            </Space> },
        ]} />
        <Modal title={`${editing?.model || ""} · ${editing ? modelTypeLabels[editing.type] : ""}定价`} open={Boolean(editing)} width={760} onCancel={() => setEditing(null)} onOk={() => void save()} okText="应用定价" cancelText="取消" destroyOnHidden afterOpenChange={(open) => {
            if (!open || !editing) return;
            const existing = value.find((price) => price.model === editing.model && price.type === editing.type);
            form.setFieldsValue(existing ? normalizeModelPrice(existing) : { model: editing.model, type: editing.type, usageSource: "result", reserveCredits: 0, ...(editing.type === "image" ? { image: { unit: "image", rules: [] } } : {}), ...(editing.type === "video" ? { video: { unit: "second", rules: [] } } : {}) });
        }}>
            <Form form={form} layout="vertical" clearOnDestroy>
                <Form.Item name="model" hidden><Input /></Form.Item>
                <Form.Item name="type" hidden><Input /></Form.Item>
                {editing && editing.type !== "text" && !(editing.type === "video" && videoUnit === "token") ? <Form.Item name="usageSource" label="计量数据来源" rules={[{ required: true }]} extra="使用请求参数：确认生成成功后，按提交时保存的条数、一次请求或秒数结算，结果无需重复返回计量值。使用结果数据：按成功结果计量；按秒缺少结果时长时保留待核算。失败退款，处理中或结果未知不结算。">
                    <Select options={Object.entries(usageSourceLabels).map(([value, label]) => ({ value, label }))} />
                </Form.Item> : null}
                {editing?.type === "video" && videoUnit === "token" ? <Form.Item name="reserveCredits" label="预冻结算力点" rules={integerRules} extra="视频 Token 非零计价必须大于 0。最终按供应商真实用量结算，多退少补。">
                    <InputNumber min={0} max={Number.MAX_SAFE_INTEGER} precision={0} style={{ width: "100%" }} />
                </Form.Item> : null}
                {editing?.type === "text" ? <Row gutter={16}>
                    {([{ field: "inputCredits", label: "输入（不含缓存）" }, { field: "outputCredits", label: "输出（含推理）" }, { field: "cachedInputCredits", label: "缓存输入" }] as const).map(({ field, label }) => <Col key={field} xs={24} sm={8}>
                        <Form.Item name={["text", field]} label={`${label} · 点/百万 Token`} rules={integerRules}><InputNumber min={0} precision={0} max={Number.MAX_SAFE_INTEGER} style={{ width: "100%" }} /></Form.Item>
                    </Col>)}
                    <Col span={24}><Typography.Paragraph type="secondary">服务端按预计输入费用自动预冻结，收费请求至少冻结 1 点，无需填写固定点数。最终优先按供应商 usage 结算；未提供 usage 且响应完整成功时，才按本地 Token 估算结算。缓存属于输入的一部分，不重复计费；每个请求汇总后只向上取整一次，最低结算单位为 1 点。</Typography.Paragraph></Col>
                </Row> : null}
                {editing?.type === "image" ? <>
                    <Form.Item name={["image", "unit"]} label="计费方式" rules={[{ required: true }]}><Select options={[{ value: "request", label: "按次（每次成功请求）" }, { value: "image", label: "按条（图片张数）" }]} /></Form.Item>
                    <Typography.Paragraph type="secondary">按次：一次请求成功输出至少一张图片，只收一次费用。按条：根据计量数据来源，使用请求张数或实际成功输出张数；参考图不计入结果。画布批量生成若拆成多个请求，按请求分别计费。auto 表示该维度通用；精确尺寸／质量规则优先。</Typography.Paragraph>
                    <Form.List name={["image", "rules"]}>{(fields, { add, remove }) => <>
                        {fields.map((field) => <Row gutter={12} key={field.key} align="top">
                            <Col xs={24} sm={8}><Form.Item name={[field.name, "size"]} label="尺寸" rules={requiredRules}><Input placeholder="1024x1024 / 1:1 / auto" /></Form.Item></Col>
                            <Col xs={12} sm={7}><Form.Item name={[field.name, "quality"]} label="质量" rules={requiredRules}><Input placeholder="high / standard / auto" /></Form.Item></Col>
                            <Col xs={20} sm={7}><Form.Item name={[field.name, "credits"]} label={imageUnit === "request" ? "点/次" : "点/条"} rules={integerRules}><InputNumber min={0} precision={0} max={Number.MAX_SAFE_INTEGER} style={{ width: "100%" }} /></Form.Item></Col>
                            <Col xs={4} sm={2}><Button style={{ marginTop: 30 }} type="text" danger aria-label="删除图像档位" icon={<DeleteOutlined />} onClick={() => remove(field.name)} /></Col>
                        </Row>)}
                        <Button icon={<PlusOutlined />} onClick={() => add({ size: "auto", quality: "auto" })}>添加图像档位</Button>
                    </>}</Form.List>
                </> : null}
                {editing?.type === "video" ? <>
                    <Row gutter={16}>
                        <Col xs={24} sm={12}><Form.Item name={["video", "unit"]} label="供应商计费单位" rules={[{ required: true }]}><Select options={Object.entries(videoUnitLabels).map(([value, label]) => ({ value, label }))} /></Form.Item></Col>
                        {videoUnit === "token" ? <Col xs={24} sm={12}><Form.Item name={["video", "tokenField"]} label="供应商 Token 字段" rules={[{ required: true, message: "请选择计费 Token 字段" }]}><Select options={[{ value: "output", label: "输出 Token" }, { value: "total", label: "总 Token" }]} /></Form.Item></Col> : null}
                    </Row>
                    <Typography.Paragraph type="secondary">仅完成的视频结算；按秒支持毫秒精度。auto 表示通用规格，无需为每个比例配置价格；720p 与 1280x720 等价。具体规格优先，其次为 auto；同规格下音频档位优先精确匹配，其次使用“不限”；参考视频档位同理，请求带参考视频时匹配“有参考视频”，否则匹配“无参考视频”，旧规则未选择时视为不限。请求省略规格时不会套用具体规格价格。</Typography.Paragraph>
                    <Form.List name={["video", "rules"]}>{(fields, { add, remove }) => <>
                        {fields.map((field) => <Row gutter={12} key={field.key} align="top">
                            <Col xs={24} sm={6}><Form.Item name={[field.name, "size"]} label="规格" rules={requiredRules}><Input placeholder="720p / 1080p / auto" /></Form.Item></Col>
                            <Col xs={12} sm={5}><Form.Item name={[field.name, "audio"]} label="音频档位" rules={[{ required: true }]}><Select options={[{ value: "any", label: "不限音频" }, { value: "on", label: "有音频" }, { value: "off", label: "无音频" }]} /></Form.Item></Col>
                            <Col xs={12} sm={5}><Form.Item name={[field.name, "refVideo"]} label="参考视频档位" initialValue="any"><Select placeholder="不限参考视频" options={[{ value: "any", label: "不限参考视频" }, { value: "on", label: "有参考视频" }, { value: "off", label: "无参考视频" }]} /></Form.Item></Col>
                            <Col xs={20} sm={6}><Form.Item name={[field.name, "credits"]} label={videoUnitLabels[videoUnit as keyof typeof videoUnitLabels] || "单价"} rules={integerRules}><InputNumber min={0} precision={0} max={Number.MAX_SAFE_INTEGER} style={{ width: "100%" }} /></Form.Item></Col>
                            <Col xs={4} sm={2}><Button style={{ marginTop: 30 }} type="text" danger aria-label="删除视频档位" icon={<DeleteOutlined />} onClick={() => remove(field.name)} /></Col>
                        </Row>)}
                        <Button icon={<PlusOutlined />} onClick={() => add({ size: "720p", audio: "any", refVideo: "any" })}>添加视频档位</Button>
                    </>}</Form.List>
                </> : null}
                {editing?.type === "audio" ? <Form.Item name={["audio", "credits"]} label="每次成功请求 · 点/次" rules={integerRules}><InputNumber min={0} precision={0} max={Number.MAX_SAFE_INTEGER} style={{ width: "100%" }} /></Form.Item> : null}
                <Typography.Paragraph type="secondary" style={{ marginTop: 16 }}>应用后请点击本组“保存模型算力点”。只保存价格，不会提交其他组的修改；已冻结账单仍使用原价格快照。</Typography.Paragraph>
            </Form>
        </Modal>
    </>;
}
