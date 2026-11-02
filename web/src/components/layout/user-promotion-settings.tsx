"use client";

import { CopyOutlined, GiftOutlined, LinkOutlined, MobileOutlined, ReloadOutlined, SafetyOutlined, ShopOutlined, TeamOutlined, WalletOutlined } from "@ant-design/icons";
import { App, Button, Card, Form, Image, Input, InputNumber, Modal, Pagination, QRCode, Space, Spin, Table, Tag, Typography } from "antd";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { getErrorMessage } from "@/lib/error-message";
import { useCopyText } from "@/hooks/use-copy-text";
import { isCurrentUserSession } from "@/lib/user-scoped-storage";
import { useUserStore } from "@/stores/use-user-store";
import { applyAgent, checkInPromotion, fetchPromotionCommissions, fetchPromotionCustomers, fetchPromotionOverview, redeemRechargeCard, sendPhoneVerification, transferPromotionCredits, verifyPhone, type PromotionCommission, type PromotionCustomer, type PromotionOverview } from "@/services/api/promotion";
import { drawPromotionInvitation, fetchPromotionInvitations, type PromotionInvitation } from "@/services/api/promotion";


const PAGE_SIZE = 10;

function formatDate(value?: string) { return value ? new Date(value).toLocaleString("zh-CN", { hour12: false }) : "—"; }

