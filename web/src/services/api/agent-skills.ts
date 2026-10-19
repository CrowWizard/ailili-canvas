import { apiDeleteVersioned, apiGet, apiGetVersioned, apiPostVersioned } from "./request";
import { publishBusinessChange } from "@/services/business-events";

export type AgentSkillFile = {
    path: string;
    kind: "folder" | "file";
    content?: string;
    sort: number;
};

export type AgentSkill = {
    id: string;
    ownerUserId: string;
    source: "system" | "user";
    name: string;
    description: string;
    coverUrl: string;
    content: string;
    enabled: boolean;
    sort: number;
    hasFiles?: boolean;
    files?: AgentSkillFile[];
};

export function fetchSystemAgentSkills() {
    return apiGet<AgentSkill[]>("/api/agent-skills");
}

export function fetchUserAgentSkills(token: string) {
    return apiGetVersioned<AgentSkill[]>("/api/v1/agent-skills", undefined, token);
}

export async function saveUserAgentSkill(token: string, skill: Partial<AgentSkill>, revision: number | undefined) {
    const saved = await apiPostVersioned<AgentSkill>("/api/v1/agent-skills", skill, token, revision);
    publishBusinessChange("skills", { id: saved.data.id, revision: saved.revision });
    return saved;
}

export async function deleteUserAgentSkill(token: string, skillId: string, revision: number | undefined) {
    const saved = await apiDeleteVersioned<boolean>(`/api/v1/agent-skills/${encodeURIComponent(skillId)}`, token, revision);
    publishBusinessChange("skills", { id: skillId, revision: saved.revision, deleted: true });
    return saved;
}

export function fetchSystemAgentSkillFile(skillId: string, path: string) {
    return apiGet<AgentSkillFile>(`/api/agent-skills/${encodeURIComponent(skillId)}/file`, { path });
}

export function fetchUserAgentSkillFile(token: string, skillId: string, path: string) {
    return apiGet<AgentSkillFile>(`/api/v1/agent-skills/${encodeURIComponent(skillId)}/file`, { path }, token);
}
