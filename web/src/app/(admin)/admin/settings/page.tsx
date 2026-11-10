"use client";

import { getErrorMessage } from "@/lib/error-message";
import { CheckCircleOutlined, DeleteOutlined, FormatPainterOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from "@ant-design/icons";
import { json } from "@codemirror/lang-json";
import { App, Button, Card, Col, Drawer, Flex, Form, Input, InputNumber, Modal, Row, Segmented, Select, Space, Switch, Table, Tabs, Tag, Typography } from "antd";
import dynamic from "next/dynamic";
import { useEffect, useMemo, useState } from "react";
import { EditorView } from "@uiw/react-codemirror";

import { ChannelModelSelectorModal } from "@/components/channel-model-selector-modal";
import { modelChannelApiKeyUrls, modelChannelDefaultBaseUrls } from "@/lib/model-channel";
import { fetchAdminSettings, fetchAdminUpstreamUsageStatus, fetchChannelModels, measureAdminStorageProvider, saveAdminPrivateSettings, saveAdminPublicSettings, syncAdminUpstreamUsage, testChannelModel, type AdminModelChannel, type AdminModelCost, type AdminSettings, type AdminStorageProvider, type AdminPrivateSettings, type AdminPublicSettingsParts, type AdminUpstreamUsageStatus } from "@/services/api/admin";
import { useUserStore } from "@/stores/use-user-store";
import { ModelPricingEditor } from "./components/model-pricing-editor";
import { LogoLoader } from "@/components/logo-loader";
import { modelPriceError } from "@/lib/model-pricing";

const CodeMirror = dynamic(() => import("@uiw/react-codemirror"), { ssr: false });
const jsonEditorTheme = EditorView.theme({
    "&": { backgroundColor: "var(--ant-color-bg-container)", color: "var(--ant-color-text)" },
    ".cm-content": { caretColor: "var(--ant-color-text)", padding: "12px 0" },
    ".cm-line": { padding: "0 18px" },
    ".cm-gutters": { backgroundColor: "var(--ant-color-fill-quaternary)", borderRight: "1px solid var(--ant-color-border)", color: "var(--ant-color-text-tertiary)" },
    ".cm-activeLine": { backgroundColor: "var(--ant-color-fill-quaternary)" },
    ".cm-activeLineGutter": { backgroundColor: "var(--ant-color-fill-quaternary)", color: "var(--ant-color-text)" },
    ".cm-cursor": { borderLeftColor: "var(--ant-color-text)" },
    ".cm-selectionBackground, &.cm-focused .cm-selectionBackground": { backgroundColor: "var(--ant-control-item-bg-active)" },
    ".cm-foldPlaceholder": { backgroundColor: "var(--ant-color-fill-quaternary)", border: "1px solid var(--ant-color-border)", color: "var(--ant-color-text-tertiary)" },
    "&.cm-focused": { outline: "2px solid var(--ant-color-primary)", outlineOffset: "-2px" },
});

const emptySettings: AdminSettings = {
    public: {
        modelChannel: {
            availableModels: [],
            modelCosts: [],
            channels: [],
            defaultModel: "",
            defaultImageModel: "",
            defaultVideoModel: "",
            defaultTextModel: "",
            systemPrompt: "",
            systemPrompts: { image: "", video: "", text: "", workflow: "", workflowAgent: "" },
            allowCustomChannel: true,
            allowUserRemoteChannel: true,
			defaultAudioModel: "",
        },

        auth: { allowRegister: true },
        storage: { mode: "local_indexeddb" },
    },
    private: {
        channels: [],
        usageReport: { enabled: false, dailyEnabled: true, thresholdAlertsEnabled: true, webhookUrl: "", dailyCron: "0 9 * * *", syncCron: "*/10 * * * *", overlapMinutes: 10 },
        promptSync: { enabled: true, cron: "0 0 * * *" },
        aiLog: { localDirectReportEnabled: false, cleanup: { enabled: false, retentionDays: 14, cron: "0 3 * * *" } },
        storage: { mode: "local_indexeddb", providers: [], roundRobinCursor: 0, capacityCheck: { enabled: false, cron: "0 */6 * * *" }, capacityLimitBytes: 9 * 1024 * 1024 * 1024 },
    },
};
const emptyChannel: AdminModelChannel = { id: "", protocol: "openai", name: "", baseUrl: modelChannelDefaultBaseUrls.openai, apiKey: "", models: [], weight: 1, timeout: 600, enabled: true, remark: "", textApiMode: "chat-completions" };
const emptyS3StorageProvider: AdminStorageProvider = {
    id: "",
    name: "",
    type: "s3",
    endpoint: "",
    region: "auto",
    bucket: "",
    accessKeyId: "",
    secretAccessKey: "",
    publicBaseUrl: "",
    pathPrefix: "canvas",
    username: "",
    password: "",
    weight: 1,
    enabled: true,
    ownerUserId: "",
    capacityBytes: 0,
    capacityCheckedAt: "",
    capacityExceeded: false,
};
const emptyWebDAVStorageProvider: AdminStorageProvider = { ...emptyS3StorageProvider, name: "", type: "webdav", region: "" };

type SettingsTabKey = "public" | "private";
type EditorMode = "visual" | "json";
type PublicGroup = keyof AdminPublicSettingsParts;
	const publicGroupLabels: Record<PublicGroup, string> = { models: "模型与默认值", pricing: "模型算力点", prompts: "系统提示词", access: "访问控制" };

export default function AdminSettingsPage() {
    const token = useUserStore((state) => state.token);
    const { message } = App.useApp();
    const [form] = Form.useForm<AdminSettings>();
    const [activeTab, setActiveTab] = useState<SettingsTabKey>("public");
    const [editorMode, setEditorMode] = useState<EditorMode>("visual");
    const [jsonText, setJsonText] = useState("");
    const [channels, setChannels] = useState<AdminModelChannel[]>([]);
    const [channelForm] = Form.useForm<AdminModelChannel>();
    const [editingChannelIndex, setEditingChannelIndex] = useState<number | null>(null);
    const [isChannelDrawerOpen, setIsChannelDrawerOpen] = useState(false);
    const [testChannelIndex, setTestChannelIndex] = useState<number | null>(null);
    const [testKeyword, setTestKeyword] = useState("");
    const [selectedTestModels, setSelectedTestModels] = useState<string[]>([]);
    const [testingModels, setTestingModels] = useState<string[]>([]);
    const [testResults, setTestResults] = useState<Record<string, { status: "success" | "error"; duration?: string; message: string }>>({});
    const [isModelSelectorOpen, setIsModelSelectorOpen] = useState(false);
    const [isLoading, setIsLoading] = useState(false);
    const [isSaving, setIsSaving] = useState(false);
    const [usageStatus, setUsageStatus] = useState<AdminUpstreamUsageStatus | null>(null);
    const [isUsageLoading, setIsUsageLoading] = useState(false);
    const [isUsageSyncing, setIsUsageSyncing] = useState(false);
    const [activePublicGroup, setActivePublicGroup] = useState<PublicGroup>("models");
    const [savingPublic, setSavingPublic] = useState<Partial<Record<PublicGroup, boolean>>>({});
    const [measuringProviderIndex, setMeasuringProviderIndex] = useState<number | null>(null);
    const [modelCosts, setModelCosts] = useState<AdminModelCost[]>([]);
    const [knownModels, setKnownModels] = useState<string[]>([]);
    const publicModels = Form.useWatch(["public", "modelChannel", "availableModels"], form) || [];
	const publicAudioModels = publicModels.filter((model) => /audio|tts|speech|voice|music|sound|suno|wav/i.test(model));
    const storageProviders = Form.useWatch(["private", "storage", "providers"], form) || [];
    const channelProtocol = Form.useWatch("protocol", channelForm);
    const seedAudioChannel = channelProtocol === "volcengine-speech" || channelProtocol === "kuaizi";
    const selectedChannelModels: string[] = Form.useWatch("models", channelForm) || [];
    const channelApiKeyUrl = channelProtocol ? modelChannelApiKeyUrls[channelProtocol] : undefined;
    const channelModels = useMemo(() => collectChannelModels(channels), [channels]);
    const channelTableData = useMemo(() => channels.map((channel, index) => ({ ...channel, _index: index, _rowKey: `${index}-${channel.name}-${channel.baseUrl}` })), [channels]);
    const activeMode = activeTab === "public" ? "visual" : editorMode;
    const jsonError = activeMode === "json" ? getJsonError(jsonText) : "";

    const loadSettings = async () => {
        if (!token) return;
        setIsLoading(true);
        try {
            const data = normalizeSettings(await fetchAdminSettings(token));
            form.setFieldsValue(data);
            setChannels(data.private.channels);
            setModelCosts(data.public.modelChannel.modelCosts);
            setKnownModels(collectKnownModels(data));
            setJsonText(JSON.stringify(data.private, null, 2));
        } catch (error) {
            message.error(getErrorMessage(error, "读取设置失败"));
        } finally {
            setIsLoading(false);
        }
    };

    useEffect(() => {
        void loadSettings();
    }, [token]);

    const loadUsageStatus = async () => {
        if (!token) return;
        setIsUsageLoading(true);
        try {
            setUsageStatus(await fetchAdminUpstreamUsageStatus(token));
        } catch (error) {
            message.error(getErrorMessage(error, "读取上游同步状态失败"));
        } finally {
            setIsUsageLoading(false);
        }
    };

    const syncUpstreamUsageNow = async () => {
        if (!token) return;
        setIsUsageSyncing(true);
        try {
            await syncAdminUpstreamUsage(token);
            message.success("上游消耗同步完成");
            await loadUsageStatus();
        } catch (error) {
            message.error(getErrorMessage(error, "上游消耗同步失败"));
            await loadUsageStatus();
        } finally {
            setIsUsageSyncing(false);
        }
    };

    const changeTab = (nextTab: SettingsTabKey) => {
        setActiveTab(nextTab);
    };

    const savePublicGroup = async (group: PublicGroup) => {
        if (!token) return;
        const values = normalizePublicSetting(form.getFieldValue("public"));
        const channel = values.modelChannel;
        if (group === "pricing") {
            for (const price of modelCosts) {
                const error = modelPriceError(price);
                if (error) { message.error(`${price.model}：${error}`); return; }
            }
        }
        setSavingPublic((current) => ({ ...current, [group]: true }));
        try {
            switch (group) {
                case "models": {
					const saved = await saveAdminPublicSettings(token, group, { availableModels: channel.availableModels, defaultModel: channel.defaultModel, defaultImageModel: channel.defaultImageModel, defaultVideoModel: channel.defaultVideoModel, defaultTextModel: channel.defaultTextModel, defaultAudioModel: channel.defaultAudioModel });
                    form.setFieldsValue({ public: { modelChannel: saved } });
                    break;
				}
                case "pricing": {
                    const saved = await saveAdminPublicSettings(token, group, modelCosts);
                    form.setFieldValue(["public", "modelChannel", "modelCosts"], saved);
                    setModelCosts(saved);
                    break;
                }
                case "prompts": {
                    const saved = await saveAdminPublicSettings(token, group, channel.systemPrompts);
                    form.setFieldsValue({ public: { modelChannel: { systemPrompts: saved } } });
                    break;
                }
                case "access": {
                    const saved = await saveAdminPublicSettings(token, group, { allowRegister: values.auth.allowRegister, allowCustomChannel: channel.allowCustomChannel });
                    form.setFieldsValue({ public: { auth: { allowRegister: saved.allowRegister }, modelChannel: { allowCustomChannel: saved.allowCustomChannel } } });
                    break;
                }
            }
            message.success(`${publicGroupLabels[group]}已保存`);
        } catch (error) {
            message.error(getErrorMessage(error, "保存失败"));
        } finally {
            setSavingPublic((current) => ({ ...current, [group]: false }));
        }
    };

    const savePrivateSettings = async () => {
        if (!token) return;
        const values = editorMode === "json" ? parsePrivateJson(jsonText) : normalizePrivateSetting(form.getFieldValue("private"));
        if (!values) { message.error("私有配置 JSON 格式不正确"); return; }
        setIsSaving(true);
        try {
            const saved = mergeChannelApiKeys(values.channels, await saveAdminPrivateSettings(token, values));
            form.setFieldsValue({ private: saved });
            setChannels(saved.channels);
            rememberModels(collectChannelModels(saved.channels));
            setJsonText(JSON.stringify(saved, null, 2));
            message.success("私有配置已保存");
        } catch (error) {
            message.error(getErrorMessage(error, "保存失败"));
        } finally {
            setIsSaving(false);
        }
    };

    const toggleMode = (nextMode: EditorMode) => {
        if (nextMode === "json") {
            setJsonText(JSON.stringify(normalizePrivateSetting(form.getFieldValue(["private"])), null, 2));
        } else {
            const parsed = parsePrivateJson(jsonText);
            if (!parsed) {
                message.error("私有配置 JSON 格式不正确");
                return;
            }
            form.setFieldsValue({ private: parsed });
            setChannels(parsed.channels);
            rememberKnownModels(normalizeSettings(form.getFieldsValue(true)));
        }
        setEditorMode(nextMode);
    };

    const formatJson = () => {
        const parsed = parsePrivateJson(jsonText);
        if (!parsed) {
            message.error("私有配置 JSON 格式不正确");
            return;
        }
        setJsonText(JSON.stringify(parsed, null, 2));
    };

    const openChannelDrawer = (index: number | null) => {
        setEditingChannelIndex(index);
        setIsChannelDrawerOpen(true);
        const channel = index === null ? emptyChannel : normalizeChannel(channels[index]);
        channelForm.setFieldsValue(channel);
        rememberModels(channel.models);
    };

    const closeChannelDrawer = () => {
        setIsChannelDrawerOpen(false);
        setEditingChannelIndex(null);
        channelForm.resetFields();
    };

    const saveChannel = async () => {
        const channel = normalizeChannel(await channelForm.validateFields());
        rememberModels(channel.models);
        const nextChannels = [...channels];
        if (editingChannelIndex === null) nextChannels.push(channel);
        else nextChannels[editingChannelIndex] = channel;
        await persistChannels(nextChannels);
        closeChannelDrawer();
    };

    const fetchChannelModelList = async () => {
        if (!token) return;
        const channel = channelForm.getFieldsValue();
        if (!channel?.baseUrl) {
            message.warning("请先填写接口地址");
            return;
        }
        if (editingChannelIndex === null && !channel?.apiKey) {
            message.warning("请先填写 API Key");
            return;
        }
        return fetchChannelModels(token, { index: editingChannelIndex ?? undefined, channel: normalizeChannel(channel) });
    };

    const openChannelModelSelector = () => setIsModelSelectorOpen(true);

    const closeChannelModelSelector = () => setIsModelSelectorOpen(false);

    const confirmChannelModelSelector = (models: string[]) => {
        updateChannelModels(models);
        rememberModels(models);
        closeChannelModelSelector();
    };

    function updateChannelModels(models: string[]) {
        const channel = normalizeChannel({ ...channelForm.getFieldsValue(true), models });
        channelForm.setFieldValue("models", models);
        channelForm.setFieldValue("modelAliases", channel.modelAliases);
    }

    function rememberModels(models: string[]) {
        setKnownModels((current) => uniqueModels([...current, ...models]));
    }

    function rememberKnownModels(settings: AdminSettings) {
        rememberModels(collectKnownModels(settings));
    }

    const openTestDialog = (index: number) => {
        const channel = normalizeChannel(channels[index]);
        if (!channel.baseUrl || channel.models.length === 0) {
            message.warning("请先填写接口地址和至少一个模型");
            return;
        }
        setTestChannelIndex(index);
        setTestKeyword("");
        setSelectedTestModels([]);
        setTestingModels([]);
        setTestResults({});
    };

    const closeTestDialog = () => {
        setTestChannelIndex(null);
        setTestKeyword("");
        setSelectedTestModels([]);
        setTestingModels([]);
        setTestResults({});
    };

    const testModelOnline = async (model: string) => {
        if (testChannelIndex === null) return;
        if (!token) return;
        const channel = normalizeChannel(channels[testChannelIndex]);
        setTestingModels((current) => [...current, model]);
        try {
            const startedAt = performance.now();
            const result = await testChannelModel(token, { index: testChannelIndex, channel, model });
            setTestResults((current) => ({ ...current, [model]: { status: "success", duration: `${((performance.now() - startedAt) / 1000).toFixed(2)}s`, message: result } }));
        } catch (error) {
            setTestResults((current) => ({ ...current, [model]: { status: "error", message: getErrorMessage(error, "测试失败") } }));
        } finally {
            setTestingModels((current) => current.filter((item) => item !== model));
        }
    };

    const batchTestModels = async () => {
        for (const model of selectedTestModels) {
            await testModelOnline(model);
        }
    };

    const testChannel = testChannelIndex === null ? null : normalizeChannel(channels[testChannelIndex]);
    const testModels = (testChannel?.models || []).filter((model) => model.toLowerCase().includes(testKeyword.trim().toLowerCase()));

    async function persistChannels(nextChannels: AdminModelChannel[]) {
        if (!token) return;
        const values = normalizePrivateSetting(form.getFieldValue("private"));
        const saved = mergeChannelApiKeys(nextChannels, await saveAdminPrivateSettings(token, { ...values, channels: nextChannels }));
        setChannels(saved.channels);
        rememberModels(collectChannelModels(saved.channels));
        form.setFieldsValue({ private: saved });
        setJsonText(JSON.stringify(saved, null, 2));
        message.success("已保存");
    }

    async function measureStorageProviderAt(index: number) {
        if (!token) return;
        const provider = normalizeStorageProvider(form.getFieldValue(["private", "storage", "providers", index]));
        setMeasuringProviderIndex(index);
        try {
            const result = await measureAdminStorageProvider(token, { index, provider });
            const next = normalizeSettings(await fetchAdminSettings(token));
            form.setFieldsValue({ private: next.private });
            setJsonText(JSON.stringify(next.private, null, 2));
            message.success(`容量统计完成：${formatStorageBytes(result.bytes)}${result.overLimit ? "，已达到上限并禁用" : ""}`);
        } catch (error) {
            message.error(getErrorMessage(error, "容量统计失败"));
        } finally {
            setMeasuringProviderIndex(null);
        }
    }

    return (
        <section className="admin-page">
            <Flex vertical gap={16}>
                <Card variant="borderless">
                    <Flex justify="space-between" align="center" gap={16} wrap>
                        <Tabs
                            style={{ minWidth: 0, maxWidth: "100%", flex: "1 1 360px" }}
                            activeKey={activeTab}
                            onChange={(key) => changeTab(key as SettingsTabKey)}
                            items={[
                                { key: "public", label: "公开配置" },
                                { key: "private", label: "私有配置（不会对外暴露）" },
                            ]}
                        />
                        <Space wrap size={8}>
                            <Button icon={<ReloadOutlined />} loading={isLoading} onClick={() => void loadSettings()}>
                                刷新
                            </Button>
                            {activeTab === "private" ? <Button type="primary" icon={<SaveOutlined />} loading={isSaving} onClick={() => void savePrivateSettings()}>
                                保存私有配置
                            </Button> : null}
                        </Space>
                    </Flex>
                </Card>

                <Card variant="borderless">
                    <Flex justify="space-between" align="center" gap={16} wrap style={{ marginBottom: 16 }}>
                        {activeTab === "private" ? <Segmented
                            value={editorMode}
                            onChange={(value) => toggleMode(value as EditorMode)}
                            options={[
                                { label: "可视化编辑", value: "visual" },
                                { label: "手动编辑 JSON", value: "json" },
                            ]}
                        /> : <Typography.Text type="secondary">各组独立保存，只提交当前组；其他组未保存的修改会保留。</Typography.Text>}
                        {activeMode === "json" ? (
                            <Space wrap size={8}>
                                {jsonError ? (
                                    <Tag color="error">{jsonError}</Tag>
                                ) : (
                                    <Tag color="success" icon={<CheckCircleOutlined />}>
                                        JSON 格式正确
                                    </Tag>
                                )}
                                <Button icon={<FormatPainterOutlined />} onClick={formatJson}>
                                    格式化
                                </Button>
                            </Space>
                        ) : (
                            activeTab === "private" ? <Typography.Text type="secondary">这些配置只会在后台保存</Typography.Text> : null
                        )}
                    </Flex>

                    {activeTab === "public" ? (
                        <Form form={form} layout="vertical" initialValues={emptySettings} requiredMark={false} disabled={Boolean(savingPublic[activePublicGroup])}>
                            <Tabs className="admin-settings-tabs" activeKey={activePublicGroup} onChange={(key) => setActivePublicGroup(key as PublicGroup)} tabBarExtraContent={<Button type="primary" icon={<SaveOutlined />} loading={savingPublic[activePublicGroup]} disabled={isLoading} onClick={() => void savePublicGroup(activePublicGroup)}>保存{publicGroupLabels[activePublicGroup]}</Button>} items={[
								{ key: "models", label: "模型与默认值", children: <Row gutter={16}>
									<Col span={24}><Form.Item name={["public", "modelChannel", "availableModels"]} label="公开模型列表" extra="选项来自已启用的私有渠道；实际调用还需在模型管理中启用模型。"><Select mode="multiple" placeholder="请选择模型" options={channelModels.map((item) => ({ label: item, value: item }))} /></Form.Item></Col>
									<Col span={24}><Typography.Paragraph type="secondary">下方模型作为系统默认值；已有个人选择不被覆盖。</Typography.Paragraph></Col>
									{([{ key: "defaultModel", label: "默认模型" }, { key: "defaultImageModel", label: "默认图片模型" }, { key: "defaultVideoModel", label: "默认视频模型" }, { key: "defaultTextModel", label: "默认文本模型" }] as const).map(({ key, label }) => <Col key={key} xs={24} md={12}><Form.Item name={["public", "modelChannel", key]} label={label}><Select showSearch allowClear options={publicModels.map((item) => ({ label: item, value: item }))} /></Form.Item></Col>)}
									<Col xs={24} md={12}><Form.Item name={["public", "modelChannel", "defaultAudioModel"]} label="默认音频模型" extra="只指定公共回退模型；音色、格式和语速仍由用户或节点设置。"><Select showSearch allowClear options={publicAudioModels.map((item) => ({ label: item, value: item }))} /></Form.Item></Col>
								</Row> },
                                { key: "pricing", label: "模型算力点", children: <ModelPricingEditor models={uniqueModels([...publicModels, ...channelModels])} value={modelCosts} onChange={(next) => {
                                    form.setFieldValue(["public", "modelChannel", "modelCosts"], next);
                                    setModelCosts(next);
                                }} /> },
                                { key: "prompts", label: "系统提示词", children: <Row gutter={16}>
                                    {([{ key: "image", label: "生图系统提示词" }, { key: "video", label: "视频系统提示词" }, { key: "text", label: "文本/问答系统提示词" }, { key: "workflow", label: "工作流运行系统提示词" }, { key: "workflowAgent", label: "工作流创建 Agent 系统提示词" }] as const).map(({ key, label }) => <Col key={key} xs={24} md={key === "workflowAgent" ? 24 : 12}>
                                        <Form.Item name={["public", "modelChannel", "systemPrompts", key]} label={label}>
                                            <Input.TextArea autoSize={{ minRows: 4, maxRows: 14 }} placeholder="留空使用系统默认提示词" />
                                        </Form.Item>
                                    </Col>)}
                                </Row> },
                                { key: "access", label: "访问控制", children: <>
                                    <Form.Item name={["public", "auth", "allowRegister"]} label="允许用户注册" extra="关闭后隐藏注册入口，注册接口也会拒绝新用户创建。" valuePropName="checked">
                                        <Switch />
                                    </Form.Item>
                                    <Form.Item name={["public", "modelChannel", "allowCustomChannel"]} label="自定义渠道偏好" extra="保留本地渠道偏好开关；不会绕过登录账号的全局模型校验和后台私有渠道。" valuePropName="checked">
                                        <Switch />
                                    </Form.Item>
                                    <Typography.Paragraph type="secondary">登录账号统一使用后台私有渠道；对象存储由服务端环境变量配置，不能在公开配置中设置密钥。</Typography.Paragraph>
                                </> },
                            ]} />
                        </Form>
                    ) : activeMode === "visual" ? (
                        <Form form={form} layout="vertical" initialValues={emptySettings} requiredMark={false}>
                            <Flex vertical gap={12}>
                                <Card size="small" title="提示词定时同步">
                                    <Row gutter={16} align="middle">
                                        <Col xs={24} md={8}>
                                            <Form.Item name={["private", "promptSync", "enabled"]} label="开启定时同步" valuePropName="checked">
                                                <Switch />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={16}>
                                            <Form.Item name={["private", "promptSync", "cron"]} label="Cron 表达式" extra="默认每天 0 点同步内置 GitHub 远程提示词源">
                                                <Input placeholder="0 0 * * *" />
                                            </Form.Item>
                                        </Col>
                                    </Row>
                                </Card>
                                <Card size="small" title="AI 调用日志">
                                    <Row gutter={16}>
                                        <Col xs={24} md={6}>
                                            <Form.Item name={["private", "aiLog", "localDirectReportEnabled"]} label="本地直连日志上报" valuePropName="checked" extra="关闭后本地直连不上报；云端渠道仍默认记录。">
                                                <Switch />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={6}>
                                            <Form.Item name={["private", "aiLog", "cleanup", "enabled"]} label="开启自动清理" valuePropName="checked" extra="日志保存在 PostgreSQL，按创建时间清理过期记录。">
                                                <Switch />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={6}>
                                            <Form.Item name={["private", "aiLog", "cleanup", "retentionDays"]} label="保留天数" extra="默认保留 14 天，超过后定时删除对应日志记录。">
                                                <InputNumber min={1} precision={0} style={{ width: "100%" }} />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={6}>
                                            <Form.Item name={["private", "aiLog", "cleanup", "cron"]} label="清理 Cron">
                                                <Input placeholder="0 3 * * *" />
                                            </Form.Item>
                                        </Col>
                                    </Row>
                                </Card>
                                <Card size="small" title="消耗报告与上游同步">
                                    <Row gutter={16}>
                                        <Col xs={24} md={6}>
                                            <Form.Item name={["private", "usageReport", "enabled"]} label="启用上游用量功能" valuePropName="checked">
                                                <Switch />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={18}>
                                            <Form.Item name={["private", "usageReport", "webhookUrl"]} label="Webhook URL">
                                                <Input.Password visibilityToggle placeholder="https://..." />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={12}>
                                            <Form.Item name={["private", "usageReport", "syncCron"]} label="上游同步 Cron" extra="默认每 10 分钟同步，复用对应渠道 API Key。">
                                                <Input placeholder="*/10 * * * *" />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={12}>
                                            <Form.Item name={["private", "usageReport", "dailyCron"]} label="日报 Cron" extra="按 Asia/Shanghai 时区执行，默认每天 09:00。">
                                                <Input placeholder="0 9 * * *" />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={6}>
                                            <Form.Item name={["private", "usageReport", "dailyEnabled"]} label="发送每日汇总" valuePropName="checked">
                                                <Switch />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={6}>
                                            <Form.Item name={["private", "usageReport", "thresholdAlertsEnabled"]} label="发送阈值告警" valuePropName="checked">
                                                <Switch />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={12}>
                                            <Form.Item name={["private", "usageReport", "overlapMinutes"]} label="默认同步重叠分钟" extra="渠道可单独覆盖，范围 1–1440 分钟。">
                                                <InputNumber min={1} max={1440} precision={0} style={{ width: "100%" }} />
                                            </Form.Item>
                                        </Col>
                                        <Col span={24}>
                                            <Space wrap>
                                                <Button loading={isUsageSyncing} onClick={() => void syncUpstreamUsageNow()}>立即同步</Button>
                                                <Button loading={isUsageLoading} onClick={() => void loadUsageStatus()}>查看同步状态</Button>
                                            </Space>
                                            <Typography.Paragraph type="secondary" style={{ margin: "8px 0 0" }}>
                                                同步读取已保存的渠道配置；启用渠道的上游统计后，请先保存设置再同步。这里只展示 new-api 原始 quota，不换算货币金额。
                                            </Typography.Paragraph>
                                            {usageStatus ? <Table size="small" pagination={false} rowKey="channelId" style={{ marginTop: 12 }} dataSource={usageStatus.states.map((state) => ({ ...state, channelName: channels.find((channel) => channel.id === state.channelId)?.name || state.channelId }))} columns={[
                                                { title: "渠道", dataIndex: "channelName" },
                                                { title: "最近成功", dataIndex: "lastSuccess", render: (value: number) => value ? new Date(value * 1000).toLocaleString("zh-CN") : "尚无成功同步" },
                                                { title: "最近错误", dataIndex: "lastError", render: (value: string) => value || "—" },
                                            ]} /> : null}
                                            {usageStatus ? <>
                                                <Typography.Title level={5} style={{ marginTop: 16 }}>近两天上游记录（{usageStatus.logs.length}）</Typography.Title>
                                                <Table size="small" pagination={{ pageSize: 10 }} rowKey="id" dataSource={usageStatus.logs} locale={{ emptyText: "近两天没有同步到上游消费记录" }} columns={[
                                                    { title: "时间", dataIndex: "createdAt", width: 180, render: (value: number) => new Date(value * 1000).toLocaleString("zh-CN") },
                                                    { title: "渠道", dataIndex: "channelName", width: 140 },
                                                    { title: "模型", dataIndex: "modelName", width: 180 },
                                                    { title: "消耗 quota", dataIndex: "quota", width: 120, align: "right", render: (value: number) => value.toLocaleString("zh-CN") },
                                                    { title: "记录内容", dataIndex: "content", ellipsis: true },
                                                ]} />
                                            </> : null}
                                        </Col>
                                        <Col span={24}>
                                            <Typography.Text type="secondary">渠道的上游统计需在编辑渠道时单独开启并设置每日 quota 阈值。new-api 返回值按原始 quota 展示，不换算币种。</Typography.Text>
                                        </Col>
                                    </Row>
                                </Card>
                                <Card size="small" title="数据存储">
                                    <Typography.Text type="secondary">对象存储由服务端环境变量统一配置。Access Key 和 Secret Key 不会下发到浏览器，普通用户和管理员均不能在页面中修改 S3/WebDAV Provider。</Typography.Text>
                                </Card>
                                <Button type="primary" icon={<PlusOutlined />} onClick={() => openChannelDrawer(null)}>
                                    新增渠道
                                </Button>
                                <Table
                                    rowKey="_rowKey"
                                    size="small"
                                    scroll={{ x: 1100 }}
                                    pagination={false}
                                    dataSource={channelTableData}
                                    columns={[
                                        { title: "名称", dataIndex: "name", render: (value) => value || "未命名渠道" },
                                        { title: "协议", dataIndex: "protocol", width: 96, render: (value) => <Tag>{value || "openai"}</Tag> },
                                        { title: "状态", dataIndex: "enabled", width: 96, render: (value) => <Tag color={value ? "success" : "default"}>{value ? "已启用" : "已停用"}</Tag> },
                                        {
                                            title: "模型",
                                            dataIndex: "models",
                                            render: (value: string[]) => (
                                                <Typography.Text ellipsis style={{ maxWidth: 360 }}>
                                                    {modelSummary(value || [])}
                                                </Typography.Text>
                                            ),
                                        },
                                        { title: "权重", dataIndex: "weight", width: 88 },
                                        { title: "超时", dataIndex: "timeout", width: 96, render: (value) => `${value || 600}s` },
                                        {
                                            title: "操作",
                                            key: "actions",
                                            width: 220,
                                            align: "right",
                                            render: (_, item) => (
                                                <Space size={4}>
                                                    <Button size="small" onClick={() => openTestDialog(item._index)}>
                                                        测试
                                                    </Button>
                                                    <Button size="small" onClick={() => openChannelDrawer(item._index)}>
                                                        编辑
                                                    </Button>
                                                    <Button
                                                        danger
                                                        size="small"
                                                        icon={<DeleteOutlined />}
                                                        aria-label="删除渠道"
                                                        onClick={() => {
                                                            const nextChannels = [...channels];
                                                            nextChannels.splice(item._index, 1);
                                                            void persistChannels(nextChannels);
                                                        }}
                                                    />
                                                </Space>
                                            ),
                                        },
                                    ]}
                                />
                            </Flex>
                        </Form>
                    ) : (
                        <div style={{ overflow: "hidden", border: "1px solid var(--ant-color-border)", borderRadius: 6 }}>
                            <CodeMirror
                                value={jsonText}
                                height="520px"
                                extensions={[json(), jsonEditorTheme]}
                                basicSetup={{ foldGutter: true, lineNumbers: true, highlightActiveLine: true, highlightActiveLineGutter: true }}
                                theme="none"
                                onChange={setJsonText}
                                style={{ fontSize: 13 }}
                            />
                        </div>
                    )}
                </Card>
                <Drawer
                    title={editingChannelIndex === null ? "新增渠道" : "编辑渠道"}
                    open={isChannelDrawerOpen}
                    size={560}
                    styles={{ wrapper: { maxWidth: "100vw" }, body: { padding: 16 } }}
                    onClose={closeChannelDrawer}
                    extra={
                        <Space>
                            <Button onClick={closeChannelDrawer}>取消</Button>
                            <Button type="primary" onClick={() => void saveChannel()}>
                                保存
                            </Button>
                        </Space>
                    }
                    destroyOnHidden
                >
                    <Form form={channelForm} layout="vertical" requiredMark={false} initialValues={emptyChannel}>
                        <Row gutter={16}>
                            <Col xs={24} sm={12}>
                                <Form.Item name="name" label="渠道名称" rules={[{ required: true, message: "请输入渠道名称" }]}>
                                    <Input />
                                </Form.Item>
                            </Col>
                            <Col xs={24} sm={12}>
                                <Form.Item name="protocol" label="协议">
                                    <Select
                                        options={[
                                            { label: "OpenAI", value: "openai" },
                                            { label: "Gemini", value: "gemini" },
                                            { label: "H32API", value: "h32api" },
                                            { label: "APIMart", value: "apimart" },
                                            { label: "王牌 AI", value: "wangpai" },
                                            { label: "MiMo", value: "mimo" },
                                            { label: "火山引擎豆包语音", value: "volcengine-speech" }, { label: "筷子科技 Seed-Audio", value: "kuaizi" }, { label: "豆包 Seedance", value: "doubao" },
                                            { label: "OpenAI Wan3.0 视频", value: "openai-wan" },
                                            { label: "OpenAI Seedance（metadata.content）", value: "openai-seedance" },
                                            { label: "OpenAI Seedance（平铺格式）", value: "openai-seedance-tun" },
                                        ]}
                                    />
                                </Form.Item>
                            </Col>
                            <Col xs={24} sm={12}>
                                <Form.Item name="textApiMode" label="文本模型接口">
                                    <Select
                                        disabled={seedAudioChannel}
                                        options={[
                                            { label: "Chat Completions", value: "chat-completions" },
                                            { label: "Responses", value: "responses" },
                                        ]}
                                    />
                                </Form.Item>
                            </Col>
                            <Col xs={24} sm={12}>
                                <Form.Item name="weight" label="权重">
                                    <InputNumber min={1} step={1} style={{ width: "100%" }} />
                                </Form.Item>
                            </Col>
                            <Col xs={24} sm={12}>
                                <Form.Item name="timeout" label="请求超时（秒）" extra="用于后台代理请求、模型列表读取和渠道测试">
                                    <InputNumber min={1} step={30} style={{ width: "100%" }} />
                                </Form.Item>
                            </Col>
                            <Col xs={24} sm={12}>
                                <Form.Item name="enabled" label="启用" valuePropName="checked">
                                    <Switch />
                                </Form.Item>
                            </Col>
                            <Col span={24}>
                                <Form.Item
                                    name="baseUrl"
                                    label={
                                        <span className="inline-flex flex-wrap items-center gap-2">
                                            接口地址
                                            {channelApiKeyUrl ? (
                                                <span>
                                                    <Button type="primary" size="small" href={channelApiKeyUrl} target="_blank">
                                                        获取 API Key
                                                    </Button>
                                                </span>
                                            ) : null}
                                        </span>
                                    }
                                    rules={[{ required: true, message: "请输入接口地址" }]}
                                >
                                    <Input />
                                </Form.Item>
                            </Col>
                            <Col span={24}>
                                <Form.Item name="apiKey" label="API Key" rules={editingChannelIndex === null ? [{ required: true, message: "请输入 API Key" }] : []}>
                                    <Input.Password placeholder={editingChannelIndex === null ? "" : "留空则沿用已保存的 API Key"} />
                                </Form.Item>
                            </Col>
                            <Col span={24}>
                                <Form.Item label="渠道可用模型" extra={seedAudioChannel ? "仅支持音频模型 seed-audio-1.0。" : undefined}>
                                    <Space.Compact style={{ width: "100%" }}>
                                        <Form.Item name="models" noStyle rules={seedAudioChannel ? [{ validator: (_, models: string[] = []) => models.every((model) => model === "seed-audio-1.0") ? Promise.resolve() : Promise.reject(new Error("该渠道仅支持 seed-audio-1.0，请移除其他模型")) }] : []}>
                                            <Select mode={seedAudioChannel ? "multiple" : "tags"} maxTagCount="responsive" tokenSeparators={[",", "\n"]} options={(seedAudioChannel ? ["seed-audio-1.0"] : knownModels).map((model) => ({ label: model, value: model }))} onChange={updateChannelModels} />
                                        </Form.Item>
                                        {!seedAudioChannel ? <Button onClick={() => openChannelModelSelector()}>选择模型</Button> : null}
                                    </Space.Compact>
                                </Form.Item>
                            </Col>
                            {selectedChannelModels.map((model) => (
                                <Col key={model} span={24}>
                                    <Form.Item name={["modelAliases", model]} label={`${model} 的平台别名（可选）`} preserve={false}>
                                        <Input placeholder="留空使用上游模型名" />
                                    </Form.Item>
                                </Col>
                            ))}
                            <Col span={24}>
                                <Form.Item name="remark" label="备注">
                                    <Input.TextArea rows={3} />
                                </Form.Item>
                            </Col>
                            <Col xs={24} sm={8}>
                                <Form.Item name={["upstreamUsage", "enabled"]} label="同步上游消耗" valuePropName="checked">
                                    <Switch />
                                </Form.Item>
                            </Col>
                            <Col xs={24} sm={8}>
                                <Form.Item name={["upstreamUsage", "dailyThreshold"]} label="每日 quota 告警阈值">
                                    <InputNumber min={0} precision={0} style={{ width: "100%" }} />
                                </Form.Item>
                            </Col>
                            <Col xs={24} sm={8}>
                                <Form.Item name={["upstreamUsage", "pageSize"]} label="日志分页大小">
                                    <InputNumber min={1} max={1000} precision={0} style={{ width: "100%" }} />
                                </Form.Item>
                            </Col>
                            <Col xs={24} sm={8}>
                                <Form.Item name={["upstreamUsage", "overlapMinutes"]} label="重叠同步分钟">
                                    <InputNumber min={1} max={1440} precision={0} style={{ width: "100%" }} />
                                </Form.Item>
                            </Col>
                        </Row>
                    </Form>
                </Drawer>
                {isModelSelectorOpen ? (
                    <ChannelModelSelectorModal
                        models={channelForm.getFieldValue("models") || []}
                        sourceModels={knownModels}
                        onCancel={closeChannelModelSelector}
                        onConfirm={confirmChannelModelSelector}
                        onFetchModels={fetchChannelModelList}
                        onModelsFetched={rememberModels}
                    />
                ) : null}
                <Modal
                    title={
                        <Space wrap size={4}>
                            {testChannel?.name || "渠道"} 渠道的模型测试<Typography.Text type="secondary">共 {testChannel?.models.length || 0} 个模型</Typography.Text>
                        </Space>
                    }
                    open={testChannelIndex !== null}
                    width={920}
                    onCancel={closeTestDialog}
                    footer={
                        <Space wrap size={8}>
                            <Button onClick={closeTestDialog}>取消</Button>
                            <Button type="primary" disabled={!selectedTestModels.length || testingModels.length > 0} onClick={() => void batchTestModels()}>
                                批量测试 {selectedTestModels.length} 个模型
                            </Button>
                        </Space>
                    }
                    destroyOnHidden
                >
                    <Flex vertical gap={12}>
                        <Typography.Text type="secondary">测试会向选中模型发送最小测试请求，用于确认渠道是否有响应。</Typography.Text>
                        <Input.Search placeholder="搜索模型..." allowClear value={testKeyword} onChange={(event) => setTestKeyword(event.target.value)} />
                        <Table
                            rowKey="model"
                            size="small"
                            pagination={false}
                            scroll={{ x: 720, y: 420 }}
                            dataSource={testModels.map((model) => ({ model }))}
                            rowSelection={{
                                selectedRowKeys: selectedTestModels,
                                onChange: (keys) => setSelectedTestModels(keys.map(String)),
                            }}
                            columns={[
                                { title: "模型名称", dataIndex: "model", render: (value) => <Typography.Text strong>{value}</Typography.Text> },
                                {
                                    title: "状态",
                                    dataIndex: "model",
                                    width: 260,
                                    render: (value) => {
                                        if (testingModels.includes(value)) return <Tag icon={<LogoLoader size={14} />}>测试中</Tag>;
                                        const result = testResults[value];
                                        if (!result) return <Tag>未开始</Tag>;
                                        return result.status === "success" ? (
                                            <Space size={6} wrap>
                                                <Tag color="success">成功</Tag>
                                                <Typography.Text type="secondary">请求时长: {result.duration}</Typography.Text>
                                                {result.message && result.message !== "ok" ? <Typography.Text type="secondary">{result.message}</Typography.Text> : null}
                                            </Space>
                                        ) : (
                                            <Typography.Text type="danger">{result.message}</Typography.Text>
                                        );
                                    },
                                },
                                {
                                    title: "操作",
                                    key: "actions",
                                    width: 120,
                                    align: "right",
                                    render: (_, item) => (
                                        <Button size="small" loading={testingModels.includes(item.model)} onClick={() => void testModelOnline(item.model)}>
                                            测试
                                        </Button>
                                    ),
                                },
                            ]}
                        />
                    </Flex>
                </Modal>
            </Flex>
        </section>
    );
}

function normalizeSettings(settings: Partial<AdminSettings> = {}): AdminSettings {
    const privateSetting = normalizePrivateSetting(settings.private);
    return {
        public: {
            ...normalizePublicSetting(settings.public),
        },
        private: privateSetting,
    };
}

function normalizePublicSetting(setting: Partial<AdminSettings["public"]> = {}): AdminSettings["public"] {
    return {
        ...emptySettings.public,
        modelChannel: {
            ...emptySettings.public.modelChannel,
            ...(setting.modelChannel || {}),
            availableModels: setting.modelChannel?.availableModels || [],
            modelCosts: normalizeModelCosts(setting.modelChannel?.modelCosts || []),
            channels: setting.modelChannel?.channels || [],
            systemPrompts: {
                ...emptySettings.public.modelChannel.systemPrompts,
                image: setting.modelChannel?.systemPrompts?.image || setting.modelChannel?.systemPrompt || "",
                video: setting.modelChannel?.systemPrompts?.video || "",
                text: setting.modelChannel?.systemPrompts?.text || setting.modelChannel?.systemPrompt || "",
                workflow: setting.modelChannel?.systemPrompts?.workflow || "",
                workflowAgent: setting.modelChannel?.systemPrompts?.workflowAgent || "",
            },
        },
        auth: {
            allowRegister: setting.auth?.allowRegister !== false,
        },
        storage: {
            mode: setting.storage?.mode || "local_indexeddb",
        },
    };
}

function normalizeModelCosts(items: AdminModelCost[]) {
    return items.map(({ model, type, reserveCredits, text, image, video, audio }) => ({ model, type, reserveCredits, ...(text ? { text } : {}), ...(image ? { image } : {}), ...(video ? { video } : {}), ...(audio ? { audio } : {}) }));
}

function normalizePrivateSetting(setting: Partial<AdminSettings["private"]> = {}): AdminSettings["private"] {
    return {
        channels: (setting.channels || []).map(normalizeChannel),
        promptSync: {
            enabled: setting.promptSync?.enabled !== false,
            cron: setting.promptSync?.cron || "0 0 * * *",
        },
        aiLog: {
            localDirectReportEnabled: setting.aiLog?.localDirectReportEnabled === true,
            cleanup: {
                enabled: setting.aiLog?.cleanup?.enabled === true,
                retentionDays: Number(setting.aiLog?.cleanup?.retentionDays) || 14,
                cron: setting.aiLog?.cleanup?.cron || "0 3 * * *",
            },
        },
        usageReport: {
            enabled: setting.usageReport?.enabled === true,
            dailyEnabled: setting.usageReport?.dailyEnabled !== false,
            thresholdAlertsEnabled: setting.usageReport?.thresholdAlertsEnabled !== false,
            webhookUrl: setting.usageReport?.webhookUrl || "",
            dailyCron: setting.usageReport?.dailyCron || "0 9 * * *",
            syncCron: setting.usageReport?.syncCron || "*/10 * * * *",
            overlapMinutes: Math.min(1440, Math.max(1, Number(setting.usageReport?.overlapMinutes) || 10)),
        },
        storage: {
            mode: setting.storage?.mode || "local_indexeddb",
            providers: (setting.storage?.providers || []).map(normalizeStorageProvider),
            roundRobinCursor: Number(setting.storage?.roundRobinCursor) || 0,
            capacityCheck: {
                enabled: setting.storage?.capacityCheck?.enabled === true,
                cron: setting.storage?.capacityCheck?.cron || "0 */6 * * *",
            },
            capacityLimitBytes: Number(setting.storage?.capacityLimitBytes) || 9 * 1024 * 1024 * 1024,
        },
    };
}

function normalizeStorageProvider(item: Partial<AdminStorageProvider> = {}): AdminStorageProvider {
    const type = item.type === "webdav" ? "webdav" : "s3";
    return {
        ...(type === "webdav" ? emptyWebDAVStorageProvider : emptyS3StorageProvider),
        ...item,
        id: item.id || "",
        type,
        region: type === "s3" ? item.region || "auto" : "",
        weight: Math.max(1, Number(item.weight) || 1),
        enabled: item.enabled !== false,
        capacityBytes: Number(item.capacityBytes) || 0,
        capacityCheckedAt: item.capacityCheckedAt || "",
        capacityExceeded: item.capacityExceeded === true,
    };
}

function newAdminStorageProvider(type: AdminStorageProvider["type"], providers: AdminStorageProvider[]) {
    const template = type === "webdav" ? emptyWebDAVStorageProvider : emptyS3StorageProvider;
    return {
        ...template,
        enabled: !providers.some((provider) => provider.enabled && provider.type !== type),
    };
}

function normalizeChannel(item: Partial<AdminModelChannel> = {}): AdminModelChannel {
    return {
        id: item.id || "",
        protocol: item.protocol || "openai",
        name: item.name || "",
        baseUrl: item.baseUrl || "",
        apiKey: item.apiKey || "",
        models: item.models || [],
        modelAliases: Object.fromEntries(Object.entries(item.modelAliases || {}).filter(([model, alias]) => item.models?.includes(model) && alias?.trim()).map(([model, alias]) => [model, alias.trim()])),
        weight: Math.max(1, Number(item.weight) || 1),
        timeout: Math.max(1, Number(item.timeout) || 600),
        enabled: item.enabled !== false,
        remark: item.remark || "",
        textApiMode: item.textApiMode === "responses" ? "responses" : "chat-completions",
        upstreamUsage: {
            enabled: item.upstreamUsage?.enabled === true,
            dailyThreshold: Math.max(0, Number(item.upstreamUsage?.dailyThreshold) || 0),
            pageSize: Math.min(1000, Math.max(1, Number(item.upstreamUsage?.pageSize) || 100)),
            ...(item.upstreamUsage?.overlapMinutes ? { overlapMinutes: Math.min(1440, Math.max(1, Number(item.upstreamUsage.overlapMinutes) || 10)) } : {}),
        },
    };
}


function mergeChannelApiKeys(currentChannels: AdminModelChannel[], saved: AdminPrivateSettings): AdminPrivateSettings {
    return {
        ...saved,
        channels: saved.channels.map((item, index) => ({ ...item, apiKey: currentChannels[index]?.apiKey || item.apiKey })),
    };
}

function collectChannelModels(channels: AdminModelChannel[]) {
    return uniqueModels(channels.filter((channel) => channel.enabled).flatMap((channel) => (channel.models || []).map((model) => channel.modelAliases?.[model]?.trim() || model)));
}

function collectKnownModels(settings: AdminSettings) {
    return uniqueModels([...(settings.public.modelChannel.availableModels || []), ...(settings.public.modelChannel.modelCosts || []).map((item) => item.model), ...settings.private.channels.flatMap((channel) => channel.models || [])]);
}

function uniqueModels(models: string[]) {
    return Array.from(new Set(models.filter(Boolean)));
}


function modelSummary(models: string[]) {
    if (!models.length) return "未配置模型";
    const preview = models.slice(0, 3).join(", ");
    return models.length > 3 ? `${models.length} 个模型：${preview}...` : preview;
}

function formatStorageBytes(bytes: number) {
    if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
    const units = ["B", "KB", "MB", "GB", "TB"];
    let value = bytes;
    let index = 0;
    while (value >= 1024 && index < units.length - 1) {
        value /= 1024;
        index += 1;
    }
    return `${value.toFixed(index === 0 ? 0 : 2)} ${units[index]}`;
}

function parsePrivateJson(value: string): AdminSettings["private"] | null {
    try {
        return normalizePrivateSetting(JSON.parse(value) as Partial<AdminSettings["private"]>);
    } catch {
        return null;
    }
}


function getJsonError(value: string) {
    try {
        JSON.parse(value);
        return "";
    } catch (error) {
        console.error("JSON 配置解析失败", error);
        return "JSON 格式不正确，请检查引号、逗号和括号";
    }
}
