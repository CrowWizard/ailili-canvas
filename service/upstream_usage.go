package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/robfig/cron/v3"
)

var (
	upstreamUsageCron          *cron.Cron
	upstreamUsageOnce          sync.Once
	upstreamUsageMu            sync.Mutex
	upstreamUsageHTTPClient                       = &http.Client{Timeout: 30 * time.Second}
	upstreamUsageWebhookClient usageWebhookClient = upstreamUsageHTTPClient
)

type usageWebhookClient interface {
	Do(*http.Request) (*http.Response, error)
}

type newAPIUsageResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    []struct {
		ID        int64  `json:"id"`
		Type      int    `json:"type"`
		Content   string `json:"content"`
		ModelName string `json:"model_name"`
		Quota     int64  `json:"quota"`
		CreatedAt int64  `json:"created_at"`
	} `json:"data"`
}

func validateUsageWebhookResponse(statusCode int, body []byte) error {
	if statusCode < 200 || statusCode >= 300 {
		return fmt.Errorf("Webhook 返回 HTTP %d", statusCode)
	}
	var result struct {
		ErrCode int    `json:"errcode"`
		Code    int    `json:"code"`
		Message string `json:"errmsg"`
	}
	if json.Unmarshal(body, &result) == nil && (result.ErrCode != 0 || result.Code != 0) {
		return fmt.Errorf("Webhook 拒绝消息: %s", strings.TrimSpace(result.Message))
	}
	return nil
}

func StartUpstreamUsageScheduler() {
	upstreamUsageOnce.Do(func() {
		location, err := time.LoadLocation("Asia/Shanghai")
		if err != nil {
			return
		}
		upstreamUsageCron = cron.New(cron.WithLocation(location))
		upstreamUsageCron.Start()
	})
	RefreshUpstreamUsageScheduler()
}

func RefreshUpstreamUsageScheduler() {
	upstreamUsageMu.Lock()
	defer upstreamUsageMu.Unlock()
	if upstreamUsageCron == nil {
		return
	}
	for _, entry := range upstreamUsageCron.Entries() {
		upstreamUsageCron.Remove(entry.ID)
	}
	settings, err := repository.GetSettings()
	if err != nil {
		return
	}
	private := normalizePrivateSetting(settings.Private)
	if !private.UsageReport.Enabled {
		return
	}
	cronSpec := strings.TrimSpace(private.UsageReport.SyncCron)
	if cronSpec == "" {
		cronSpec = "*/10 * * * *"
	}
	if _, err := upstreamUsageCron.AddFunc(cronSpec, func() {
		if err := SyncAllUpstreamUsage(); err != nil {
			log.Printf("upstream usage sync failed: %v", err)
		}
	}); err != nil {
		log.Printf("invalid upstream usage sync cron %q: %v", cronSpec, err)
	}
	dailyCron := strings.TrimSpace(private.UsageReport.DailyCron)
	if dailyCron == "" {
		dailyCron = "0 9 * * *"
	}
	if private.UsageReport.Enabled && (private.UsageReport.DailyEnabled == nil || *private.UsageReport.DailyEnabled) {
		if _, err := upstreamUsageCron.AddFunc(dailyCron, SendPreviousDayUsageReport); err != nil {
			log.Printf("invalid upstream usage daily cron %q: %v", dailyCron, err)
		}
	}
}

func SyncAllUpstreamUsage() error {
	settings, err := repository.GetSettings()
	if err != nil {
		return err
	}
	var failures []string
	enabled := 0
	for _, channel := range normalizePrivateSetting(settings.Private).Channels {
		if !channel.Enabled || !channel.UpstreamUsage.Enabled {
			continue
		}
		enabled++
		if err := SyncChannelUpstreamUsage(channel); err != nil {
			failures = append(failures, channel.Name+": "+err.Error())
			state, _ := repository.GetUpstreamUsageSyncState(channel.ID)
			state.ChannelID, state.LastError = channel.ID, err.Error()
			_ = repository.SaveUpstreamUsageSyncState(state)
		}
	}
	if enabled == 0 {
		return errors.New("没有已启用上游统计的渠道，请先保存并启用渠道统计")
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}

func UpstreamUsageStatus() (map[string]any, error) {
	states, err := repository.ListUpstreamUsageSyncStates()
	if err != nil {
		return nil, err
	}
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return nil, err
	}
	end := time.Now().In(location)
	start := shanghaiMidnight(end).AddDate(0, 0, -1)
	logs, err := repository.ListUpstreamUsageLogs(start.Unix(), end.Unix())
	if err != nil {
		return nil, err
	}
	return map[string]any{"logs": logs, "states": states}, nil
}

