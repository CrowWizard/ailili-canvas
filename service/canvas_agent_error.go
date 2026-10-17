package service

import (
	"context"
	"errors"
	"net"
	"strings"
	"unicode"

	"github.com/CrowWizard/canvas/model"
	"github.com/hurtener/Harbor/sdk/assemble"
	"github.com/hurtener/Harbor/sdk/llm"
	"github.com/hurtener/Harbor/sdk/planner"
)

// User-facing summaries are separate from the original diagnostic error chain.
func canvasAgentPublicError(err error, cfg map[string]any, ch model.ModelChannel) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "执行已停止，已提交的操作会保留"
	case errors.Is(err, context.DeadlineExceeded):
		return "模型请求超时，请稍后重试"
	case errors.Is(err, llm.ErrContextWindowExceeded):
		return "当前上下文超过所选文本模型的窗口大小，请减少参考内容、新建对话，或联系管理员调整该模型的上下文窗口"
	case errors.Is(err, llm.ErrContextLeak):
		return "参考内容过大，无法直接发送给模型，请减少参考内容后重试"
	case errors.Is(err, llm.ErrUnsupportedModel):
		return "所选文本模型不可用，请重新选择模型或联系管理员检查配置"
	case errors.Is(err, llm.ErrInvalidConfig):
		return "模型配置无效，请联系管理员检查配置"
	case errors.Is(err, assemble.ErrRetainedContextUnsettled):
		return "当前会话的上下文尚未准备就绪，请稍后重试或新建对话"
	case errors.Is(err, errCanvasAgentCompressionCapacity):
		return "历史上下文超出压缩处理范围，请减少参考内容或新建对话"
	case errors.Is(err, errCanvasAgentCompressionIncomplete):
		return "模型未返回完整的上下文摘要，已保留原有记录，请稍后重试"
	}
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return "模型请求超时，请稍后重试"
	}
	text := safeAgentRuntimeError(err, cfg, ch)
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "max_output_tokens"):
		return "模型输出达到长度上限，未能完整完成请求，请缩小本次任务后重试"
	case strings.Contains(lower, "content_filter"):
		return "请求或生成内容被模型的内容安全规则拦截，请调整提示词后重试"
	}
	var safe interface{ SafeMessage() string }
	if errors.As(err, &safe) {
		text = safeAgentRuntimeError(errors.New(safe.SafeMessage()), cfg, ch)
		lower = strings.ToLower(text)
	}
	// Preserve Chinese business validation, not an SDK/SQL/transport trace with a Chinese fragment.
	if strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) && !strings.ContainsAny(text, "{}\n") {
		technical := false
		for _, marker := range []string{"assemble:", "llm:", "runonce:", "steering:", "sqlstate", "postgres", "http://", "https://", "panic:", "runtime error", "error:"} {
			technical = technical || strings.Contains(lower, marker)
		}
		if !technical {
			return text
		}
	}
	return "智能助手执行失败，请稍后重试；如仍失败，请联系管理员查看服务端日志"
}

func canvasAgentFinishMessage(reason string) string {
	switch reason {
	case string(planner.FinishCancelled):
		return "执行已停止，已提交的操作会保留"
	case string(planner.FinishDeadlineExceeded):
		return "本轮执行已达到时间或步骤上限，已提交的操作会保留"
	case string(planner.FinishNoPath):
		return "模型未找到可继续执行的方案，请补充说明后重试"
	case string(planner.FinishConstraintsConflict):
		return "任务要求存在冲突，请调整要求后重试"
	default:
		return "智能助手未能完成本轮任务，请稍后重试；已提交的操作会保留"
	}
}
