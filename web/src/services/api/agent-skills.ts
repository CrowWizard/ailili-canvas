import { apiDelete, apiGet, apiPost } from "./request";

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
    return apiGet<AgentSkill[]>("/api/v1/agent-skills", undefined, token);
}

export function saveUserAgentSkill(token: string, skill: Partial<AgentSkill>) {
    return apiPost<AgentSkill>("/api/v1/agent-skills", skill, token);
}

export function deleteUserAgentSkill(token: string, skillId: string) {
    return apiDelete<boolean>(`/api/v1/agent-skills/${encodeURIComponent(skillId)}`, token);
}

export function fetchSystemAgentSkillFile(skillId: string, path: string) {
    return apiGet<AgentSkillFile>(`/api/agent-skills/${encodeURIComponent(skillId)}/file`, { path });
}

export function fetchUserAgentSkillFile(token: string, skillId: string, path: string) {
    return apiGet<AgentSkillFile>(`/api/v1/agent-skills/${encodeURIComponent(skillId)}/file`, { path }, token);
}
