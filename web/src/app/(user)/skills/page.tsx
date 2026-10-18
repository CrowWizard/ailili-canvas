"use client";


import { AgentSkillsManager } from "@/components/agent-skills/agent-skills-manager";
import { PageHeader } from "@/components/layout/workspace-page";

export default function UserSkillsPage() {
    return (
        <>
            <PageHeader title="我的技能" description="管理个人 Skill，并查看当前账号可用的通用 Skill。" />
            <section aria-label="技能管理" className="min-w-0 rounded-2xl border border-border bg-card p-4 sm:p-5">
                <AgentSkillsManager />
            </section>
        </>
    );
}
