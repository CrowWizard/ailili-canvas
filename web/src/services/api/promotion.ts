import { apiGet, apiPost } from "@/services/api/request";

export type UserCreditLog = { id: string; type: string; amount: number; balance: number; frozenChange: number; frozenBalance: number; remark: string; createdAt: string };
export type UserCreditLogList = { items: UserCreditLog[]; total: number };
export const fetchUserCreditLogs = (params: { page: number; pageSize: number }) => apiGet<UserCreditLogList>("/api/v1/credit-logs", params);
export type RechargePackage = { credits: number; url: string };
export type PromotionSettings = {
	id?: number;
	inviteReward: number;
	checkInReward: number;
	registrationReward: number;
	phoneVerificationReward: number;
	commissionBps: number;
	purchaseUrl: string;
	contactQRCodeUrl: string;
	rechargePackages: RechargePackage[];
	smsSender?: "dysmsapi" | "dypnsapi";
	aliyunAccessKeyId?: string;
	aliyunAccessKeySecret?: string;
	aliyunSignName?: string;
	aliyunTemplateCode?: string;
	dypnsSignName?: string;
	dypnsTemplateCode?: string;
	updatedAt?: string;
	smsConfigured?: boolean;
};
export type PromotionAccount = { userId: string; phone?: string | null; phoneVerifiedAt?: string; agentStatus: "none" | "pending" | "approved" | "rejected"; application?: string; reviewRemark?: string; reviewedAt?: string; commissionBps: number; createdAt?: string; updatedAt?: string };
	export type PromotionOverview = { affCode: string; inviteCount: number; settings: { inviteReward: number; checkInReward: number; registrationReward: number; phoneVerificationReward: number; commissionBps: number; purchaseUrl: string; contactQRCodeUrl: string; rechargePackages: RechargePackage[]; smsEnabled: boolean }; account: PromotionAccount; checkedIn: boolean; commissionCredits: number };
export type PromotionCustomer = { id: string; username: string; displayName: string; createdAt: string; credits: number };
export type PromotionInvitation = { id: string; username: string; displayName: string; createdAt: string; phoneBound: boolean; lotteryCredits: number; drawnAt: string };
export type PromotionCommission = { id: string; agentId: string; customerId: string; rechargeId: string; credits: number; rateBps: number; createdAt: string };
export type PromotionTransfer = { id: string; agentId: string; customerId: string; credits: number; createdAt: string };
export type RechargeCard = { id: string; credits: number; batch: string; redeemedBy?: string; redeemedAt: string; createdAt: string };
export type PageResult<T> = { items: T[]; total: number };

export type PublicContactSettings = { contactQRCodeUrl: string };
export const fetchPublicContactSettings = () => apiGet<PublicContactSettings>("/api/contact");

export const fetchPromotionOverview = () => apiGet<PromotionOverview>("/api/v1/promotion");
export const fetchPromotionInvitations = (params: { page: number; pageSize: number }) => apiGet<PageResult<PromotionInvitation>>("/api/v1/promotion/invitations", params);
export const drawPromotionInvitation = (inviteeId: string) => apiPost<{ credits: number }>("/api/v1/promotion/invitations/draw", { inviteeId });
export const checkInPromotion = () => apiPost<{ id: string; userId: string; day: string; reward: number; createdAt: string }>("/api/v1/promotion/check-in", {});
export const sendPhoneVerification = (phone: string) => apiPost<boolean>("/api/v1/promotion/phone/send", { phone });
export const verifyPhone = (phone: string, code: string) => apiPost<boolean>("/api/v1/promotion/phone/verify", { phone, code });
export const applyAgent = (application: string) => apiPost<PromotionAccount>("/api/v1/promotion/agent/apply", { application });
export const fetchPromotionCustomers = (params: { page: number; pageSize: number; keyword?: string }) => apiGet<PageResult<PromotionCustomer>>("/api/v1/promotion/customers", params);
export const transferPromotionCredits = (customerId: string, requestId: string, credits: number) => apiPost<PromotionTransfer>("/api/v1/promotion/transfer", { customerId, requestId, credits });
export const fetchPromotionCommissions = (params: { page: number; pageSize: number }) => apiGet<PageResult<PromotionCommission>>("/api/v1/promotion/commissions", params);
export const redeemRechargeCard = (code: string) => apiPost<RechargeCard>("/api/v1/promotion/redeem", { code });

export const fetchAdminPromotionSettings = () => apiGet<PromotionSettings>("/api/admin/promotion/settings");
export const saveAdminPromotionSettings = (payload: PromotionSettings) => apiPost<PromotionSettings>("/api/admin/promotion/settings", payload);
export const fetchAdminPromotionAgents = (params: { page: number; pageSize: number; keyword?: string }) => apiGet<PageResult<PromotionAccount>>("/api/admin/promotion/agents", params);
export const fetchAdminPromotionCards = (params: { page: number; pageSize: number; keyword?: string; type?: "unused" | "redeemed" }) => apiGet<PageResult<RechargeCard>>("/api/admin/promotion/cards", params);
export const reviewPromotionAgent = (payload: { userId: string; status: "approved" | "rejected"; remark: string; commissionBps: number }) => apiPost<PromotionAccount>("/api/admin/promotion/agents/review", payload);
export const createPromotionCards = (payload: { count: number; credits: number; batch: string }) => apiPost<{ codes: string[]; batch: string }>("/api/admin/promotion/cards", payload);
