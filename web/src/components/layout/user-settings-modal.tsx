"use client";

import { Modal, Tabs } from "antd";
import { BookOpen, Cloud, Gift, Settings2, WalletCards } from "lucide-react";
import { UserCreditHistory } from "@/components/layout/user-credit-history";
import { AgentSkillsManager } from "@/components/agent-skills/agent-skills-manager";
import { UserModelSettings } from "@/components/layout/user-model-settings";
import { UserStorageSettings } from "@/components/layout/user-storage-settings";
import { UserPromotionSettings } from "@/components/layout/user-promotion-settings";
import { useUserSettingsStore, type UserSettingsTab } from "@/stores/use-user-settings-store";
import styles from "./user-settings-modal.module.css";

export function UserSettingsModal() {
    const activeTab = useUserSettingsStore((state) => state.activeTab);
    const selectTab = useUserSettingsStore((state) => state.selectTab);
    const close = useUserSettingsStore((state) => state.close);

    return (
        <Modal title="用户设置" open={activeTab !== null} onCancel={close} width={1040} centered footer={null} destroyOnHidden className={styles.modal} styles={{
            container: { height: "min(720px, calc(100dvh - 32px))", display: "flex", flexDirection: "column", padding: 0, overflow: "hidden" },
            header: { marginBottom: 0, padding: "18px 24px", flexShrink: 0, borderBottom: "1px solid var(--workspace-border)" },
            body: { minHeight: 0, flex: 1, overflow: "hidden" },
        }}>
            {activeTab !== null ? <Tabs activeKey={activeTab} onChange={(key) => selectTab(key as UserSettingsTab)} tabPlacement="start" animated={false} className={styles.tabs} items={[
                { key: "skills", label: "我的技能", icon: <BookOpen className="size-4" aria-hidden />, children: <div className={styles.panel}>
                    <h2 className={styles.heading}>我的技能</h2>
                    <p className={styles.description}>管理个人 Skill，并查看当前可用的通用 Skill。</p>
                    <AgentSkillsManager active={activeTab === "skills"} />
                </div> },
                { key: "models", label: "模型配置", icon: <Settings2 className="size-4" aria-hidden />, children: <UserModelSettings /> },
                { key: "storage", label: "云存储", icon: <Cloud className="size-4" aria-hidden />,
                    children: activeTab === "storage" ? <UserStorageSettings /> : null },
                { key: "promotion", label: "推广与充值", icon: <Gift className="size-4" aria-hidden />, children: <UserPromotionSettings active={activeTab === "promotion"} /> },
                { key: "credits", label: "算力点明细", icon: <WalletCards className="size-4" aria-hidden />, children: <UserCreditHistory /> },
            ]} /> : null}
        </Modal>
    );
}
