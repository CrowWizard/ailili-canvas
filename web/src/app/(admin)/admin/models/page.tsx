"use client";

import { DeleteOutlined, EditOutlined, PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import { ProTable, type ProColumns } from "@ant-design/pro-components";
import { App, Button, Form, Input, InputNumber, Modal, Select, Space, Switch, Tag } from "antd";
import { useEffect, useState } from "react";

import { getErrorMessage } from "@/lib/error-message";
import { deleteAdminModel, fetchAdminModels, saveAdminModel, type AdminAIModel } from "@/services/api/admin";
import { useUserStore } from "@/stores/use-user-store";

const emptyModel: Partial<AdminAIModel> = { modelType: "text", enabled: true, sortOrder: 0, capabilities: "{}", contextWindowTokens: 32768, vipOnly: false };

export default function AdminModelsPage() {
    const { message, modal } = App.useApp();
    const token = useUserStore((state) => state.token);
    const [models, setModels] = useState<AdminAIModel[]>([]);
    const [loading, setLoading] = useState(false);
    const [editing, setEditing] = useState<Partial<AdminAIModel> | null>(null);
    const [form] = Form.useForm<Partial<AdminAIModel>>();
    const modelType = Form.useWatch("modelType", form);

    const load = async () => {
        setLoading(true);
        try {
            setModels(await fetchAdminModels(token));
        } catch (error) {
            message.error(getErrorMessage(error, "加载模型失败，请稍后重试"));
        } finally {
            setLoading(false);
        }
    };

    useEffect(() => {
        if (token) void load();
    }, [token]);

    const save = async () => {
        let values: Partial<AdminAIModel>;
        try {
            values = await form.validateFields();
        } catch {
            return;
        }
        try {
            JSON.parse(values.capabilities || "{}");
        } catch {
            message.error("能力配置必须是有效的 JSON");
            return;
        }
        try {
            await saveAdminModel(token, { ...values, id: editing?.id });
            message.success("模型已保存");
            setEditing(null);
            await load();
        } catch (error) {
            message.error(getErrorMessage(error, "保存模型失败，请稍后重试"));
        }
    };

    const columns: ProColumns<AdminAIModel>[] = [
        { title: "模型 ID（调用名称）", dataIndex: "modelId", copyable: true },
        { title: "显示名称", dataIndex: "displayName" },
        { title: "类型", dataIndex: "modelType", render: (_, item) => <Tag>{item.modelType}</Tag> },
        { title: "访问限制", dataIndex: "vipOnly", render: (_, item) => item.vipOnly ? <Tag color="gold">仅 VIP</Tag> : <Tag>公开</Tag> },
        { title: "Provider", dataIndex: "provider" },
        { title: "上下文窗口（tokens）", dataIndex: "contextWindowTokens", render: (_, item) => item.modelType === "text" ? item.contextWindowTokens.toLocaleString("zh-CN") : "—" },
        { title: "排序", dataIndex: "sortOrder", width: 80 },
        { title: "状态", dataIndex: "enabled", render: (_, item) => <Switch checked={item.enabled} disabled size="small" /> },
        {
            title: "操作",
            valueType: "option",
            width: 130,
            render: (_, item) => [
                <Button
                    key="edit"
                    type="text"
                    icon={<EditOutlined />}
                    size="small"
                    onClick={() => {
                        setEditing(item);
                        form.resetFields();
                        form.setFieldsValue(item);
                    }}
                >
                    编辑
                </Button>,
                <Button
                    key="delete"
                    type="text"
                    danger
                    icon={<DeleteOutlined />}
                    size="small"
                    onClick={() =>
                        modal.confirm({
                            title: "删除模型",
                            content: `确定删除「${item.modelId}」吗？`,
                            okText: "删除",
                            cancelText: "取消",
                            okButtonProps: { danger: true },
                            onOk: async () => {
                                try {
                                    await deleteAdminModel(token, item.id);
                                    await load();
                                } catch (error) {
                                    message.error(getErrorMessage(error, "删除模型失败，请稍后重试"));
                                    throw error;
                                }
                            },
                        })
                    }
                >
                    删除
                </Button>,
            ],
        },
    ];

    return (
        <section className="admin-page">
            <ProTable<AdminAIModel>
                rowKey="id"
                loading={loading}
                columns={columns}
                dataSource={models}
                search={false}
                defaultSize="small"
                scroll={{ x: 1100 }}
                cardProps={{ variant: "borderless" }}
                headerTitle={<Space><span>全局模型</span><Tag>{models.length} 个</Tag></Space>}
                toolBarRender={() => [
                    <Button key="refresh" icon={<ReloadOutlined />} onClick={() => void load()}>
                        刷新
                    </Button>,
                    <Button
                        key="add"
                        type="primary"
                        icon={<PlusOutlined />}
                        onClick={() => {
                            setEditing(emptyModel);
                            form.resetFields();
                            form.setFieldsValue(emptyModel);
                        }}
                    >
                        新增模型
                    </Button>,
                ]}
            />
            <Modal title={editing?.id ? "编辑模型" : "新增模型"} open={!!editing} onCancel={() => setEditing(null)} onOk={() => void save()} okText="保存" cancelText="取消" destroyOnClose>
                <Form form={form} layout="vertical">
                    <Form.Item name="modelId" label="模型 ID（调用名称）" extra="上游请求使用的模型名称，必须唯一；不是数据库主键，需与渠道可用模型一致。" rules={[{ required: true, message: "请输入模型 ID" }]}>
                        <Input />
                    </Form.Item>
                    <Form.Item name="displayName" label="显示名称">
                        <Input />
                    </Form.Item>
                    <Form.Item name="modelType" label="模型类型" rules={[{ required: true, message: "请选择模型类型" }]}>
                        <Select
                            options={[
                                { value: "text", label: "文本" },
                                { value: "image", label: "图片" },
                                { value: "video", label: "视频" },
                                { value: "audio", label: "音频" },
                            ]}
                        />
                    </Form.Item>
                    {modelType === "text" ? (
                        <Form.Item
                            name="contextWindowTokens"
                            label="上下文窗口（tokens）"
                            initialValue={32768}
                            preserve={false}
                            extra="请按上游模型实际支持的上下文容量填写；此值用于 Agent 的上下文预算，不会提升上游模型的真实容量。"
                            rules={[
                                { required: true, message: "请输入上下文窗口" },
                                { type: "integer", min: 4096, message: "上下文窗口必须为不小于 4096 的整数" },
                            ]}
                        >
                            <InputNumber min={4096} step={1} style={{ width: "100%" }} />
                        </Form.Item>
                    ) : null}
                    <Form.Item name="provider" label="Provider">
                        <Input />
                    </Form.Item>
                    <Form.Item name="vipOnly" label="仅 VIP 用户可用" valuePropName="checked"><Switch /></Form.Item>
                    <Space style={{ width: "100%" }} align="start">
                        <Form.Item name="sortOrder" label="排序">
                            <InputNumber min={0} />
                        </Form.Item>
                        <Form.Item name="enabled" label="启用" valuePropName="checked">
                            <Switch />
                        </Form.Item>
                    </Space>
                    <Form.Item name="capabilities" label="Capabilities JSON">
                        <Input.TextArea rows={5} placeholder='{"supportsImage":true}' />
                    </Form.Item>
                </Form>
            </Modal>
        </section>
    );
}
