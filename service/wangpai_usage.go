package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

type wangpaiUsageDay struct {
	Date         string `json:"date"`
	Total        int    `json:"total"`
	Done         int    `json:"done"`
	Failed       int    `json:"failed"`
	Processing   int    `json:"processing"`
	CreditsSpent int64  `json:"creditsSpent"`
}

func wangpaiGet(channel model.ModelChannel, path string, out any) error {
	request, err := http.NewRequest(http.MethodGet, BuildModelChannelURL(channel, path), nil)
	if err != nil {
		return err
	}
	SetModelChannelAuthHeader(request, channel)
	response, err := upstreamUsageHTTPClient.Do(request)
	if err != nil {
		return fmt.Errorf("王牌 AI 请求失败: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("王牌 AI 接口返回 HTTP %d", response.StatusCode)
	}
	if json.Unmarshal(body, out) != nil {
		return errors.New("王牌 AI 响应格式无效")
	}
	return nil
}

// syncWangpaiUsage 拉取当月逐日用量并按渠道+日期覆盖保存；对账差异由上游 done/creditsSpent 的快照语义决定，不在此判错。
func syncWangpaiUsage(channel model.ModelChannel) error {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return err
	}
	var payload struct {
		Usage struct {
			Days []wangpaiUsageDay `json:"days"`
		} `json:"usage"`
	}
	if err := wangpaiGet(channel, "/api/v1/usage?month="+time.Now().In(location).Format("2006-01"), &payload); err != nil {
		return err
	}
	syncedAt := time.Now().UTC().Format(time.RFC3339)
	items := make([]model.WangpaiUsageDay, 0, len(payload.Usage.Days))
	for _, day := range payload.Usage.Days {
		items = append(items, model.WangpaiUsageDay{ID: channel.ID + ":" + day.Date, ChannelID: channel.ID, Date: day.Date, Total: day.Total, Done: day.Done, Failed: day.Failed, Processing: day.Processing, CreditsSpent: day.CreditsSpent, SyncedAt: syncedAt})
	}
	if err := repository.UpsertWangpaiUsageDays(items); err != nil {
		return err
	}
	state, err := repository.GetUpstreamUsageSyncState(channel.ID)
	if err != nil {
		return err
	}
	state.LastSuccess, state.LastError = time.Now().Unix(), ""
	return repository.SaveUpstreamUsageSyncState(state)
}
