package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/hurtener/Harbor/sdk/artifacts"
	"github.com/hurtener/Harbor/sdk/assemble"
	"github.com/hurtener/Harbor/sdk/identity"
)

func admitAgentLocalProject(p CanvasAgentPrincipal, s model.CanvasAssistantSession, submitted map[string]any) (map[string]any, error) {
	if _, ok := submitted["nodes"].([]any); !ok {
		return nil, errors.New("本地画布节点无效")
	}
	if _, ok := submitted["connections"].([]any); !ok {
		return nil, errors.New("本地画布连线无效")
	}
	current, found, e := repository.GetCanvasAgentWorkspace(agentScope(p), s.ProjectID)
	if e != nil {
		return nil, e
	}
	revision := agentNumber(submitted["flowRevision"])
	if found && revision != current.Revision {
		return nil, FlowRevisionConflictError{CurrentRevision: current.Revision}
	}
	if !found {
		current = model.CanvasAgentWorkspace{Scope: agentScope(p), ProjectID: s.ProjectID, Revision: revision, ExpiresAt: s.ExpiresAt}
	}
	project := sanitizeAgentProject(submitted)
	project["flowRevision"] = current.Revision
	current.Project = agentJSON(project)
	current.UpdatedAt = agentNow()
	expected := current.Revision
	if !found {
		expected = -1
	}
	if _, e = repository.SaveCanvasAgentWorkspace(current, expected); e != nil {
		return nil, e
	}
	return project, nil
}
func sanitizeAgentProject(project map[string]any) map[string]any {
	// Only business canvas data is retained. Client workspace config, histories and provider credentials are not a server input.
	out := map[string]any{}
	for _, key := range []string{"id", "title", "createdAt", "updatedAt", "flowId", "flowRevision", "nodes", "connections", "autoTitlePending"} {
		if v, ok := project[key]; ok {
			out[key] = agentBusinessValue(v)
		}
	}
	return out
}
func agentBusinessValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, value := range x {
			key := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(k, "_", ""), "-", ""))
			switch key {
			case "apikey", "authorization", "password", "credential", "credentials", "token", "accesstoken", "refreshtoken", "config", "localchannels", "publicchannels", "protocolmessages", "contextcheckpoint":
				continue
			}
			out[k] = agentBusinessValue(value)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, value := range x {
			out[i] = agentBusinessValue(value)
		}
		return out
	default:
		return v
	}
}
func persistAgentProject(ctx context.Context, p CanvasAgentPrincipal, s model.CanvasAssistantSession, project, previous map[string]any) (map[string]any, error) {
	project["updatedAt"] = agentNow()
	expected := agentNumber(project["flowRevision"])
	if s.Local {
		w, ok, e := repository.GetCanvasAgentWorkspace(agentScope(p), s.ProjectID)
		if e != nil {
			return nil, e
		}
		if !ok {
			return nil, errors.New("本地工作区已过期")
		}
		if w.Revision != expected {
			return nil, FlowRevisionConflictError{CurrentRevision: w.Revision}
		}
		project["flowRevision"] = expected + 1
		w.Revision = expected + 1
		w.Project = agentJSON(project)
		w.UpdatedAt = agentNow()
		if _, e = repository.SaveCanvasAgentWorkspace(w, expected); e != nil {
			project["flowRevision"] = expected
			return nil, e
		}
		return agentObject(w.Project), nil
	}
	saveCtx := WithUser(ctx, model.AuthUser{ID: p.UserID})
	if agentNumber(previous["graphVersion"]) == 1 {
		return persistAgentCanvasGraph(saveCtx, s.ProjectID, project, previous)
	}
	raw, e := SaveCurrentUserCanvasProject(saveCtx, []byte(agentJSON(project)), expected, "agent")
	if e != nil {
		return nil, e
	}
	confirmed := agentObject(string(raw))
	metadata := map[string]any{"metadataRevision": confirmed["metadataRevision"]}
	for _, key := range []string{"title", "cover", "autoTitlePending"} {
		if next, ok := project[key]; ok && !canvasJSONEqual(agentJSON(previous[key]), agentJSON(next)) {
			metadata[key] = next
		}
	}
	if len(metadata) > 1 {
		raw, e = SaveCurrentUserCanvasMetadata(saveCtx, s.ProjectID, []byte(agentJSON(metadata)))
		if e != nil {
			return nil, e
		}
	}
	patch, e := canvasNodeWorkspaceDiff([]byte(agentJSON(previous["nodes"])), []byte(agentJSON(project["nodes"])))
	if e != nil {
		return nil, e
	}
	if len(patch) > 0 {
		encoded, _ := json.Marshal(patch)
		raw, e = SaveCurrentUserCanvasWorkspace(saveCtx, s.ProjectID, encoded)
		if e != nil {
			return nil, e
		}
	}
	return agentObject(string(raw)), nil
}
func bindCanvasAgentPersistence(r *canvasAgentRun, exec *AgentExecution, p CanvasAgentPrincipal) {
	// Callers already hold exec.Mu. The separate projection mutex never reaches back into business state.
	scopeSession := r.session
	exec.Checkpoint = r.checkpoint
	exec.PersistCheckpoint = func(ctx context.Context) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.run.Checkpoint = canvasAgentCheckpointJSON(exec.Checkpoint)
		return r.publishLocked("checkpoint", map[string]any{"lastCompletedStep": exec.Checkpoint.LastCompletedStep})
	}
	exec.Progress = r.recordActionProgress
	exec.Persist = func(ctx context.Context, project, state map[string]any) error {
		r.mu.Lock()
		previous := agentObject(r.run.Project)
		r.mu.Unlock()
		current, e := persistAgentProject(ctx, p, scopeSession, project, previous)
		if e != nil {
			return e
		}
		for k := range project {
			delete(project, k)
		}
		for k, v := range current {
			project[k] = v
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		r.run.Project = agentJSON(project)
		r.run.State = agentJSON(state)
		return r.publishLocked("canvas", map[string]any{"project": project, "state": state})
	}
	exec.Emit = func(kind string, data any) {
		if kind == "canvas" {
			return
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		_ = r.publishLocked(kind, data)
	}
	exec.PersistMedia = func(ctx context.Context, patches []map[string]any) (map[string]any, error) {
		for range 6 {
			var current map[string]any
			var e error
			if scopeSession.Local {
				w, ok, err := repository.GetCanvasAgentWorkspace(agentScope(p), scopeSession.ProjectID)
				if err != nil {
					return nil, err
				}
				if !ok {
					return nil, errors.New("本地工作区已过期")
				}
				current = agentObject(w.Project)
			} else {
				current, e = loadAgentSyncedProject(p.UserID, scopeSession.ProjectID)
				if e != nil {
					return nil, e
				}
			}
			if agentNumber(current["graphVersion"]) == 1 {
				return current, nil
			}
			previous := agentObject(agentJSON(current))
			applied := mergeAgentMediaPatches(current, patches)
			if len(applied) == 0 {
				return current, nil
			}
			committed, e := persistAgentProject(ctx, p, scopeSession, current, previous)
			if e != nil {
				var conflict FlowRevisionConflictError
				if errors.As(e, &conflict) || errors.Is(e, repository.ErrFlowRevisionConflict) {
					continue
				}
				return nil, e
			}
			state, e := repository.UpdateCanvasAgentMediaState(scopeSession.ID, applied)
			if e != nil {
				return nil, e
			}
			r.mu.Lock()
			r.run.Project = agentJSON(committed)
			r.run.State = state
			e = r.publishLocked("canvas", map[string]any{"project": committed, "state": agentObject(state)})
			if e == nil {
				e = r.publishLocked("snapshot", nil)
			}
			r.mu.Unlock()
			if e != nil {
				return nil, e
			}
			return committed, nil
		}
		return nil, errors.New("媒体结果提交遇到持续画布版本冲突")
	}
}
func mergeAgentMediaPatches(project map[string]any, patches []map[string]any) []map[string]any {
	allowed := map[string]bool{}
	for _, k := range []string{"status", "progress", "content", "storageKey", "mimeType", "bytes", "naturalWidth", "naturalHeight", "durationMs", "originalDurationMs", "subtitleStorageKey", "subtitleUrl", "downloadStorageKey", "downloadUrl", "downloadMimeType", "errorDetails", "imageTaskId", "imageTaskResultId", "audioTaskId", "audioTaskResultId", "videoTaskId", "videoTaskVideoId", "startedAt", "panoramaProjection"} {
		allowed[k] = true
	}
	applied := []map[string]any{}
	nodes, _ := project["nodes"].([]any)
	for _, patch := range patches {
		for _, item := range nodes {
			node, ok := item.(map[string]any)
			if !ok || agentString(node["id"]) != agentString(patch["id"]) {
				continue
			}
			metadata, _ := node["metadata"].(map[string]any)
			if metadata == nil {
				metadata = map[string]any{}
				node["metadata"] = metadata
			}
			incoming, _ := patch["metadata"].(map[string]any)
			matches := true
			for _, key := range []string{"imageTaskId", "videoTaskId", "audioTaskId"} {
				if next := agentString(incoming[key]); next != "" {
					if old := agentString(metadata[key]); old != "" && old != next {
						matches = false
					}
				}
			}
			if !matches {
				continue
			}
			for k, v := range incoming {
				if allowed[k] {
					metadata[k] = v
				}
			}
			freeResize, _ := metadata["freeResize"].(bool)
			if !freeResize {
				oldW, oldH := agentFloat(node["width"]), agentFloat(node["height"])
				newW, newH := agentFloat(patch["width"]), agentFloat(patch["height"])
				position, _ := node["position"].(map[string]any)
				if newW > 0 {
					node["width"] = newW
					if position != nil {
						position["x"] = agentFloat(position["x"]) + (oldW-newW)/2
					}
				}
				if newH > 0 {
					node["height"] = newH
					if position != nil {
						position["y"] = agentFloat(position["y"]) + (oldH-newH)/2
					}
				}
			}
			applied = append(applied, patch)
		}
	}
	return applied
}
func agentFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	}
	return 0
}