func SyncChannelUpstreamUsage(channel model.ModelChannel) error {
	if strings.TrimSpace(channel.ID) == "" || strings.TrimSpace(channel.BaseURL) == "" || strings.TrimSpace(channel.APIKey) == "" {
		return errors.New("渠道统计配置不完整")
	}
	if IsWangpaiChannel(channel) {
		return syncWangpaiUsage(channel)
	}
	state, err := repository.GetUpstreamUsageSyncState(channel.ID)
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	overlapMinutes := channel.UpstreamUsage.OverlapMinutes
	if overlapMinutes < 1 || overlapMinutes > 1440 {
		overlapMinutes = 10
	}
	start := state.LastSuccess - int64((time.Duration(overlapMinutes) * time.Minute).Seconds())
	if start <= 0 {
		start = now - 24*60*60
	}
	pageSize := channel.UpstreamUsage.PageSize
	if pageSize < 1 || pageSize > 1000 {
		pageSize = 100
	}
	request, err := buildUpstreamUsageRequest(channel, start, now, pageSize)
	if err != nil {
		return err
	}
	SetModelChannelAuthHeader(request, channel)
	response, err := upstreamUsageHTTPClient.Do(request)
	if err != nil {
		return fmt.Errorf("new-api 日志请求失败: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("new-api 日志接口返回 HTTP %d", response.StatusCode)
	}
	var payload newAPIUsageResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return errors.New("new-api 日志响应格式无效")
	}
	if !payload.Success {
		return errors.New("new-api 日志查询失败: " + strings.TrimSpace(payload.Message))
	}
	items := make([]model.UpstreamUsageLog, 0, len(payload.Data))
	for _, record := range payload.Data {
		if record.ID <= 0 || record.CreatedAt <= 0 {
			return errors.New("new-api 返回了无效日志 ID 或时间戳")
		}
		if record.CreatedAt < start || record.CreatedAt > now {
			continue
		}
		items = append(items, model.UpstreamUsageLog{ID: fmt.Sprintf("%s:%d", channel.ID, record.ID), ChannelID: channel.ID, ChannelName: channel.Name, UpstreamLogID: record.ID, Type: record.Type, Content: record.Content, ModelName: record.ModelName, Quota: record.Quota, CreatedAt: record.CreatedAt, SyncedAt: time.Now().UTC().Format(time.RFC3339)})
	}
	if _, err := repository.InsertUpstreamUsageLogs(items); err != nil {
		return err
	}
	checkUpstreamUsageThreshold(channel)
	if len(payload.Data) >= pageSize {
		return errors.New("new-api 返回数量达到 page_size，可能存在未同步分页；请缩短同步周期或调大 page_size")
	}
	state.LastSuccess, state.LastError = now, ""
	return repository.SaveUpstreamUsageSyncState(state)
}

func buildUpstreamUsageRequest(channel model.ModelChannel, start, end int64, pageSize int) (*http.Request, error) {
	root, err := url.Parse(strings.TrimRight(channel.BaseURL, "/"))
	if err != nil {
		return nil, errors.New("new-api 日志地址无效")
	}
	root.Path = strings.TrimSuffix(strings.TrimRight(root.Path, "/"), "/v1") + "/api/log/token"
	query := root.Query()
	query.Set("type", "2")
	query.Set("start_timestamp", fmt.Sprint(start))
	query.Set("end_timestamp", fmt.Sprint(end))
	query.Set("page_size", fmt.Sprint(pageSize))
	root.RawQuery = query.Encode()
	request, err := http.NewRequest(http.MethodGet, root.String(), nil)
	if err != nil {
		return nil, err
	}
	SetModelChannelAuthHeader(request, channel)
	return request, nil
}

