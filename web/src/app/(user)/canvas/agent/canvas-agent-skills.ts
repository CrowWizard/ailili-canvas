import type { CanvasAgentPhase } from "../types";
import type { CanvasAgentContext } from "./canvas-agent-context";
import { CORE_SKILL } from "./skills/core";
import { WORKFLOW_SKILL } from "./skills/workflow";

/**
 * 首轮只提供基础 Agent 规则和工具使用约束。
 * 具体 Skill 与画布内容由模型在需要时通过工具读取。
 */
export function buildCanvasAgentSkillPrompt(_phase: CanvasAgentPhase, _userText: string, _context: CanvasAgentContext) {
    return [
        CORE_SKILL,
        WORKFLOW_SKILL,
        "不要假设已经读取当前画布，也不要声称已经读取尚未通过工具返回的内容。先判断用户是否需要画布信息；需要时调用 get_canvas_summary、get_selected_nodes、get_node 或关系读取工具，拿到真实结果后再回答。用户仅询问 Skill 的名称、用途或区别时直接解释，不读取画布、不执行操作。需要使用其它 Skill 时，先调用 read_skill 获取该 Skill 的完整定义。",
    ].join("\n\n");
}
