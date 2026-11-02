"use client";

import { CheckOutlined, CopyOutlined, DownloadOutlined, ReloadOutlined, SettingOutlined } from "@ant-design/icons";
import { App, Button, Card, Form, Input, InputNumber, Modal, Pagination, Select, Space, Table, Tabs, Tag, Typography } from "antd";
import { useCallback, useEffect, useState } from "react";
import { getErrorMessage } from "@/lib/error-message";
import { useCopyText } from "@/hooks/use-copy-text";
import { createPromotionCards, fetchAdminPromotionAgents, fetchAdminPromotionCards, fetchAdminPromotionSettings, reviewPromotionAgent, saveAdminPromotionSettings, type PromotionAccount, type PromotionSettings, type RechargeCard } from "@/services/api/promotion";

const PAGE_SIZE = 10;
const percent = (bps: number) => Number((bps / 100).toFixed(2));

export default function AdminPromotionPage() {
    const { message } = App.useApp();
    const copyText = useCopyText();
    const [settings, setSettings] = useState<PromotionSettings | null>(null);
    const [settingsForm] = Form.useForm<PromotionSettings & { commissionPercent: number }>();
    const [agents, setAgents] = useState<{ items: PromotionAccount[]; total: number }>({ items: [], total: 0 });
    const [agentPage, setAgentPage] = useState(1);
    const [agentKeyword, setAgentKeyword] = useState("");
    const [loading, setLoading] = useState(false);
    const [reviewing, setReviewing] = useState<PromotionAccount | null>(null);
    const [reviewForm] = Form.useForm<{ status: "approved" | "rejected"; remark: string; commissionPercent: number }>();
    const [cardsForm] = Form.useForm<{ count: number; credits: number; batch: string }>();
    const [cards, setCards] = useState<{ codes: string[]; batch: string } | null>(null);
    const [cardItems, setCardItems] = useState<RechargeCard[]>([]);
    const [cardPage, setCardPage] = useState(1);
    const [cardTotal, setCardTotal] = useState(0);
    const [cardKeyword, setCardKeyword] = useState("");
    const [cardStatus, setCardStatus] = useState<"" | "unused" | "redeemed">("");
    const [cardLoading, setCardLoading] = useState(false);

    const loadSettings = useCallback(async () => { try { const value = await fetchAdminPromotionSettings(); setSettings(value); settingsForm.setFieldsValue({ ...value, commissionPercent: percent(value.commissionBps) }); } catch (error) { message.error(getErrorMessage(error, "读取推广配置失败")); } }, [message, settingsForm]);
    const loadAgents = useCallback(async () => { setLoading(true); try { setAgents(await fetchAdminPromotionAgents({ page: agentPage, pageSize: PAGE_SIZE, keyword: agentKeyword.trim() || undefined })); } catch (error) { message.error(getErrorMessage(error, "读取代理申请失败")); } finally { setLoading(false); } }, [agentKeyword, agentPage, message]);
    const loadCards = useCallback(async () => { setCardLoading(true); try { const result = await fetchAdminPromotionCards({ page: cardPage, pageSize: PAGE_SIZE, keyword: cardKeyword.trim() || undefined, type: cardStatus || undefined }); setCardItems(result.items); setCardTotal(result.total); } catch (error) { message.error(getErrorMessage(error, "读取充值卡失败")); } finally { setCardLoading(false); } }, [cardKeyword, cardPage, cardStatus, message]);
    useEffect(() => { void loadSettings(); }, [loadSettings]);
    useEffect(() => { void loadAgents(); }, [loadAgents]);
    useEffect(() => { void loadCards(); }, [loadCards]);
    const saveSettings = async () => { setLoading(true); try { const values = await settingsForm.validateFields(); const saved = await saveAdminPromotionSettings({ ...values, commissionBps: Math.round(values.commissionPercent * 100), aliyunAccessKeySecret: values.aliyunAccessKeySecret || undefined }); setSettings(saved); settingsForm.setFieldsValue({ ...saved, commissionPercent: percent(saved.commissionBps) }); message.success("推广配置已保存"); } catch (error) { if (!(error && typeof error === "object" && "errorFields" in error)) message.error(getErrorMessage(error, "保存推广配置失败")); } finally { setLoading(false); } };
    const openReview = (item: PromotionAccount) => { setReviewing(item); reviewForm.setFieldsValue({ status: "approved", remark: "", commissionPercent: percent(settings?.commissionBps ?? 1000) }); };
    const review = async () => { if (!reviewing) return; setLoading(true); try { const values = await reviewForm.validateFields(); await reviewPromotionAgent({ userId: reviewing.userId, status: values.status, remark: values.remark || "", commissionBps: Math.round(values.commissionPercent * 100) }); message.success(values.status === "approved" ? "代理已通过" : "申请已驳回"); setReviewing(null); await loadAgents(); } catch (error) { if (!(error && typeof error === "object" && "errorFields" in error)) message.error(getErrorMessage(error, "审核失败")); } finally { setLoading(false); } };
    const makeCards = async () => { setLoading(true); try { const values = await cardsForm.validateFields(); const created = await createPromotionCards(values); setCards(created); message.success("卡密已生成；关闭窗口后将无法再次查看明文"); cardsForm.resetFields(); await loadCards(); } catch (error) { if (!(error && typeof error === "object" && "errorFields" in error)) message.error(getErrorMessage(error, "生成卡密失败")); } finally { setLoading(false); } };
    const downloadCards = () => { if (!cards) return; const blob = new Blob([cards.codes.join("\n")], { type: "text/plain;charset=utf-8" }); const href = URL.createObjectURL(blob); const link = document.createElement("a"); link.href = href; link.download = `recharge-cards-${cards.batch}.txt`; link.click(); URL.revokeObjectURL(href); };
    const statusLabel: Record<string, string> = { pending: "审核中", approved: "已通过", rejected: "已驳回" };
    return (
        <section className="admin-page">
            <Typography.Title level={2}>推广体系</Typography.Title>
            <Typography.Paragraph type="secondary">配置邀请、签到与佣金规则，审核代理申请并生成充值卡密。</Typography.Paragraph>
            <Tabs items={[
                { key: "settings", label: "推广配置", icon: <SettingOutlined />, children: <Card>
                    <Form form={settingsForm} layout="vertical" disabled={!settings}>
                        <div className="grid gap-4 md:grid-cols-3">
                            <Form.Item name="inviteReward" label="被邀请人绑定手机奖励（点）" extra="固定100点，邀请人可手动抽取一次10–50点" rules={[{ required: true, type: "number", min: 0 }]}><InputNumber disabled min={0} max={1_000_000_000} precision={0} className="w-full" /></Form.Item>
                            <Form.Item name="checkInReward" label="每日签到奖励（点）" rules={[{ required: true, type: "number", min: 0 }]}><InputNumber min={0} max={1_000_000_000} precision={0} className="w-full" /></Form.Item>
                            <Form.Item name="commissionPercent" label="默认佣金比例（%）" rules={[{ required: true, type: "number", min: 0, max: 100 }]}><InputNumber min={0} max={100} step={0.01} className="w-full" /></Form.Item>
                            <Form.Item name="registrationReward" label="注册奖励（点）" rules={[{ required: true, type: "number", min: 0, max: 1000000000 }]}><InputNumber min={0} max={1000000000} precision={0} className="w-full" /></Form.Item>
                            <Form.Item name="phoneVerificationReward" label="非邀请用户绑定手机奖励（点）" rules={[{ required: true, type: "number", min: 0, max: 1000000000 }]}><InputNumber min={0} max={1000000000} precision={0} className="w-full" /></Form.Item>
                        </div>
                        <Form.Item name="contactQRCodeUrl" label="联系我们二维码图片 HTTPS 地址" extra="请填写可公开访问的 HTTPS 图片地址。">
                            <Input placeholder="https://..." />
                        </Form.Item>
                        <Typography.Title level={5}>积分充值档位</Typography.Title>
                        {[0, 1, 2, 3].map((index) => <div key={index} className="grid gap-3 md:grid-cols-2">
                            <Form.Item name={["rechargePackages", index, "credits"]} label={`第 ${index + 1} 档积分`} rules={[{ required: true, type: "number", min: 1, max: 1000000000 }]}><InputNumber min={1} max={1000000000} precision={0} className="w-full" /></Form.Item>
                            <Form.Item name={["rechargePackages", index, "url"]} label={`第 ${index + 1} 档商品链接`} rules={[{ required: true, type: "url" }, { pattern: /^https:\/\//, message: "商品链接必须使用 HTTPS" }]}><Input placeholder="https://..." /></Form.Item>
                        </div>)}
                        <Typography.Title level={5}>短信服务（阿里云）</Typography.Title>
                        <Typography.Paragraph type="secondary">共用 AccessKey。号码认证服务需在其控制台单独开通短信认证，并使用成对的系统赠送签名和模板；原短信服务配置保留，可切回。</Typography.Paragraph>
                        <Form.Item name="smsSender" label="短信发送服务"><Select options={[{ value: "dysmsapi", label: "短信服务（Dysmsapi）" }, { value: "dypnsapi", label: "号码认证短信（Dypnsapi）" }]} /></Form.Item>
                        <div className="grid gap-4 md:grid-cols-2">
                            <Form.Item name="aliyunAccessKeyId" label="AccessKey ID"><Input /></Form.Item>
                            <Form.Item name="aliyunAccessKeySecret" label="AccessKey Secret"><Input.Password placeholder="留空保持现有密钥" /></Form.Item>
                            <Form.Item name="aliyunSignName" label="Dysmsapi 短信签名"><Input /></Form.Item>
                            <Form.Item name="aliyunTemplateCode" label="Dysmsapi 模板 Code"><Input /></Form.Item>
                            <Form.Item name="dypnsSignName" label="Dypnsapi 系统赠送签名"><Input /></Form.Item>
                            <Form.Item name="dypnsTemplateCode" label="Dypnsapi 系统赠送模板 Code"><Input /></Form.Item>
                        </div>
                        <Button type="primary" icon={<CheckOutlined />} loading={loading} onClick={() => void saveSettings()}>保存配置</Button>
                    </Form>
                </Card> },
                { key: "agents", label: "代理审核", children: <Card extra={<Space><Input.Search allowClear placeholder="按用户 ID 搜索" onSearch={(value) => { setAgentPage(1); setAgentKeyword(value); }} /><Button icon={<ReloadOutlined />} onClick={() => void loadAgents()}>刷新</Button></Space>}>
                    <Table scroll={{ x: 600 }} rowKey="userId" loading={loading} pagination={false} dataSource={agents.items} columns={[
                        { title: "用户 ID", dataIndex: "userId" }, { title: "手机号", dataIndex: "phone", render: (value: string) => value || "未验证" },
                        { title: "申请说明", dataIndex: "application", ellipsis: true },
                        { title: "状态", dataIndex: "agentStatus", render: (value: string) => <Tag color={value === "approved" ? "success" : value === "pending" ? "processing" : "error"}>{statusLabel[value] || value}</Tag> },
                        { title: "佣金比例", dataIndex: "commissionBps", render: (value: number) => `${percent(value)}%` },
                        { title: "操作", render: (_: unknown, item: PromotionAccount) => item.agentStatus === "pending" ? <Button size="small" type="primary" onClick={() => openReview(item)}>审核</Button> : "—" },
                    ]} locale={{ emptyText: "暂无代理申请" }} />
                    <Pagination className="mt-4 text-right" current={agentPage} pageSize={PAGE_SIZE} total={agents.total} showSizeChanger={false} onChange={setAgentPage} />
                </Card> },
                { key: "cards", label: "卡密管理", children: <Card>
                    <Typography.Paragraph type="warning">卡密明文只在生成成功的这一次响应中显示。请立即下载或复制并安全保存，关闭窗口后无法找回。</Typography.Paragraph>
                    <Form form={cardsForm} layout="vertical" onFinish={() => void makeCards()} className="max-w-xl">
                        <Form.Item name="count" label="数量" rules={[{ required: true, type: "number", min: 1, max: 1000 }]}><InputNumber min={1} max={1000} className="w-full" /></Form.Item>
                        <Form.Item name="credits" label="每张积分" rules={[{ required: true, type: "number", min: 1 }]}><InputNumber min={1} max={1_000_000_000} precision={0} className="w-full" /></Form.Item>
                        <Form.Item name="batch" label="批次标识" rules={[{ required: true, max: 80 }]}><Input maxLength={80} /></Form.Item>
                        <Button type="primary" htmlType="submit" loading={loading}>生成卡密</Button>
                    </Form>
                    <div className="mt-6">
                        <Space wrap className="mb-4"><Input.Search allowClear placeholder="搜索批次或记录 ID" onSearch={(value) => { setCardPage(1); setCardKeyword(value); }} /><Select value={cardStatus} onChange={(value) => { setCardPage(1); setCardStatus(value); }} options={[{ value: "", label: "全部状态" }, { value: "unused", label: "未兑换" }, { value: "redeemed", label: "已兑换" }]} /><Button icon={<ReloadOutlined />} onClick={() => void loadCards()}>刷新</Button></Space>
                        <Table rowKey="id" size="small" loading={cardLoading} pagination={false} dataSource={cardItems} scroll={{ x: 800 }} columns={[{ title: "批次", dataIndex: "batch" }, { title: "面额（点）", dataIndex: "credits" }, { title: "状态", dataIndex: "status" }, { title: "兑换用户 ID", dataIndex: "redeemedBy" }, { title: "兑换时间", dataIndex: "redeemedAt" }, { title: "生成时间", dataIndex: "createdAt" }, { title: "记录 ID", dataIndex: "id" }]} locale={{ emptyText: "暂无充值卡" }} />
                        <Pagination className="mt-4 text-right" current={cardPage} pageSize={PAGE_SIZE} total={cardTotal} showSizeChanger={false} onChange={setCardPage} />
                    </div>
                </Card> },
            ]} />
            <Modal title="卡密明文（仅显示一次）" open={Boolean(cards)} onCancel={() => setCards(null)} footer={<Space><Button icon={<CopyOutlined />} onClick={() => cards && copyText(cards.codes.join("\n"), "卡密已复制，请安全保存")}>复制全部</Button><Button type="primary" icon={<DownloadOutlined />} onClick={downloadCards}>下载文本</Button></Space>} width={560}>
                <Typography.Paragraph type="warning">请确认已安全保存。关闭后页面不会再次保留卡密。</Typography.Paragraph>
                <Input.TextArea value={cards?.codes.join("\n")} readOnly autoSize={{ minRows: 6, maxRows: 16 }} />
            </Modal>
            <Modal title={`审核代理：${reviewing?.userId || ""}`} open={Boolean(reviewing)} onCancel={() => setReviewing(null)} onOk={() => void review()} confirmLoading={loading} okText="提交审核" cancelText="取消">
                <Form form={reviewForm} layout="vertical">
                    <Form.Item name="status" label="审核结果" rules={[{ required: true }]}><Select options={[{ value: "approved", label: "通过" }, { value: "rejected", label: "驳回" }]} /></Form.Item>
                    <Form.Item name="commissionPercent" label="本代理佣金比例（%）" extra="这是本次通过审核的代理快照，之后修改全局默认值不会覆盖已通过代理。"><InputNumber min={0} max={100} step={0.01} className="w-full" /></Form.Item>
                    <Form.Item name="remark" label="审核备注"><Input.TextArea rows={3} maxLength={500} /></Form.Item>
                </Form>
            </Modal>
        </section>
    );
}
