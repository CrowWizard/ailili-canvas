package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/CrowWizard/ailili-canvas/config"
)

var redisClient *redis.Client

const redisKeyPrefix = "infinite-canvas"

func InitRedis() error {
	options, err := redis.ParseURL(config.Cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("parse Redis URL: %w", err)
	}
	redisClient = redis.NewClient(options)
	if err := redisClient.Ping(context.Background()).Err(); err != nil {
		return fmt.Errorf("connect Redis: %w", err)
	}
	return nil
}

func redisKey(parts ...string) string {
	values := make([]string, 0, len(parts)+1)
	values = append(values, redisKeyPrefix)
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			values = append(values, part)
		}
	}
	return strings.Join(values, ":")
}

// allowFixedWindow atomically increments a fixed-window counter and restores
// the counter when the request exceeds the configured limit.
func allowFixedWindow(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	if redisClient == nil {
		return false, fmt.Errorf("Redis 客户端未初始化")
	}
	seconds := int(window / time.Second)
	if limit <= 0 || seconds <= 0 {
		return false, fmt.Errorf("Redis 限流参数无效")
	}

	count, err := redisClient.Eval(ctx, `
local count = redis.call("INCR", KEYS[1])
if count == 1 then redis.call("EXPIRE", KEYS[1], ARGV[1]) end
if count > tonumber(ARGV[2]) then
  redis.call("DECR", KEYS[1])
  return 0
end
return 1
`, []string{key}, seconds, limit).Int()
	if err != nil {
		return false, err
	}
	return count == 1, nil
}