export function UserPromotionSettings({ active = true }: { active?: boolean }) {
    const { message } = App.useApp();
    const queryClient = useQueryClient();
    const copyText = useCopyText();
    const availableCredits = useUserStore((state) => state.user?.availableCredits ?? 0);
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id || "");
    const hydrateUser = useUserStore((state) => state.hydrateUser);
    const [loading, setLoading] = useState(false);
    const [overview, setOverview] = useState<PromotionOverview | null>(null);
	const [phone, setPhone] = useState("");
	const [code, setCode] = useState("");
	const [phoneBusy, setPhoneBusy] = useState(false);
	const [smsCountdown, setSmsCountdown] = useState(0);
	const [application, setApplication] = useState("");
    const [customers, setCustomers] = useState<{ items: PromotionCustomer[]; total: number }>({ items: [], total: 0 });
    const [customerPage, setCustomerPage] = useState(1);
    const [customerKeyword, setCustomerKeyword] = useState("");
    const [commissions, setCommissions] = useState<{ items: PromotionCommission[]; total: number }>({ items: [], total: 0 });
    const [commissionPage, setCommissionPage] = useState(1);
    const [transferOpen, setTransferOpen] = useState(false);
    const [transferCustomer, setTransferCustomer] = useState<PromotionCustomer | null>(null);
    const [transferCredits, setTransferCredits] = useState<number | null>(null);
    const transferRequestId = useRef("");
    const [redeemCode, setRedeemCode] = useState("");
    const [customerError, setCustomerError] = useState("");
    const [commissionError, setCommissionError] = useState("");
    const [invitations, setInvitations] = useState<{ items: PromotionInvitation[]; total: number }>({ items: [], total: 0 });
    const [invitationPage, setInvitationPage] = useState(1);
    const [invitationError, setInvitationError] = useState("");
    const [invitationLoading, setInvitationLoading] = useState(false);
    const [drawingId, setDrawingId] = useState("");
    const drawBusy = useRef(false);
    useEffect(() => {
        setInvitations({ items: [], total: 0 }); setInvitationPage(1); setInvitationError(""); setDrawingId("");
        setOverview(null); setCustomers({ items: [], total: 0 }); setCommissions({ items: [], total: 0 });
        setTransferOpen(false); setPhone(""); setCode(""); setSmsCountdown(0); setApplication(""); setRedeemCode("");
    }, [token, userId]);

    useEffect(() => {
        if (smsCountdown <= 0) return;
        const timer = window.setInterval(() => setSmsCountdown((value) => value <= 1 ? 0 : value - 1), 1000);
        return () => window.clearInterval(timer);
    }, [smsCountdown]);
    const loadOverview = useCallback(async () => {
        if (!active || !token || !userId) return;
        setLoading(true);
        try {
            const next = await fetchPromotionOverview();
            if (isCurrentUserSession(token, userId)) setOverview(next);
        } catch (error) { if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "读取推广信息失败")); }
        finally { if (isCurrentUserSession(token, userId)) setLoading(false); }
    }, [active, message, token, userId]);
    useEffect(() => { void loadOverview(); }, [loadOverview]);

    const loadInvitations = useCallback(async () => {
        if (!active || !token || !userId) return;
        setInvitationLoading(true);
        try {
            const result = await fetchPromotionInvitations({ page: invitationPage, pageSize: PAGE_SIZE });
            if (isCurrentUserSession(token, userId)) { setInvitations(result); setInvitationError(""); }
        } catch (error) {
            if (isCurrentUserSession(token, userId)) setInvitationError(getErrorMessage(error, "读取邀请记录失败"));
        } finally { if (isCurrentUserSession(token, userId)) setInvitationLoading(false); }
    }, [active, token, userId, invitationPage]);
    useEffect(() => { void loadInvitations(); }, [loadInvitations]);

    const drawInvitation = async (item: PromotionInvitation) => {
        if (drawBusy.current || !item.phoneBound || item.drawnAt || item.lotteryCredits > 0) return;
        drawBusy.current = true;
        setDrawingId(item.id);
        try {
            const result = await drawPromotionInvitation(item.id);
            if (!isCurrentUserSession(token, userId)) return;
            setInvitations((current) => ({ ...current, items: current.items.map((row) =>
                row.id === item.id ? { ...row, lotteryCredits: result.credits } : row) }));
            message.success(`获得 ${result.credits} 算力点，已入账`);
            await Promise.all([loadInvitations(), hydrateUser().catch(() => {
                if (isCurrentUserSession(token, userId)) message.warning("奖励已入账，余额刷新失败，请稍后刷新");
            })]);
            if (isCurrentUserSession(token, userId)) {
                void queryClient.invalidateQueries({ queryKey: ["promotion-overview", userId] });
            }
        } catch (error) {
            if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "抽奖失败，请重试"));
        } finally {
            drawBusy.current = false;
            if (isCurrentUserSession(token, userId)) setDrawingId("");
        }
    };

    const loadCustomers = useCallback(async () => {
        if (!active || !overview || overview.account.agentStatus !== "approved") return;
        try {
            const result = await fetchPromotionCustomers({ page: customerPage, pageSize: PAGE_SIZE, keyword: customerKeyword.trim() || undefined });
            if (isCurrentUserSession(token, userId)) { setCustomers(result); setCustomerError(""); }
        } catch (error) { if (isCurrentUserSession(token, userId)) setCustomerError(getErrorMessage(error, "读取直属客户失败")); }
    }, [active, customerKeyword, customerPage, overview, token, userId]);
    useEffect(() => { void loadCustomers(); }, [loadCustomers]);
    const loadCommissions = useCallback(async () => {
        if (!active || overview?.account.agentStatus !== "approved") return;
        try {
            const result = await fetchPromotionCommissions({ page: commissionPage, pageSize: PAGE_SIZE });
            if (isCurrentUserSession(token, userId)) { setCommissions(result); setCommissionError(""); }
        } catch (error) { if (isCurrentUserSession(token, userId)) setCommissionError(getErrorMessage(error, "读取佣金记录失败")); }
    }, [active, commissionPage, overview, token, userId]);
    useEffect(() => { void loadCommissions(); }, [loadCommissions]);

    const account = overview?.account;
    const verified = Boolean(account?.phoneVerifiedAt);
    const shareLink = useMemo(() => typeof window === "undefined" ? `/login?invite=${encodeURIComponent(overview?.affCode || "")}` : `${window.location.origin}/login?invite=${encodeURIComponent(overview?.affCode || "")}`, [overview?.affCode]);
	const sendCode = async () => {
		if (!/^1[3-9]\d{9}$/.test(phone)) { message.warning("请输入 11 位大陆手机号"); return; }
		if (phoneBusy || smsCountdown > 0) return;
		setPhoneBusy(true);
		try {
			await sendPhoneVerification(phone);
			if (!isCurrentUserSession(token, userId)) return;
			setSmsCountdown(60);
			message.success("验证码已发送，请查收短信");
		} catch (error) {
			if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "验证码发送失败"));
		} finally { if (isCurrentUserSession(token, userId)) setPhoneBusy(false); }
	};
	const verify = async () => {
		if (!code.trim()) { message.warning("请输入短信验证码"); return; }
		setPhoneBusy(true);
		try {
			await verifyPhone(phone, code);
			if (!isCurrentUserSession(token, userId)) return;
            message.success(`手机验证成功，获得 ${overview?.settings.phoneVerificationReward ?? 0} 点`);
            await loadOverview();
            if (isCurrentUserSession(token, userId)) await hydrateUser();
            if (isCurrentUserSession(token, userId)) void queryClient.invalidateQueries({ queryKey: ["promotion-overview", userId] });
            setCode(""); setSmsCountdown(0);
		} catch (error) {
			if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "手机验证失败"));
		} finally { if (isCurrentUserSession(token, userId)) setPhoneBusy(false); }
	};
    const checkIn = async () => { if (!verified) { message.warning("请先验证手机后签到"); return; } setLoading(true); try { const result = await checkInPromotion(); if (!isCurrentUserSession(token, userId)) return; message.success(`签到成功，获得 ${result.reward} 点`); queryClient.setQueryData(["promotion-overview", userId], (current: PromotionOverview | undefined) => current ? { ...current, checkedIn: true } : current); await loadOverview(); if (isCurrentUserSession(token, userId)) await hydrateUser(); } catch (error) { if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "签到失败")); } finally { if (isCurrentUserSession(token, userId)) setLoading(false); } };
    const submitApplication = async () => { if (!verified) { message.warning("请先验证手机后申请代理"); return; } if (!application.trim()) { message.warning("请填写申请说明"); return; } setLoading(true); try { await applyAgent(application.trim()); if (!isCurrentUserSession(token, userId)) return; message.success("申请已提交，请等待管理员审核"); setApplication(""); await loadOverview(); } catch (error) { if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "提交申请失败")); } finally { if (isCurrentUserSession(token, userId)) setLoading(false); } };
    const openTransfer = (customer: PromotionCustomer) => { transferRequestId.current = typeof crypto !== "undefined" && crypto.randomUUID ? crypto.randomUUID() : `${Date.now()}-${Math.random()}`; setTransferCustomer(customer); setTransferCredits(null); setTransferOpen(true); };
    const transfer = async () => { if (!transferCustomer || !transferCredits || !Number.isInteger(transferCredits) || transferCredits <= 0 || transferCredits > Math.min(availableCredits, 1_000_000_000)) { message.warning("请输入不超过可用余额的正整数积分"); return; } setLoading(true); try { await transferPromotionCredits(transferCustomer.id, transferRequestId.current, transferCredits); if (!isCurrentUserSession(token, userId)) return; message.success("积分转出成功"); setTransferOpen(false); await loadCustomers(); if (isCurrentUserSession(token, userId)) await hydrateUser(); } catch (error) { if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "转积分失败，请重试")); } finally { if (isCurrentUserSession(token, userId)) setLoading(false); } };
    const redeem = async () => { if (!redeemCode.trim()) { message.warning("请输入卡密"); return; } setLoading(true); try { const result = await redeemRechargeCard(redeemCode.trim()); if (!isCurrentUserSession(token, userId)) return; message.success(`兑换成功，已确认 ${result.credits} 点充值`); setRedeemCode(""); await hydrateUser(); if (isCurrentUserSession(token, userId)) await loadOverview(); } catch (error) { if (isCurrentUserSession(token, userId)) message.error(getErrorMessage(error, "卡密兑换失败")); } finally { if (isCurrentUserSession(token, userId)) setLoading(false); } };

    if (!token || !userId) return <div className="p-6 text-muted-foreground">请登录后查看推广中心。</div>;
    if (loading && !overview) return <div className="flex h-full items-center justify-center"><Spin /></div>;
    if (!overview || !account) return <div className="p-6"><Button icon={<ReloadOutlined />} onClick={() => void loadOverview()}>重新加载</Button></div>;
    return <div className="h-full overflow-y-auto p-3 md:p-7">
        <div className="mb-6 flex flex-wrap items-start justify-between gap-4"><div><Typography.Title level={2} className="!mb-1">推广与充值</Typography.Title><Typography.Text type="secondary">注册奖励 {overview.settings.registrationReward} 点；完成手机验证再得 {overview.settings.phoneVerificationReward} 点。</Typography.Text></div><Button icon={<ReloadOutlined />} onClick={() => void loadOverview()}>刷新</Button></div>
        <div className="grid gap-4 md:grid-cols-3"><Card size="small" title="邀请奖励" extra={<GiftOutlined />}><Typography.Title level={3} className="!mb-0">10–50 点</Typography.Title><Typography.Text type="secondary">好友绑定手机后可手动抽奖一次</Typography.Text></Card><Card size="small" title="签到奖励" extra={<SafetyOutlined />}><Typography.Title level={3} className="!mb-0">{overview.settings.checkInReward} 点</Typography.Title><Button className="mt-2" type={overview.checkedIn ? "default" : "primary"} disabled={overview.checkedIn || !verified} loading={loading} onClick={() => void checkIn()}>{overview.checkedIn ? "今日已签到" : verified ? "立即签到" : "验证手机后签到"}</Button></Card><Card size="small" title="佣金累计" extra={<WalletOutlined />}><Typography.Title level={3} className="!mb-0">{overview.commissionCredits} 点</Typography.Title><Typography.Text type="secondary">按审核通过时的代理比例计算</Typography.Text></Card></div>
        <Card className="mt-4" title={<Space><MobileOutlined />手机验证</Space>}><Space direction="vertical" className="w-full"><Typography.Text type="secondary">每个手机号只能绑定一个账号，每个账号只能绑定一个手机号。当前：{account.phone ? `${account.phone.slice(0, 3)}****${account.phone.slice(-4)}` : "未验证"}</Typography.Text>{verified ? <Tag color="success">已验证</Tag> : <Form layout="inline" className="!flex !flex-wrap gap-2"><Input value={phone} onChange={(event) => setPhone(event.target.value.replace(/\D/g, "").slice(0, 11))} placeholder="11 位手机号" maxLength={11} disabled={phoneBusy} /><Input value={code} onChange={(event) => setCode(event.target.value.replace(/\D/g, "").slice(0, 6))} placeholder="短信验证码" maxLength={6} disabled={phoneBusy} /><Button onClick={() => void sendCode()} loading={phoneBusy} disabled={phoneBusy || smsCountdown > 0}>{smsCountdown > 0 ? `${smsCountdown} 秒后重发` : "发送验证码"}</Button><Button type="primary" onClick={() => void verify()} loading={phoneBusy} disabled={!code || phoneBusy}>验证</Button></Form>}</Space></Card>
        <Card className="mt-4" title={<Space><LinkOutlined />邀请好友</Space>}><Typography.Paragraph type="secondary">被邀请人首次绑定手机获得 100 算力点；邀请人可手动抽取一次 10–50 点。每个手机号只能绑定一个账号。</Typography.Paragraph><Input.Search readOnly value={shareLink} enterButton={<CopyOutlined />} onSearch={() => copyText(shareLink, "邀请链接已复制")} /></Card>
        <Card className="mt-4" title={<Space><TeamOutlined />我邀请的人（{invitations.total}）</Space>} extra={<Button icon={<ReloadOutlined />} onClick={() => void loadInvitations()}>刷新</Button>}>
            {invitationError ? <Typography.Paragraph type="danger">{invitationError}</Typography.Paragraph> : null}
            <Table<PromotionInvitation> rowKey="id" size="small" pagination={false} loading={invitationLoading} dataSource={invitations.items} scroll={{ x: 620 }} columns={[
                { title: "用户名", dataIndex: "username" },
                { title: "显示名", dataIndex: "displayName" },
                { title: "注册时间", dataIndex: "createdAt", render: formatDate },
                { title: "绑定手机", dataIndex: "phoneBound", render: (bound: boolean) => <Tag color={bound ? "success" : "default"}>{bound ? "已绑定" : "未绑定"}</Tag> },
                { title: "抽奖数额", render: (_: unknown, item: PromotionInvitation) => item.drawnAt || item.lotteryCredits > 0 ? `${item.lotteryCredits} 点` : "未抽奖" },
                { title: "操作", render: (_: unknown, item: PromotionInvitation) => item.drawnAt || item.lotteryCredits > 0 ? <Typography.Text type="secondary">已入账</Typography.Text> : <Button size="small" type="primary" disabled={!item.phoneBound || Boolean(drawingId)} loading={drawingId === item.id} onClick={() => void drawInvitation(item)}>{item.phoneBound ? "抽算力点" : "等待绑定手机"}</Button> },
            ]} locale={{ emptyText: invitationError ? "邀请记录加载失败，请刷新" : "还没有邀请记录" }} />
            <Pagination className="mt-4 text-right" current={invitationPage} pageSize={PAGE_SIZE} total={invitations.total} showSizeChanger={false} onChange={setInvitationPage} />
        </Card>
        {overview.settings.contactQRCodeUrl ? <Card className="mt-4" title="联系我们"><div className="flex justify-center"><Image src={overview.settings.contactQRCodeUrl} alt="联系二维码" width={220} /></div></Card> : null}
        <Card className="mt-4" title={<Space><ShopOutlined />积分充值</Space>}><Typography.Paragraph type="secondary">电脑端扫码购买；手机端点击直接购买。购买充值卡后复制卡密并在下方兑换，付款不会自动增加积分。</Typography.Paragraph><div className="grid grid-cols-1 gap-6 sm:grid-cols-2 xl:grid-cols-4">{overview.settings.rechargePackages.map(({ credits, url }) => <section key={credits} className="flex min-w-0 flex-col items-center gap-2 border-b border-gray-200 pb-4 sm:border-b-0"><Typography.Text strong>{credits.toLocaleString()} 点</Typography.Text><QRCode value={url} size={160} bordered={false} /><Typography.Text type="secondary">扫码购买</Typography.Text><Button icon={<ShopOutlined />} href={url} target="_blank" rel="noreferrer">手机直接购买</Button></section>)}</div>{overview.settings.purchaseUrl ? <div className="mt-3"><Button icon={<ShopOutlined />} href={overview.settings.purchaseUrl} target="_blank" rel="noreferrer">更多商品</Button></div> : null}<Space wrap className="mt-3"><Input value={redeemCode} onChange={(event) => setRedeemCode(event.target.value)} placeholder="输入充值卡密" maxLength={160} className="w-64" /><Button type="primary" onClick={() => void redeem()} loading={loading}>兑换卡密</Button></Space></Card>
        <Card className="mt-4" title="代理申请"><Space direction="vertical" className="w-full"><Space>当前状态：<Tag color={account.agentStatus === "approved" ? "success" : account.agentStatus === "pending" ? "processing" : account.agentStatus === "rejected" ? "error" : "default"}>{({ none: "未申请", pending: "审核中", approved: "已通过", rejected: "已驳回" } as Record<string, string>)[account.agentStatus]}</Tag>{account.agentStatus === "approved" ? <Typography.Text type="secondary">当前佣金比例 {(account.commissionBps / 100).toFixed(2)}%</Typography.Text> : null}</Space>{account.agentStatus !== "approved" && account.agentStatus !== "pending" ? <><Input.TextArea value={application} onChange={(event) => setApplication(event.target.value)} maxLength={1000} showCount placeholder="请说明推广计划或申请理由" rows={3} /><Button type="primary" disabled={!verified} loading={loading} onClick={() => void submitApplication()}>提交代理申请</Button></> : null}{account.reviewRemark ? <Typography.Text type="secondary">审核备注：{account.reviewRemark}</Typography.Text> : null}</Space></Card>
        {account.agentStatus === "approved" ? <><Card className="mt-4" title={<Space><TeamOutlined />直属客户</Space>} extra={<Input.Search allowClear placeholder="搜索用户名" onSearch={(value) => { setCustomerPage(1); setCustomerKeyword(value); }} className="w-48" />}><Table scroll={{ x: 600 }} rowKey="id" size="small" pagination={false} dataSource={customers.items} columns={[{ title: "用户名", dataIndex: "username" }, { title: "显示名", dataIndex: "displayName" }, { title: "注册时间", dataIndex: "createdAt", render: formatDate }, { title: "积分余额", dataIndex: "credits" }, { title: "操作", render: (_: unknown, customer: PromotionCustomer) => <Button size="small" onClick={() => openTransfer(customer)}>转积分</Button> }]} locale={{ emptyText: customerError || "暂无直属客户" }} /><Pagination className="mt-4 text-right" current={customerPage} pageSize={PAGE_SIZE} total={customers.total} showSizeChanger={false} onChange={setCustomerPage} /></Card><Card className="mt-4" title="佣金明细"><Table scroll={{ x: 600 }} rowKey="id" size="small" pagination={false} dataSource={commissions.items} columns={[{ title: "客户", dataIndex: "customerId" }, { title: "佣金", dataIndex: "credits" }, { title: "比例", dataIndex: "rateBps", render: (value: number) => `${(value / 100).toFixed(2)}%` }, { title: "充值时间", dataIndex: "createdAt", render: formatDate }]} locale={{ emptyText: commissionError || "暂无佣金记录" }} /><Pagination className="mt-4 text-right" current={commissionPage} pageSize={PAGE_SIZE} total={commissions.total} showSizeChanger={false} onChange={setCommissionPage} /></Card></> : null}
        <Modal title={`向 ${transferCustomer?.displayName || transferCustomer?.username || "客户"} 转积分`} open={transferOpen} onCancel={() => setTransferOpen(false)} onOk={() => void transfer()} okText="确认转出" cancelText="取消" confirmLoading={loading}><Typography.Paragraph type="secondary">当前可转出 {availableCredits.toLocaleString()} 点，确认后将从你的余额扣除。</Typography.Paragraph><InputNumber min={1} max={Math.min(availableCredits, 1_000_000_000)} precision={0} value={transferCredits} onChange={(value) => setTransferCredits(value)} placeholder="转出积分" className="w-full" /></Modal>
    </div>;
}
