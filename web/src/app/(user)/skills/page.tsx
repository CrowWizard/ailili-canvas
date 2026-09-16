"use client";

import { Card } from "antd";

import { AgentSkillsManager } from "@/components/agent-skills/agent-skills-manager";

export default function UserSkillsPage() {
    return (
        <main className="h-full overflow-auto p-6">
            <Card
                className="mx-auto w-full max-w-[960px]"
                title={<div><div className="text-lg font-semibold">我的技能</div><div className="mt-1 text-xs font-normal text-stone-500">管理个人 Skill，并查看当前可用的通用 Skill</div></div>}
                styles={{ body: { maxHeight: "calc(100dvh - 184px)", overflowY: "auto", paddingRight: 18 } }}
            >
                <AgentSkillsManager />
            </Card>
        </main>
    );
}
