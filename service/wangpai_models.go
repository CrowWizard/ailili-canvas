package service

import (
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/CrowWizard/canvas/model"
)

// fetchWangpaiAdminChannelModels 读取王牌 AI 的 /api/v1/models，返回该 Key 可用的 wp_ 模型 ID。
func fetchWangpaiAdminChannelModels(channel model.ModelChannel) ([]string, error) {
	request, err := http.NewRequest(http.MethodGet, BuildModelChannelURL(channel, "/api/v1/models"), nil)
	if err != nil {
		return nil, err
	}
	SetModelChannelAuthHeader(request, channel)
	response, err := adminModelHTTPClient.Do(request)
	if err != nil {
		return nil, safeMessageError{message: "读取模型失败：上游接口无响应或网络不可达"}
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if response.StatusCode >= http.StatusBadRequest {
		return nil, readAdminChannelError(body, response.StatusCode, "读取模型失败")
	}
	var payload struct {
		Models []struct {
			ID string `json:"id"`
		} `json:"models"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return nil, safeMessageError{message: "读取模型失败：王牌 AI 响应格式无效"}
	}
	result := make([]string, 0, len(payload.Models))
	for _, item := range payload.Models {
		if id := strings.TrimSpace(item.ID); id != "" {
			result = append(result, id)
		}
	}
	sort.Strings(result)
	return result, nil
}
