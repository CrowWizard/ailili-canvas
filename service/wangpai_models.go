package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/CrowWizard/canvas/model"
)

type wangpaiModelInput struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Label    string   `json:"label"`
	Required bool     `json:"required"`
	Options  []string `json:"options"`
	Default  any      `json:"default"`
	Min      *float64 `json:"min"`
	Max      *float64 `json:"max"`
}

type wangpaiModel struct {
	ID               string              `json:"id"`
	Inputs           []wangpaiModelInput `json:"inputs"`
	PerSecondBilling bool                `json:"perSecondBilling"`
}

type wangpaiDirectoryEntry struct {
	sync.Mutex
	models  []wangpaiModel
	expires time.Time
	err     error
}

var wangpaiDirectoryCache = struct {
	sync.Mutex
	entries map[[32]byte]*wangpaiDirectoryEntry
}{entries: map[[32]byte]*wangpaiDirectoryEntry{}}

// 目录按地址及凭据隔离，最多保留 128 个渠道版本，不保存明文 Key。
func wangpaiDirectorySlot(channel model.ModelChannel) *wangpaiDirectoryEntry {
	key := sha256.Sum256([]byte(BuildModelChannelURL(channel, "/api/v1/models") + "\x00" + channel.APIKey))
	wangpaiDirectoryCache.Lock()
	defer wangpaiDirectoryCache.Unlock()
	if entry := wangpaiDirectoryCache.entries[key]; entry != nil {
		return entry
	}
	if len(wangpaiDirectoryCache.entries) >= 128 {
		for old := range wangpaiDirectoryCache.entries {
			delete(wangpaiDirectoryCache.entries, old)
			break
		}
	}
	entry := &wangpaiDirectoryEntry{}
	wangpaiDirectoryCache.entries[key] = entry
	return entry
}

func loadWangpaiDirectory(ctx context.Context, channel model.ModelChannel, refresh bool) ([]wangpaiModel, error) {
	entry := wangpaiDirectorySlot(channel)
	entry.Lock()
	defer entry.Unlock()
	if !refresh && time.Now().Before(entry.expires) {
		return entry.models, entry.err
	}
	models, err := fetchWangpaiDirectory(ctx, channel)
	if err != nil {
		entry.models, entry.err, entry.expires = nil, err, time.Now().Add(30*time.Second)
		return nil, err
	}
	entry.err = nil
	entry.models, entry.expires = models, time.Now().Add(24*time.Hour)
	return models, nil
}

func fetchWangpaiDirectory(ctx context.Context, channel model.ModelChannel) ([]wangpaiModel, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, BuildModelChannelURL(channel, "/api/v1/models"), nil)
	if err != nil {
		return nil, errors.New("王牌模型目录地址无效")
	}
	SetModelChannelAuthHeader(request, channel)
	client := *adminModelHTTPClient
	if strings.HasPrefix(channel.ID, "agent-byok:") {
		client = *MediaHTTPClientForChannel(channel)
		client.Timeout = 30 * time.Second
	}
	// 不把渠道凭据带入重定向目标，目录异常时直接拒绝。
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, errors.New("读取王牌模型目录失败：网络不可达或请求已取消")
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, (4<<20)+1))
	if err != nil || len(body) > 4<<20 {
		return nil, errors.New("王牌模型目录读取失败或超过大小上限")
	}
	if response.StatusCode != http.StatusOK {
		return nil, readAdminChannelError(nil, response.StatusCode, "读取王牌模型目录失败")
	}
	var payload struct {
		Models []wangpaiModel `json:"models"`
	}
	if json.Unmarshal(body, &payload) != nil || payload.Models == nil {
		return nil, errors.New("王牌模型目录格式无效")
	}
	seen := map[string]bool{}
	for _, item := range payload.Models {
		if strings.TrimSpace(item.ID) == "" {
			continue
		}
		if strings.TrimSpace(item.ID) != item.ID || seen[item.ID] {
			return nil, errors.New("王牌模型目录含无效或重复 ID")
		}
		seen[item.ID] = true
		inputs := map[string]bool{}
		for _, input := range item.Inputs {
			if strings.TrimSpace(input.ID) == "" || inputs[input.ID] {
				return nil, errors.New("王牌模型目录含无效或重复参数 ID")
			}
			inputs[input.ID] = true
		}
	}
	return payload.Models, nil
}

func wangpaiModelForChannel(ctx context.Context, channel model.ModelChannel, name string) (wangpaiModel, error) {
	models, err := loadWangpaiDirectory(ctx, channel, false)
	if err != nil {
		return wangpaiModel{}, err
	}
	upstream := channel.UpstreamModel(name)
	for _, item := range models {
		if item.ID == upstream {
			if len(item.Inputs) == 0 {
				return item, errors.New("王牌模型目录缺少参数 schema")
			}
			return item, nil
		}
	}
	return wangpaiModel{}, errors.New("王牌模型当前不可用，请重新读取渠道模型目录")
}

// 后台手动读取时强制刷新；提交复用同一目录，支持稳定短 ID 和 wp_ 别名。
func fetchWangpaiAdminChannelModels(channel model.ModelChannel) ([]string, error) {
	models, err := loadWangpaiDirectory(context.Background(), channel, true)
	if err != nil {
		return nil, err
	}
	result := []string{}
	for _, item := range models {
		if id := strings.TrimSpace(item.ID); id != "" {
			result = append(result, id)
		}
	}
	sort.Strings(result)
	return result, nil
}