func prepareAgentReferences(ctx context.Context, stack *assemble.Stack, id identity.Identity, runID string, exec *AgentExecution, refs []map[string]any) ([]string, string, error) {
	if len(refs) > 64 {
		return nil, "", errors.New("单轮引用最多 64 个")
	}
	ids := []string{}
	descriptions := []map[string]any{}
	scope := artifacts.ArtifactScope{TenantID: id.TenantID, UserID: id.UserID, SessionID: id.SessionID, TaskID: runID}
	for _, ref := range refs {
		nodeID := agentString(ref["id"])
		kind := agentString(ref["type"])
		description := map[string]any{"nodeId": nodeID, "type": kind, "title": agentString(ref["title"]), "text": agentString(ref["text"])}
		// Existing nodes remain the authoritative source for synced canvas references.
		if !exec.Local {
			for _, node := range canvasNodes(exec.Project) {
				if agentString(node["id"]) == nodeID {
					description["title"] = node["title"]
					metadata, _ := node["metadata"].(map[string]any)
					if kind == "text" {
						description["text"] = metadata["content"]
					}
					break
				}
			}
		}
		imageURL := agentString(ref["dataUrl"])
		if imageURL == "" {
			imageURL = agentString(ref["url"])
		}
		if imageURL != "" && (kind == "image" || kind == "panorama") {
			data, mime, e := readAgentReferenceImage(ctx, imageURL)
			if e != nil {
				return nil, "", e
			}
			artifact, e := stack.Artifacts.PutBytes(ctx, scope, data, artifacts.PutOpts{MimeType: mime, Filename: "reference-image", Namespace: "canvas-agent-input", Source: map[string]any{"nodeId": nodeID}})
			if e != nil {
				return nil, "", e
			}
			ids = append(ids, artifact.ID)
			description["artifactId"] = artifact.ID
		}
		descriptions = append(descriptions, description)
	}
	nodes := canvasNodes(exec.Project)
	summaries := make([]any, 0, min(len(nodes), 120))
	for _, node := range nodes[:min(len(nodes), 120)] {
		summaries = append(summaries, canvasNodeSummary(node))
	}
	return ids, agentJSON(map[string]any{"project": map[string]any{"id": exec.Project["id"], "title": exec.Project["title"], "flowRevision": exec.Project["flowRevision"], "nodes": summaries}, "selectedNodeIds": exec.SelectedNodeIDs, "references": descriptions, "state": exec.State}), nil
}
func readAgentReferenceImage(ctx context.Context, source string) ([]byte, string, error) {
	var data []byte
	mime := ""
	if strings.HasPrefix(source, "data:") {
		comma := strings.IndexByte(source, ',')
		if comma < 0 || !strings.Contains(source[:comma], ";base64") {
			return nil, "", errors.New("图片引用编码无效")
		}
		mime = strings.TrimSuffix(strings.TrimPrefix(source[:comma], "data:"), ";base64")
		if len(source) > 20*1024*1024 {
			return nil, "", errors.New("图片引用过大")
		}
		var e error
		data, e = base64.StdEncoding.DecodeString(source[comma+1:])
		if e != nil {
			return nil, "", errors.New("图片引用编码无效")
		}
	} else {
		u, e := url.Parse(source)
		if e != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, "", errors.New("图片引用地址无效")
		}
		request, e := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
		if e != nil {
			return nil, "", e
		}
		response, e := SafeProxyHTTPClient().Do(request)
		if e != nil {
			return nil, "", errors.New("无法读取图片引用")
		}
		defer response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return nil, "", errors.New("图片引用不可读取")
		}
		data, e = io.ReadAll(io.LimitReader(response.Body, 15*1024*1024+1))
		if e != nil {
			return nil, "", e
		}
		mime = response.Header.Get("Content-Type")
	}
	if len(data) == 0 || len(data) > 15*1024*1024 {
		return nil, "", errors.New("图片引用内容为空或过大")
	}
	detected := http.DetectContentType(data)
	if !strings.HasPrefix(detected, "image/") {
		return nil, "", errors.New("引用内容不是图片")
	}
	if !strings.HasPrefix(mime, "image/") {
		mime = detected
	}
	return data, mime, nil
}
