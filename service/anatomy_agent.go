package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
)

type AnatomyGenerationResult struct {
	Title        string   `json:"title"`
	SVG          string   `json:"svg"`
	HTML         string   `json:"html,omitempty"`
	Report       []string `json:"report,omitempty"`
	CheckpointID string   `json:"checkpointId,omitempty"`
}

const anatomySystemPrompt = `你是技术图解SVG生成Agent。将概念拆解为关键部件、连接关系和中文标注，规划布局后绘制清晰精致的等距或流程图解。只返回JSON {"title":"中文标题","svg":"完整SVG字符串"}，不输出Markdown。必须有合理viewBox，透明背景，文字清晰不重叠，使用currentColor及少量柔和强调色。只允许svg,g,defs,linearGradient,radialGradient,stop,rect,circle,ellipse,line,polyline,polygon,path,text,tspan,title,desc。属性仅允许viewBox,width,height,x,y,x1,x2,y1,y2,cx,cy,r,rx,ry,d,points,fill,fill-rule,stroke,stroke-width,stroke-linecap,stroke-linejoin,stroke-dasharray,stroke-dashoffset,stroke-opacity,fill-opacity,opacity,transform,font-size,font-family,font-weight,text-anchor,dominant-baseline,stop-color,stop-opacity,offset,id,gradientUnits,gradientTransform,spreadMethod,color,role,aria-label,version,preserveAspectRatio,fx,fy,fr，以及标准SVG xmlns。id必须唯一，使用英文字母或下划线开头，后续仅字母、数字、下划线、点或短横线。仅fill/stroke可使用精确格式url(#id)，且id必须指向本文档内定义的linearGradient或radialGradient；禁止外部引用及其他url()写法。禁止脚本、事件、style、class、外链、href、use、动画和HTML，不输出DOCTYPE或XML处理指令。无需视频。最多5000节点、64层、512KB。`

