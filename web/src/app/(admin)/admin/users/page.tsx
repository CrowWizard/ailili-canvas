"use client";

import { DeleteOutlined, EditOutlined, PlusOutlined, ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import { ProTable, type ProColumns } from "@ant-design/pro-components";
import { App, Avatar, Button, Card, Col, Divider, Flex, Form, Input, InputNumber, Modal, Row, Select, Space, Tag, Tooltip, Typography } from "antd";
import dayjs from "dayjs";
import { useEffect, useState } from "react";

import type { AdminUser } from "@/services/api/admin";
import { cleanupUserFrozenCredits, previewUserFrozenCleanup, sendAdminBillingVerification, type UserFrozenCleanup } from "@/services/api/billing";
import { useUserStore } from "@/stores/use-user-store";
import { useAdminUsers } from "./use-admin-users";

type UserFormValues = Partial<AdminUser> & { password?: string; vipDurationDays?: number };

const roleOptions = [
    { label: "普通用户", value: "user" },
    { label: "管理员", value: "admin" },
];

const statusOptions = [
    { label: "正常", value: "active" },
    { label: "禁用", value: "ban" },
];

export default function AdminUsersPage() {
    const { message } = App.useApp();
    const token = useUserStore((state) => state.token);
    const { users, keyword, page, pageSize, total, isLoading, searchUsers, changePage, changePageSize, resetFilters, refreshUsers, saveUser: saveAdminUser, adjustCredits, deleteUser } = useAdminUsers();
    const [form] = Form.useForm<UserFormValues>();
    const [keywordText, setKeywordText] = useState(keyword);
    const [editingUser, setEditingUser] = useState<Partial<AdminUser> | null>(null);
    const [deletingUser, setDeletingUser] = useState<AdminUser | null>(null);
    const [cleanupUser, setCleanupUser] = useState<AdminUser | null>(null);
    const [cleanupPreview, setCleanupPreview] = useState<UserFrozenCleanup | null>(null);
    const [cleanupCode, setCleanupCode] = useState("");
    const [cleanupBusy, setCleanupBusy] = useState(false);

    const openCleanup = async (user: AdminUser) => {
        setCleanupUser(user);
        setCleanupCode("");
        setCleanupPreview(null);
        setCleanupBusy(true);
        try {
            setCleanupPreview(await previewUserFrozenCleanup(token, user.id));
        } catch (error) {
            message.error(error instanceof Error ? error.message : "读取冻结账单失败");
            setCleanupUser(null);
        } finally {
            setCleanupBusy(false);
        }
    };

    useEffect(() => setKeywordText(keyword), [keyword]);

    useEffect(() => {
        if (editingUser) form.setFieldsValue({ role: "user", status: "active", ...editingUser, password: "", vipDurationDays: undefined });
    }, [editingUser, form]);

    const saveUser = async () => {
        const value = await form.validateFields();
        const userValue = { ...value };
        delete userValue.credits;
        delete userValue.vipDurationDays;
        await saveAdminUser({ ...editingUser, ...userValue, password: value.password || undefined });
        setEditingUser(null);
    };

    const saveCredits = async () => {
        if (!editingUser?.id) return;
        await form.validateFields(["credits"]);
        const updated = await adjustCredits(editingUser.id, form.getFieldValue("credits"));
        setEditingUser(updated);
        form.setFieldsValue(updated);
    };

    const updateVIP = async (payload: { vipDurationDays?: number; clearVip?: boolean }) => {
        if (!editingUser?.id) return;
        const updated = await saveAdminUser({ ...editingUser, ...payload });
        setEditingUser(updated);
        form.setFieldsValue({ ...updated, vipDurationDays: undefined });
    };

    const columns: ProColumns<AdminUser>[] = [
        {
            title: "用户",
            dataIndex: "username",
            width: 260,
            render: (_, item) => (
                <Flex align="center" gap={10} style={{ minWidth: 0 }}>
                    <Avatar src={item.avatarUrl || undefined}>{(item.displayName || item.username || "U").slice(0, 1).toUpperCase()}</Avatar>
                    <Flex vertical style={{ minWidth: 0 }}>
                        <Typography.Text strong ellipsis>{item.displayName || item.username}</Typography.Text>
                        <Typography.Text type="secondary" ellipsis>{item.username}</Typography.Text>
                    </Flex>
                </Flex>
            ),
        },
        {
            title: "角色",
            dataIndex: "role",
            width: 100,
            render: (_, item) => <Tag color={item.role === "admin" ? "gold" : "default"}>{item.role === "admin" ? "管理员" : "用户"}</Tag>,
        },
        {
            title: "状态",
            dataIndex: "status",
            width: 90,
            render: (_, item) => <Tag color={item.status === "ban" ? "red" : "green"}>{item.status === "ban" ? "禁用" : "正常"}</Tag>,
        },
        {
            title: "算力点",
            dataIndex: "credits",
            width: 180,
            render: (_, item) => <Space direction="vertical" size={0}><Typography.Text>总额 {item.credits}</Typography.Text><Typography.Text type="secondary">冻结 {item.frozenCredits ?? 0} · 可用 {item.credits - (item.frozenCredits ?? 0)}</Typography.Text></Space>,
        },
        {
            title: "VIP 到期",
            dataIndex: "vipExpiresAt",
            width: 180,
            render: (_, item) => item.vipExpiresAt && dayjs(item.vipExpiresAt).isAfter(dayjs()) ? <Tag color="gold">{dayjs(item.vipExpiresAt).format("YYYY-MM-DD HH:mm")}</Tag> : <Typography.Text type="secondary">普通用户</Typography.Text>,
        },

        {
            title: "手机号",
            dataIndex: "phone",
            width: 140,
            render: (_, item) => <Typography.Text>{item.phone || "-"}</Typography.Text>,
        },
        {
            title: "注册时间",
            dataIndex: "createdAt",
            width: 180,
            render: (_, item) => <Typography.Text type="secondary">{item.createdAt ? dayjs(item.createdAt).format("YYYY-MM-DD HH:mm:ss") : "-"}</Typography.Text>,
        },
        {
            title: "最近登录",
            dataIndex: "lastLoginAt",
            width: 180,
            render: (_, item) => <Typography.Text type="secondary">{item.lastLoginAt ? dayjs(item.lastLoginAt).format("YYYY-MM-DD HH:mm:ss") : item.createdAt ? dayjs(item.createdAt).format("YYYY-MM-DD HH:mm:ss") : "-"}</Typography.Text>,
        },
        {
            title: "邀请人",
            dataIndex: "inviterId",
            width: 180,
            render: (_, item) => <Typography.Text type="secondary">{item.inviterUsername || "-"}</Typography.Text>,
        },
        {
            title: "操作",
            key: "actions",
            width: 250,
            align: "right",
            render: (_, item) => (
                <Space size={4}>
                    <Tooltip title="编辑">
                        <Button type="text" size="small" aria-label="编辑用户" icon={<EditOutlined />} onClick={() => setEditingUser(item)} />
                    </Tooltip>
                    <Tooltip title="批量清理该用户冻结算力点">
                        <Button type="text" size="small" aria-label="批量清理冻结算力点" onClick={() => void openCleanup(item)}>批量清理</Button>
                    </Tooltip>
                    <Tooltip title="删除">
                        <Button danger type="text" size="small" aria-label="删除用户" icon={<DeleteOutlined />} onClick={() => setDeletingUser(item)} />
                    </Tooltip>
                </Space>
            ),
        },
    ];

    return (
        <section className="admin-page">
            <Flex vertical gap={16}>
                <Card variant="borderless" className="admin-query">
                    <Form layout="vertical">
                        <Row gutter={16} align="bottom">
                            <Col xs={24} md={12} xl={8}>
                                <Form.Item label="关键词">
                                    <Input.Search
                                        value={keywordText}
                                        placeholder="搜索用户名、昵称或邮箱"
                                        allowClear
                                        enterButton={<SearchOutlined aria-label="搜索用户" />}
                                        onSearch={() => searchUsers(keywordText)}
                                        onChange={(event) => setKeywordText(event.target.value)}
                                    />
                                </Form.Item>
                            </Col>
                            <Col>
                                <Form.Item>
                                    <Space>
                                        <Button onClick={() => { setKeywordText(""); resetFilters(); }}>重置</Button>
                                        <Button type="primary" icon={<ReloadOutlined />} onClick={() => searchUsers(keywordText)}>查询</Button>
                                    </Space>
                                </Form.Item>
                            </Col>
                        </Row>
                    </Form>
                </Card>
                <ProTable<AdminUser>
                    rowKey="id"
                    columns={columns}
                    dataSource={users}
                    loading={isLoading}
                    search={false}
                    defaultSize="small"
                    tableLayout="fixed"
                    scroll={{ x: 1350 }}
                    cardProps={{ variant: "borderless" }}
                    headerTitle={<Space><Typography.Text strong>用户列表</Typography.Text><Tag>{total} 人</Tag></Space>}
                    options={{ density: true, setting: true, reload: () => void refreshUsers() }}
                    toolBarRender={() => [
                        <Button key="add" type="primary" icon={<PlusOutlined />} onClick={() => setEditingUser({ role: "user", status: "active" })}>新增</Button>,
                    ]}
                    pagination={{
                        current: page,
                        pageSize,
                        total,
                        showSizeChanger: true,
                        pageSizeOptions: [10, 20, 50, 100],
                        showTotal: (value) => `共 ${value} 人`,
                        onChange: (nextPage, nextPageSize) => (nextPageSize !== pageSize ? changePageSize(nextPageSize) : changePage(nextPage)),
                    }}
                />
            </Flex>

            <Modal title={editingUser?.id ? "编辑用户" : "新增用户"} open={Boolean(editingUser)} width={680} onCancel={() => setEditingUser(null)} onOk={() => void saveUser()} okText="保存" cancelText="取消" destroyOnHidden>
                <Form form={form} layout="vertical" requiredMark={false}>
                    <Typography.Text strong>基础信息</Typography.Text>
                    <Row gutter={14}>
                        <Col xs={24} sm={12}>
                            <Form.Item name="username" label="用户名" rules={[{ required: true, message: "请输入用户名" }]}><Input /></Form.Item>
                        </Col>
                        <Col xs={24} sm={12}>
                            <Form.Item name="password" label={editingUser?.id ? "新密码" : "密码"} rules={editingUser?.id ? [] : [{ required: true, message: "请输入密码" }]}><Input.Password autoComplete="new-password" /></Form.Item>
                        </Col>
                        <Col xs={24} sm={12}><Form.Item name="displayName" label="昵称"><Input /></Form.Item></Col>
                        <Col xs={24} sm={12}><Form.Item name="email" label="邮箱"><Input /></Form.Item></Col>
                        <Col xs={24} sm={12}><Form.Item name="role" label="角色" rules={[{ required: true, message: "请选择角色" }]}><Select options={roleOptions} /></Form.Item></Col>
                        <Col xs={24} sm={12}><Form.Item name="status" label="状态" rules={[{ required: true, message: "请选择状态" }]}><Select options={statusOptions} /></Form.Item></Col>
                    </Row>
                    {editingUser?.id ? (
                        <>
                            <Divider style={{ margin: "4px 0 16px" }} />
                            <Typography.Text strong>VIP 管理</Typography.Text>
                            <Row gutter={14} align="bottom">
                                <Col xs={24} sm={12}><Form.Item label="当前到期时间"><Typography.Text>{editingUser.vipExpiresAt && dayjs(editingUser.vipExpiresAt).isAfter(dayjs()) ? dayjs(editingUser.vipExpiresAt).format("YYYY-MM-DD HH:mm") : "非 VIP"}</Typography.Text></Form.Item></Col>
                                <Col xs={24} sm={12}><Form.Item name="vipDurationDays" label="增加 VIP 天数"><InputNumber min={1} max={3650} precision={0} style={{ width: "100%" }} /></Form.Item></Col>
                                <Col><Button onClick={() => { const days = form.getFieldValue("vipDurationDays"); if (!days) { message.warning("请输入要增加的天数"); return; } void updateVIP({ vipDurationDays: days }); }}>增加时长</Button><Button danger style={{ marginLeft: 8 }} onClick={() => void updateVIP({ clearVip: true })}>清除 VIP</Button></Col>
                            </Row>
                            <Divider style={{ margin: "4px 0 16px" }} />
                            <Typography.Text strong>算力点调整</Typography.Text>
                            <Row gutter={14}>
                                <Col xs={24} sm={18}>
                                    <Form.Item label={`总余额（冻结 ${editingUser.frozenCredits ?? 0} 点，调整后不能低于冻结额）`}>
                                        <Space.Compact style={{ width: "100%" }}>
                                            <Form.Item name="credits" noStyle rules={[{ required: true, type: "integer", min: editingUser.frozenCredits ?? 0, message: "总余额不能低于冻结额" }]}><InputNumber min={editingUser.frozenCredits ?? 0} precision={0} style={{ width: "100%" }} /></Form.Item>
                                            <Button onClick={() => void saveCredits()}>调整</Button>
                                        </Space.Compact>
                                    </Form.Item>
                                </Col>
                            </Row>
                        </>
                    ) : null}
                </Form>
            </Modal>

            <Modal title={`清理 ${cleanupUser?.username || "当前用户"} 的冻结算力点`} open={Boolean(cleanupUser)} confirmLoading={cleanupBusy} onCancel={() => { if (!cleanupBusy) setCleanupUser(null); }} footer={null} width={680}>
                <Flex vertical gap={12}>
                    <Typography.Paragraph type="warning">仅处理当前选中的用户；预览冻结账单后，验证码发送至当前登录管理员账户绑定手机号，验证后才释放符合条件账单。</Typography.Paragraph>
                    <Typography.Text>账单 {cleanupPreview?.total ?? 0} 笔 · 可释放 {cleanupPreview?.credits ?? 0} 算力点</Typography.Text>
                    {cleanupPreview?.charges.map((bill) => <Typography.Text key={bill.id} type={bill.eligible ? undefined : "secondary"}>{bill.id} · {bill.credits} 点 · {bill.eligible ? "可释放" : bill.reason}</Typography.Text>)}
                    <Space wrap>
                        <Button disabled={!cleanupPreview?.eligible || cleanupBusy} onClick={async () => {
                            setCleanupBusy(true);
                            try {
                                await sendAdminBillingVerification(token);
                                message.success("验证码已发送至管理员绑定手机号");
                            } catch (error) {
                                message.error(error instanceof Error ? error.message : "短信发送失败");
                            } finally {
                                setCleanupBusy(false);
                            }
                        }}>发送管理员短信验证码</Button>
                        <Input value={cleanupCode} onChange={(event) => setCleanupCode(event.target.value)} placeholder="6 位验证码" maxLength={6} />
                        <Button danger disabled={!cleanupPreview?.eligible || cleanupCode.length !== 6 || cleanupBusy} loading={cleanupBusy} onClick={async () => {
                            if (!cleanupUser) return;
                            setCleanupBusy(true);
                            try {
                                setCleanupPreview(await cleanupUserFrozenCredits(token, cleanupUser.id, cleanupCode));
                                setCleanupCode("");
                                message.success("当前用户冻结算力点处理完成");
                            } catch (error) {
                                message.error(error instanceof Error ? error.message : "清理失败");
                            } finally {
                                setCleanupBusy(false);
                            }
                        }}>短信验证并清理</Button>
                    </Space>
                </Flex>
            </Modal>

            <Modal
                title="删除用户"
                open={Boolean(deletingUser)}
                onCancel={() => setDeletingUser(null)}
                onOk={async () => {
                    if (!deletingUser) return;
                    await deleteUser(deletingUser.id);
                    setDeletingUser(null);
                }}
                okText="删除"
                okButtonProps={{ danger: true }}
                cancelText="取消"
            >
                确定删除「{deletingUser?.displayName || deletingUser?.username}」吗？删除后该账号将无法继续登录。
            </Modal>
        </section>
    );
}
