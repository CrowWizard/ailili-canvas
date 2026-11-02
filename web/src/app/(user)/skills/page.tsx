"use client";


import { AgentSkillsManager } from "@/components/agent-skills/agent-skills-manager";
import { PageHeader } from "@/components/layout/workspace-page";

export default function UserSkillsPage() {
    return (
        <>
            <PageHeader title="我的技能" />
            <section aria-label="技能管理" className="min-w-0 rounded-2xl border border-border bg-card p-4 sm:p-5">
                <AgentSkillsManager />
            </section>
        </>
    );
}
