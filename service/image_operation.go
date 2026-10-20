package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"gorm.io/gorm"
)

type ImageOperationCreateInput struct {
	ProjectID            string                      `json:"projectId"`
	ExpectedFlowRevision int                         `json:"expectedFlowRevision"`
	SourceNodeID         string                      `json:"sourceNodeId"`
	SourceStorageKey     string                      `json:"sourceStorageKey"`
	Kind                 string                      `json:"kind"`
	Parameters           json.RawMessage             `json:"parameters"`
	Inputs               []model.ImageOperationInput `json:"inputs"`
	Model                string                      `json:"model"`
	ChannelID            string                      `json:"channelId"`
}
type ImageOperationMutation struct {
	Operation model.ImageOperation `json:"operation"`
	Project   json.RawMessage      `json:"project"`
}
type ImageOperationLocalInput struct {
	ExpectedFlowRevision int    `json:"expectedFlowRevision"`
	Outcome              string `json:"outcome"`
	ErrorMessage         string `json:"errorMessage"`
	Results              []struct {
		StorageKey string `json:"storageKey"`
		CellIndex  int    `json:"cellIndex"`
	} `json:"results"`
}

func imageOperationUser(ctx context.Context) (model.AuthUser, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" || user.Role == model.UserRoleGuest {
		return user, errors.New("请先登录")
	}
	return user, nil
}
func imageOperationModel(user model.AuthUser, name, channelID, kind string) (imageOperationCapability, model.ModelChannel, error) {
	ai, err := ValidatePlatformModel(user, name)
	if err != nil {
		return imageOperationCapability{}, model.ModelChannel{}, err
	}
	if ai.ModelType != model.AIModelTypeImage {
		return imageOperationCapability{}, model.ModelChannel{}, errors.New("请选择图片模型")
	}
	capability, err := imageOperationModelCapability(kind, ai.Capabilities)
	if err != nil {
		return capability, model.ModelChannel{}, err
	}
	channel, err := SelectModelChannelForModel(name, channelID)
	if err != nil {
		return capability, channel, err
	}
	if strings.TrimSpace(channel.APIKey) == "" {
		return capability, channel, errors.New("模型渠道尚未配置凭据")
	}
	if capability.Adapter == "openai-mask-edit" && (channel.Protocol != "" && channel.Protocol != "openai") {
		return capability, channel, errors.New("当前默认图片模型渠道不支持原生蒙版编辑，请使用 OpenAI 兼容图片编辑渠道")
	}
	if capability.Adapter == "openai-image-edit" && channel.Protocol != "" && channel.Protocol != "openai" && channel.Protocol != "apimart" {
		return capability, channel, errors.New("该渠道未验证图片编辑请求协议")
	}
	if kind == "enhance" && channel.Protocol != "" && channel.Protocol != "openai" && channel.Protocol != "apimart" && channel.Protocol != "gemini" {
		return capability, channel, errors.New("当前默认图片模型的渠道不支持参考图增强")
	}
	price, err := GetModelPrice(name)
	if err != nil {
		return capability, channel, err
	}
	if price.Type != model.AIModelTypeImage {
		return capability, channel, errors.New("图片模型计费类型无效")
	}
	if err := ValidateModelCost(price); err != nil {
		return capability, channel, err
	}
	return capability, channel, nil
}
func CurrentUserImageOperationModels(ctx context.Context) ([]model.ImageOperationModel, error) {
	user, err := imageOperationUser(ctx)
	if err != nil {
		return nil, err
	}
	models, err := repository.ListEnabledAIModels("image")
	if err != nil {
		return nil, err
	}
	result := []model.ImageOperationModel{}
	for _, ai := range models {
		c, _, err := imageOperationModel(user, ai.ModelID, "", "enhance")
		if err != nil {
			continue
		}
		if _, _, err := imageOperationModel(user, ai.ModelID, "", "element_edit"); err == nil {
			c.Kinds = append(c.Kinds, "element_edit")
		}
		if declared, err := imageCapability(ai.Capabilities); err == nil {
			for _, kind := range declared.Kinds {
				if _, _, err := imageOperationModel(user, ai.ModelID, "", kind); err == nil {
					c.Kinds = append(c.Kinds, kind)
				}
			}
		}
		result = append(result, model.ImageOperationModel{Model: ai.ModelID, Label: firstVideoTaskValue(ai.DisplayName, ai.ModelID), Kinds: c.Kinds, MaxPixels: c.MaxPixels, MaxEdge: c.MaxEdge})
	}
	return result, nil
}
func CreateCurrentUserImageOperation(ctx context.Context, input ImageOperationCreateInput) (ImageOperationMutation, error) {
	user, err := imageOperationUser(ctx)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	if input.ExpectedFlowRevision < 0 || input.ProjectID == "" || input.SourceNodeID == "" {
		return ImageOperationMutation{}, errors.New("画布操作参数无效")
	}
	spec := model.ImageOperationSpec{SourceNodeID: input.SourceNodeID, FlowRevision: input.ExpectedFlowRevision, Parameters: input.Parameters, Model: strings.TrimSpace(input.Model), ChannelID: strings.TrimSpace(input.ChannelID), Inputs: []model.ImageOperationInput{}}
	source, _, _, err := readImageOperationAsset(ctx, input.SourceStorageKey)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	spec.Source = source
	if len(input.Inputs) > 8 {
		return ImageOperationMutation{}, errors.New("附加输入过多")
	}
	images := map[string]image.Image{}
	for _, requested := range input.Inputs {
		asset, decoded, _, err := readImageOperationAsset(ctx, requested.StorageKey)
		if err != nil {
			return ImageOperationMutation{}, err
		}
		spec.Inputs = append(spec.Inputs, model.ImageOperationInput{ImageOperationAsset: asset, Role: requested.Role})
		images[requested.Role] = decoded
	}
	if err := validateImageOperationSpec(input.Kind, &spec); err != nil {
		return ImageOperationMutation{}, err
	}
	if err := validateImageOperationInputs(input.Kind, spec, images); err != nil {
		return ImageOperationMutation{}, err
	}
	return createImageOperationSnapshot(ctx, user, input.ProjectID, input.Kind, spec, "", input.ExpectedFlowRevision, false)
}
func createImageOperationSnapshot(ctx context.Context, user model.AuthUser, projectID, kind string, spec model.ImageOperationSpec, retryOf string, expectedRevision int, retrying bool) (ImageOperationMutation, error) {
	project, flow, err := repository.ProjectImageOperationBundle(user.ID, projectID)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	if expectedRevision < 0 || flow.Revision != expectedRevision {
		return ImageOperationMutation{}, FlowRevisionConflictError{CurrentRevision: flow.Revision}
	}
	raw, err := composeCanvasProject(project, flow)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	var canvas map[string]any
	if json.Unmarshal(raw, &canvas) != nil {
		return ImageOperationMutation{}, errors.New("画布数据无效")
	}
	source := imageOperationFindNode(canvas, spec.SourceNodeID)
	if !retrying && (source == nil || imageOperationNodeStorageKey(source) != spec.Source.StorageKey) {
		return ImageOperationMutation{}, errors.New("源节点已删除或图片已替换，请重新打开编辑器")
	}
	op := model.ImageOperation{ID: newID("image-operation"), UserID: user.ID, ProjectID: projectID, FlowID: flow.ID, SourceNodeID: spec.SourceNodeID, Kind: kind, Execution: "image-edit", Spec: spec, Status: "queued", CreatedAt: now(), RetryOfID: retryOf, ResultNodeIDs: []string{}, Results: []model.ImageOperationResult{}}
	var task *model.CanvasImageTask
	if kind == "grid_split" {
		op.Execution = "local-transform"
	} else {
		capability, channel, err := imageOperationModel(user, spec.Model, spec.ChannelID, kind)
		if err != nil {
			return ImageOperationMutation{}, err
		}
		if retrying && capability.Adapter != spec.Adapter {
			return ImageOperationMutation{}, errors.New("原模型适配器已改变，不能按冻结输入重试")
		}
		if len(spec.Inputs)+1 > capability.MaxInputs {
			return ImageOperationMutation{}, errors.New("模型输入数量超出限制")
		}
		for _, asset := range append([]model.ImageOperationAsset{spec.Source}, imageOperationAssets(spec.Inputs)...) {
			if !containsImageString(capability.MimeTypes, asset.MimeType) || asset.Width > capability.MaxEdge || asset.Height > capability.MaxEdge || int64(asset.Width)*int64(asset.Height) > int64(capability.MaxPixels) {
				return ImageOperationMutation{}, errors.New("图片格式或尺寸超出模型能力")
			}
		}
		if !retrying {
			spec.ChannelID = channel.ID
			spec.Adapter = capability.Adapter
			op.Spec = spec
		}
		nodeID := newID("node")
		op.ResultNodeIDs = []string{nodeID}
		op.TaskID = newID("canvas_image_task")
		value := model.CanvasImageTask{ID: op.TaskID, UserID: user.ID, UserDisplayName: firstVideoTaskValue(user.DisplayName, user.Username), Source: "canvas", SourceID: projectID, NodeID: nodeID, Model: spec.Model, ChannelID: channel.ID, ChannelName: channel.Name, Status: "queued", Prompt: spec.Prompt, GenerationType: kind, Endpoint: "/images/edits", ContentType: "application/json", RequestBody: fmt.Sprintf(`{"imageOperationId":%q}`, op.ID), CreatedAt: op.CreatedAt, UpdatedAt: op.CreatedAt}
		task = &value
		imageOperationAppendNode(canvas, source, op, nodeID, nil, 0)
	}
	encoded, _ := json.Marshal(canvas)
	nextProject, nextFlow, _, err := splitCanvasProject(encoded, user.ID)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	savedProject, savedFlow, err := repository.CommitImageOperationBundle(nextProject, nextFlow, flow.Revision, op, task, false)
	if errors.Is(err, repository.ErrFlowRevisionConflict) {
		return ImageOperationMutation{}, FlowRevisionConflictError{CurrentRevision: flow.Revision}
	}
	if err != nil {
		return ImageOperationMutation{}, err
	}
	result, err := composeCanvasProject(savedProject, savedFlow)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	syncCanvasStorageOrigins(user.ID, projectID, string(result))
	if task != nil {
		go runImageOperationTask(user, op, *task)
	}
	return ImageOperationMutation{Operation: op, Project: result}, nil
}
func imageOperationAssets(inputs []model.ImageOperationInput) []model.ImageOperationAsset {
	assets := make([]model.ImageOperationAsset, 0, len(inputs))
	for _, input := range inputs {
		assets = append(assets, input.ImageOperationAsset)
	}
	return assets
}
func imageOperationFindNode(project map[string]any, id string) map[string]any {
	for _, value := range agentMediaArray(project["nodes"]) {
		node, _ := value.(map[string]any)
		if agentMediaString(node["id"]) == id {
			return node
		}
	}
	return nil
}
func imageOperationNodeStorageKey(node map[string]any) string {
	metadata, _ := node["metadata"].(map[string]any)
	return agentMediaString(metadata["storageKey"])
}
func imageOperationAppendNode(project, source map[string]any, op model.ImageOperation, id string, result *model.ImageOperationResult, index int) {
	x, y := float64(0), float64(0)
	if source != nil {
		position, _ := source["position"].(map[string]any)
		x = agentMediaNumber(position["x"], 0) + agentMediaNumber(source["width"], 340) + 120
		y = agentMediaNumber(position["y"], 0)
	}
	w, h := op.Spec.Source.Width, op.Spec.Source.Height
	if result != nil {
		w, h = result.Width, result.Height
	}
	metadata := map[string]any{"status": "loading", "prompt": op.Spec.Prompt, "model": op.Spec.Model, "channelId": op.Spec.ChannelID, "imageTaskId": op.TaskID, "imageOperation": map[string]any{"id": op.ID, "kind": op.Kind, "execution": op.Execution, "sourceNodeId": op.SourceNodeID, "sourceStorageKey": op.Spec.Source.StorageKey, "parameters": json.RawMessage(op.Spec.Parameters)}, "naturalWidth": w, "naturalHeight": h}
	if result != nil {
		metadata["status"] = "success"
		metadata["storageKey"] = result.StorageKey
		metadata["mimeType"] = result.MimeType
		metadata["content"] = result.URL
	}
	titles := map[string]string{"camera_reframe": "多角度", "lighting_edit": "打光", "multi_camera_grid": "多机位九宫格", "enhance": "高清增强", "element_edit": "元素编辑", "grid_split": "宫格切片"}
	node := map[string]any{"id": id, "type": "image", "title": titles[op.Kind], "position": map[string]any{"x": x + float64(index%3)*376, "y": y + float64(index/3)*300}, "width": 340, "height": float64(340) * float64(h) / float64(w), "metadata": metadata}
	project["nodes"] = append(agentMediaArray(project["nodes"]), node)
	if source != nil {
		project["connections"] = append(agentMediaArray(project["connections"]), map[string]any{"id": newID("connection"), "fromNodeId": op.SourceNodeID, "toNodeId": id})
	}
}
func CurrentUserImageOperation(ctx context.Context, id string) (model.ImageOperation, error) {
	user, err := imageOperationUser(ctx)
	if err != nil {
		return model.ImageOperation{}, err
	}
	op, err := repository.GetUserImageOperation(user.ID, id)
	if err != nil {
		return op, err
	}
	return reconcileImageOperation(op)
}
func CurrentUserImageOperations(ctx context.Context, projectID string, limit int) ([]model.ImageOperation, error) {
	user, err := imageOperationUser(ctx)
	if err != nil {
		return nil, err
	}
	if projectID == "" {
		return nil, errors.New("缺少项目ID")
	}
	if _, _, err := repository.ProjectImageOperationBundle(user.ID, projectID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	limit = min(limit, 200)
	ops, err := repository.ListUserImageOperations(user.ID, projectID, limit)
	if err != nil {
		return nil, err
	}
	for i, op := range ops {
		ops[i], err = reconcileImageOperation(op)
		if err != nil {
			return nil, err
		}
	}
	return ops, nil
}
func RetryCurrentUserImageOperation(ctx context.Context, id string, revision int) (ImageOperationMutation, error) {
	user, err := imageOperationUser(ctx)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	op, err := CurrentUserImageOperation(ctx, id)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	if op.Status != "failed" && !(op.Execution == "local-transform" && op.Status == "queued") {
		return ImageOperationMutation{}, errors.New("只允许重试失败操作或主动重新执行本地切分")
	}
	spec := op.Spec
	if _, _, _, err := readImageOperationAsset(ctx, spec.Source.StorageKey); err != nil {
		return ImageOperationMutation{}, err
	}
	for _, input := range spec.Inputs {
		if _, _, _, err := readImageOperationAsset(ctx, input.StorageKey); err != nil {
			return ImageOperationMutation{}, err
		}
	}
	return createImageOperationSnapshot(ctx, user, op.ProjectID, op.Kind, spec, op.ID, revision, true)
}
func CompleteCurrentUserLocalImageOperation(ctx context.Context, id string, input ImageOperationLocalInput) (ImageOperationMutation, error) {
	user, err := imageOperationUser(ctx)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	op, err := repository.GetUserImageOperation(user.ID, id)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	if op.Execution != "local-transform" || op.Status != "queued" {
		return ImageOperationMutation{}, errors.New("本地操作已结束或类型不匹配")
	}
	project, flow, err := repository.ProjectImageOperationBundle(user.ID, op.ProjectID)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	if flow.Revision != input.ExpectedFlowRevision {
		return ImageOperationMutation{}, FlowRevisionConflictError{CurrentRevision: flow.Revision}
	}
	raw, err := composeCanvasProject(project, flow)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	var canvas map[string]any
	_ = json.Unmarshal(raw, &canvas)
	switch input.Outcome {
	case "failed":
		op.Status = "failed"
		op.ErrorCode = "LOCAL_TRANSFORM_FAILED"
		op.ErrorMessage = strings.TrimSpace(input.ErrorMessage)
		if op.ErrorMessage == "" {
			op.ErrorMessage = "浏览器本地切分失败"
		}
		if len(op.ErrorMessage) > 4000 {
			return ImageOperationMutation{}, errors.New("错误说明过长")
		}
	case "completed":
		if len(input.Results) != len(op.Spec.Cells) {
			return ImageOperationMutation{}, errors.New("切片数量不匹配")
		}
		byCell := map[int]string{}
		for _, result := range input.Results {
			if _, exists := byCell[result.CellIndex]; exists {
				return ImageOperationMutation{}, errors.New("切片索引重复")
			}
			byCell[result.CellIndex] = result.StorageKey
		}
		source := imageOperationFindNode(canvas, op.SourceNodeID)
		for index, cell := range op.Spec.Cells {
			key, exists := byCell[cell.CellIndex]
			if !exists {
				return ImageOperationMutation{}, errors.New("切片索引不匹配")
			}
			asset, _, _, err := readImageOperationAsset(ctx, key)
			if err != nil {
				return ImageOperationMutation{}, err
			}
			if asset.MimeType != "image/png" || asset.Width != cell.Width || asset.Height != cell.Height {
				return ImageOperationMutation{}, errors.New("切片真实尺寸与像素边界不匹配")
			}
			nodeID := newID("node")
			cellIndex := cell.CellIndex
			result := model.ImageOperationResult{ImageOperationAsset: asset, URL: "/api/files/" + serverStorageObjectID(key) + "/content", NodeID: nodeID, CellIndex: &cellIndex}
			op.Results = append(op.Results, result)
			op.ResultNodeIDs = append(op.ResultNodeIDs, nodeID)
			imageOperationAppendNode(canvas, source, op, nodeID, &result, index)
		}
		op.Status = "completed"
	default:
		return ImageOperationMutation{}, errors.New("本地确认outcome无效")
	}
	op.CompletedAt = now()
	encoded, _ := json.Marshal(canvas)
	nextProject, nextFlow, _, err := splitCanvasProject(encoded, user.ID)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	savedProject, savedFlow, err := repository.CommitImageOperationBundle(nextProject, nextFlow, flow.Revision, op, nil, true)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	result, err := composeCanvasProject(savedProject, savedFlow)
	if err != nil {
		return ImageOperationMutation{}, err
	}
	syncCanvasStorageOrigins(user.ID, op.ProjectID, string(result))
	return ImageOperationMutation{Operation: op, Project: result}, nil
}
func DeleteCurrentUserImageOperation(ctx context.Context, id string) error {
	user, err := imageOperationUser(ctx)
	if err != nil {
		return err
	}
	op, err := repository.GetUserImageOperation(user.ID, id)
	if err != nil {
		return err
	}
	if err := repository.DeleteImageOperation(user.ID, id); err != nil {
		return err
	}
	return releaseUnreferencedStorageObjects(ctx, user.ID, repository.ImageOperationStorageIDs(op))
}
func reconcileImageOperation(op model.ImageOperation) (model.ImageOperation, error) {
	if op.TaskID == "" {
		return op, nil
	}
	task, exists, err := repository.GetUserCanvasImageTask(op.UserID, op.TaskID)
	if err != nil {
		return op, err
	}
	if !exists {
		if op.Status == "queued" || op.Status == "processing" {
			op.Status = "failed"
			op.ErrorCode = "TASK_MISSING"
			op.ErrorMessage = "图片执行记录不存在，请主动重试"
			op.CompletedAt = now()
			if err := repository.UpdateImageOperationProjection(op); err != nil {
				return op, err
			}
		}
		return op, nil
	}
	if task.Status == op.Status {
		return op, nil
	}
	op.Status = task.Status
	op.StartedAt = task.StartedAt
	op.CompletedAt = task.CompletedAt
	if task.Status == "failed" {
		op.ErrorCode = "IMAGE_TASK_FAILED"
		op.ErrorMessage = firstVideoTaskValue(task.Error, task.ErrorDetail)
	}
	if task.Status == "completed" {
		ctx := WithUser(context.Background(), model.AuthUser{ID: op.UserID})
		asset, _, _, err := readImageOperationAsset(ctx, task.StorageKey)
		if err != nil {
			op.Status = "failed"
			op.ErrorCode = "INVALID_IMAGE_OUTPUT"
			op.ErrorMessage = "模型输出图片无法解码"
			task.Status = "failed"
			task.Error = op.ErrorMessage
			task.CompletedAt = now()
			op.CompletedAt = task.CompletedAt
			if err := repository.SaveImageOperationTask(op, task); err != nil {
				return op, err
			}
		} else {
			op.Results = []model.ImageOperationResult{{ImageOperationAsset: asset, URL: task.ImageURL, NodeID: task.NodeID}}
		}
	}
	if err := repository.UpdateImageOperationProjection(op); err != nil {
		return op, err
	}
	return op, nil
}

// No provider POST is replayed after a restart: interrupted work is explicitly failed.
func ReconcileImageOperationsAfterRestart() error {
	ops, err := repository.ListImageOperationsForStorageRefs()
	if err != nil {
		return err
	}
	for _, op := range ops {
		if op.Execution == "local-transform" && op.Status == "queued" {
			op.Status = "failed"
			op.ErrorCode = "LOCAL_EXECUTION_INTERRUPTED"
			op.ErrorMessage = "本地切分未完成，请主动重试"
			op.CompletedAt = now()
			if err := repository.UpdateImageOperationProjection(op); err != nil {
				return err
			}
			continue
		}
		if op.TaskID != "" {
			task, exists, err := repository.GetUserCanvasImageTask(op.UserID, op.TaskID)
			if err != nil {
				return err
			}
			if !exists {
				if op.Status != "completed" && op.Status != "failed" {
					op.Status = "failed"
					op.ErrorCode = "TASK_MISSING"
					op.ErrorMessage = "图片执行记录不存在，请主动重试"
					op.CompletedAt = now()
					if err := repository.UpdateImageOperationProjection(op); err != nil {
						return err
					}
				}
				continue
			}
			if task.Status == "queued" || task.Status == "processing" {
				task.Status = "failed"
				task.Error = "服务重启中断图片请求；未自动重新收费，请确认后重试"
				task.CompletedAt = now()
				if _, err := SaveCanvasImageTask(task); err != nil {
					return err
				}
			}
			if _, err := reconcileImageOperation(op); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
	}
	return nil
}