func SendPreviousDayUsageReport() {
	settings, err := repository.GetSettings()
	if err != nil {
		return
	}
	private := normalizePrivateSetting(settings.Private)
	if !private.UsageReport.Enabled || private.UsageReport.DailyEnabled == nil || !*private.UsageReport.DailyEnabled || private.UsageReport.WebhookURL == "" {
		return
	}
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return
	}
	end := shanghaiMidnight(time.Now().In(location))
	start := end.AddDate(0, 0, -1)
	logs, err := repository.ListUpstreamUsageLogs(start.Unix(), end.Unix())
	if err != nil {
		return
	}
	added, recharged, consumed, err := repository.CreditLogTotals(start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339))
	if err != nil {
		return
	}
	var upstreamTotal int64
	byChannel := map[string]int64{}
	byModel := map[string]int64{}
	for _, item := range logs {
		upstreamTotal += item.Quota
		byChannel[item.ChannelName] += item.Quota
		byModel[item.ModelName] += item.Quota
	}
	var report strings.Builder
	fmt.Fprintf(&report, "【每日消耗报告】\n日期：%s\n充值算力点：%d\n其他算力点增加：%d\n算力点消费：%d\n上游消耗合计：%d\n", start.Format("2006-01-02"), recharged, added-recharged, consumed, upstreamTotal)
	fmt.Fprintln(&report, "上游渠道：")
	for channel, quota := range byChannel {
		fmt.Fprintf(&report, "- %s：%d\n", channel, quota)
	}
	fmt.Fprintln(&report, "上游模型：")
	for modelName, quota := range byModel {
		fmt.Fprintf(&report, "- %s：%d\n", modelName, quota)
	}
	period := start.Format("2006-01-02")
	if err := deliverUsageReport(private.UsageReport.WebhookURL, "daily", period, "", report.String()); err != nil {
		log.Printf("upstream usage daily report failed: %v", err)
	}
}

func deliverUsageReport(target, kind, period, channelID, content string) error {
	parsed, err := url.Parse(target)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return errors.New("Webhook URL 无效")
	}
	claimedAt := time.Now().UTC().Format(time.RFC3339Nano)
	claimed, err := repository.ClaimUsageReportDelivery(model.UsageReportDelivery{ID: newID("usage-report"), Kind: kind, Period: period, ChannelID: channelID}, claimedAt, time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339Nano))
	if err != nil || !claimed {
		return err
	}
	finish := func(sentAt, lastError string) error {
		return repository.FinishUsageReportDelivery(kind, period, channelID, claimedAt, sentAt, lastError)
	}
	body, _ := json.Marshal(map[string]string{"msgtype": "text", "text": content, "content": content})
	ctx, cancel := context.WithTimeout(context.Background(), upstreamUsageHTTPClient.Timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, parsed.String(), bytes.NewReader(body))
	if err != nil {
		_ = finish("", err.Error())
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := upstreamUsageWebhookClient.Do(request)
	if err != nil {
		_ = finish("", err.Error())
		return err
	}
	defer response.Body.Close()
	responseBody, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if readErr != nil {
		_ = finish("", readErr.Error())
		return readErr
	}
	if err := validateUsageWebhookResponse(response.StatusCode, responseBody); err != nil {
		_ = finish("", err.Error())
		return err
	}
	if err := finish(time.Now().UTC().Format(time.RFC3339), ""); err != nil {
		return fmt.Errorf("Webhook 已响应成功，但记录投递状态失败: %w", err)
	}
	return nil
}

func checkUpstreamUsageThreshold(channel model.ModelChannel) {
	if !channel.UpstreamUsage.Enabled || channel.UpstreamUsage.DailyThreshold <= 0 {
		return
	}
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return
	}
	now := time.Now().In(location)
	start := shanghaiMidnight(now)
	items, err := repository.ListUpstreamUsageLogs(start.Unix(), now.Unix())
	if err != nil {
		return
	}
	var total int64
	for _, item := range items {
		if item.ChannelID == channel.ID {
			total += item.Quota
		}
	}
	if total < channel.UpstreamUsage.DailyThreshold {
		return
	}
	settings, err := repository.GetSettings()
	if err != nil {
		return
	}
	config := normalizePrivateSetting(settings.Private).UsageReport
	if !config.Enabled || config.ThresholdAlertsEnabled == nil || !*config.ThresholdAlertsEnabled || config.WebhookURL == "" {
		return
	}
	period := now.Format("2006-01-02")
	text := fmt.Sprintf("【上游消耗告警】\n渠道：%s\n日期：%s\n当前消耗：%d\n阈值：%d", channel.Name, period, total, channel.UpstreamUsage.DailyThreshold)
	if err := deliverUsageReport(config.WebhookURL, "threshold", period, channel.ID, text); err != nil {
		log.Printf("upstream usage threshold alert failed for channel %s: %v", channel.ID, err)
	}
}

func shanghaiMidnight(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, value.Location())
}
