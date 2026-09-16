"use client";

import { Modal } from "antd";

import { AgentSkillsManager } from "@/components/agent-skills/agent-skills-manager";
import { useAgentSkillStore } from "@/stores/use-agent-skill-store";

export function AgentSkillsModal() {
    const open = useAgentSkillStore((state) => state.isManageDialogOpen);
    const setOpen = useAgentSkillStore((state) => state.setManageDialogOpen);

    return (
        <Modal
            title={
                <div>
                    <div className="text-lg font-semibold">我的技能</div>
                    <div className="mt-1 text-xs font-normal text-stone-500">管理个人 Skill，并查看当前可用的通用 Skill</div>
                </div>
            }
            open={open}
            width={960}
            centered
            onCancel={() => setOpen(false)}
            destroyOnHidden
            styles={{ body: { maxHeight: "72vh", overflowY: "auto", paddingRight: 18 } }}
            footer={null}
        >
            <div className="pt-1">
                <AgentSkillsManager active={open} />
            </div>
        </Modal>
    );
}