func parseAnatomyGeneration(content string) (AnatomyGenerationResult, error) {
	var result AnatomyGenerationResult
	content = strings.TrimSpace(content)
	if strings.HasPrefix(content, "```") {
		if i := strings.Index(content, "\n"); i >= 0 {
			content = content[i+1:]
		}
		content = strings.TrimSpace(strings.TrimSuffix(content, "```"))
	}
	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return result, safeMessageError{message: "模型未返回有效的图解JSON，请调整描述后重试"}
	}
	result.Title = strings.TrimSpace(result.Title)
	if result.Title == "" || len([]rune(result.Title)) > 100 {
		return result, safeMessageError{message: "模型返回的标题无效"}
	}
	svg, err := ValidateAnatomySVG(result.SVG)
	result.SVG = svg
	return result, err
}
func anatomyModelTurn(ctx context.Context, request WorkflowAgentDraftRequest) (AnatomyGenerationResult, error) {
	if request.GenerationID == "" {
		request.GenerationID = agentGenerationID(ctx)
	}
	startedAt := time.Now()
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return AnatomyGenerationResult{}, safeMessageError{message: "请先登录"}
	}
	prompt := strings.TrimSpace(request.Prompt)
	if prompt == "" || len(prompt) > 2*1024*1024 {
		return AnatomyGenerationResult{}, safeMessageError{message: "请输入图解需求"}
	}

	modelName, err := workflowDraftModel(request.Model)
	if err != nil {
		logAnatomyPreparationFailure(user, request.Model, startedAt, err)
		return AnatomyGenerationResult{}, err
	}
	if !UserCanUseRemoteModelChannel(user) {
		return AnatomyGenerationResult{}, safeMessageError{message: "当前账号未开放云端渠道"}
	}
	channel, err := SelectModelChannel(modelName)
	if err != nil {
		logAnatomyPreparationFailure(user, modelName, startedAt, err)
		return AnatomyGenerationResult{}, err
	}

	request.ChannelMode = "remote"
	messages := []map[string]any{
		{"role": "system", "content": anatomyMakerPrompt},
		{"role": "user", "content": prompt},
	}
	body, upstreamPath, err := anatomyFunctionRequest(modelName, messages, channel)
	if err != nil {
		logAnatomyPreparationFailure(user, modelName, startedAt, err)
		return AnatomyGenerationResult{}, err
	}
	requestLogBody := string(body)
	if IsGeminiChannel(channel) {
		requestLogBody = "[redacted Gemini anatomy request]"
	}
	httpRequest, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		BuildModelChannelURL(channel, upstreamPath),
		bytes.NewReader(body),
	)
	if err != nil {
		return AnatomyGenerationResult{}, err
	}
	SetModelChannelAuthHeader(httpRequest, channel)
	httpRequest.Header.Set("Content-Type", "application/json")
	if err := PrepareStreamingTextRequest(httpRequest, channel, upstreamPath); err != nil {
		return AnatomyGenerationResult{}, err
	}
	var billing *ModelBilling
	if request.ChannelMode != "local" {
		billing, err = BeginModelBilling(user.ID, modelName, "/anatomy/generate", body, "application/json")
		if err != nil {
			return AnatomyGenerationResult{}, err
		}
	}
	logResult := func(status int, responseBody []byte, callErr error) {
		errorText := ""
		if callErr != nil {
			errorText = callErr.Error()
		}
		metadata, _ := json.Marshal(map[string]any{
			"kind":           "anatomy_native_tool_call",
			"protocol":       textStreamProtocol(channel, upstreamPath),
			"upstreamPath":   upstreamPath,
			"responseBytes":  len(responseBody),
			"responseStatus": status,
			"phase":          "provider_response",
		})
		if callErr != nil {
			var validationErr = "native_tool_call_validation"
			if strings.Contains(errorText, "请求失败") || strings.Contains(errorText, "transport") {
				validationErr = "provider_or_transport_error"
			}
			metadata, _ = json.Marshal(map[string]any{
				"kind":           "anatomy_native_tool_call",
				"protocol":       textStreamProtocol(channel, upstreamPath),
				"upstreamPath":   upstreamPath,
				"responseBytes":  len(responseBody),
				"responseStatus": status,
				"phase":          "error",
				"errorType":      validationErr,
			})
		}
		SaveAICallLog(AICallLogInput{
			BillingID:       billing.ID(),
			UserID:          user.ID,
			UserDisplayName: firstNonEmpty(user.DisplayName, user.Username),
			Endpoint:        "/anatomy/generate",
			Method:          http.MethodPost,
			Model:           modelName,
			GenerationID:    request.GenerationID,
			ChannelID:       channel.ID,
			ChannelName:     channel.Name,
			Status:          status,
			DurationMs:      time.Since(startedAt).Milliseconds(),
			Credits:         billing.Credits(),
			RequestBody:     requestLogBody,
			ResponseBody:    string(responseBody),
			Error:           errorText,
			Metadata:        string(metadata),
		})
	}

	client := &http.Client{Timeout: time.Duration(maxInt(channel.Timeout, 600)) * time.Second}
	response, err := client.Do(httpRequest)
	if err != nil {
		err = errors.Join(err, billing.Hold("anatomy inference transport failed"))
		logResult(0, nil, err)
		return AnatomyGenerationResult{}, err
	}
	defer response.Body.Close()

	var responseBody []byte
	if response.StatusCode >= http.StatusBadRequest {
		responseBody, err = io.ReadAll(response.Body)
		err = errors.Join(readChannelError(string(responseBody), "图解 Agent 请求失败"), err, billing.Refund("provider rejected anatomy inference"))
		logResult(response.StatusCode, responseBody, err)
		return AnatomyGenerationResult{}, err
	} else {
		responseBody, err = ReadStreamingTextResponse(response, channel, upstreamPath)
	}
	if err != nil {
		err = finalizeAgentInferenceFailure(billing, err)
		logResult(response.StatusCode, responseBody, err)
		return AnatomyGenerationResult{}, err
	}
	// A valid provider completion is billable even if its draft needs local validation.
	if err = billing.SettleResponse(responseBody, "application/json"); err != nil {
		logResult(response.StatusCode, responseBody, err)
		return AnatomyGenerationResult{}, err
	}

	content, err := normalizeAnatomyFunctionResponse(responseBody, channel, upstreamPath)
	if err != nil {
		logResult(response.StatusCode, responseBody, err)
		return AnatomyGenerationResult{}, safeMessageError{message: "文本模型没有返回且只返回一个有效的原生工具调用；请确认所选渠道和模型支持原生函数调用及参数 JSON Schema"}
	}
	logResult(response.StatusCode, responseBody, nil)
	return AnatomyGenerationResult{HTML: string(content)}, nil
}

func logAnatomyPreparationFailure(user model.AuthUser, modelName string, startedAt time.Time, err error) {
	if err == nil || user.ID == "" {
		return
	}
	SaveAICallLog(AICallLogInput{UserID: user.ID, UserDisplayName: firstNonEmpty(user.DisplayName, user.Username), Endpoint: "/anatomy/generate", Method: http.MethodPost, Model: modelName, GenerationID: "", DurationMs: time.Since(startedAt).Milliseconds(), Error: err.Error()})
}
