package config

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	Port                         string `env:"PORT" envDefault:"8080"`
	AdminUsername                string `env:"ADMIN_USERNAME" envDefault:"admin"`
	AdminPassword                string `env:"ADMIN_PASSWORD" envDefault:"infinite-canvas"`
	JWTSecret                    string `env:"JWT_SECRET" envDefault:"infinite-canvas"`
	JWTExpireHours               int    `env:"JWT_EXPIRE_HOURS" envDefault:"168"`
	MediaBrowserTTLSeconds       int    `env:"MEDIA_BROWSER_TTL_SECONDS" envDefault:"1800"`
	MediaUpstreamTTLSeconds      int    `env:"MEDIA_UPSTREAM_TTL_SECONDS" envDefault:"7200"`
	StorageDriver                string `env:"STORAGE_DRIVER" envDefault:"postgres"`
	StorageProvider              string `env:"STORAGE_PROVIDER" envDefault:"s3"`
	StorageEndpoint              string `env:"STORAGE_ENDPOINT"`
	StoragePresignEndpoint       string `env:"STORAGE_PRESIGN_ENDPOINT"`
	StorageRegion                string `env:"STORAGE_REGION" envDefault:"us-east-1"`
	StorageBucket                string `env:"STORAGE_BUCKET"`
	StorageAccessKey             string `env:"STORAGE_ACCESS_KEY"`
	StorageSecretKey             string `env:"STORAGE_SECRET_KEY"`
	StoragePathStyle             bool   `env:"STORAGE_USE_PATH_STYLE" envDefault:"true"`
	StorageNormalizePublicURL    bool   `env:"STORAGE_NORMALIZE_PUBLIC_URLS" envDefault:"false"`
	StoragePublicURL             string `env:"STORAGE_PUBLIC_BASE_URL"`
	VideoReferenceInputMode      string `env:"VIDEO_REFERENCE_INPUT_MODE" envDefault:"url"`
	PublicBaseURL                string `env:"PUBLIC_BASE_URL"`
	DatabaseDSN                  string `env:"DATABASE_DSN" envDefault:"host=127.0.0.1 user=infinite_canvas password=infinite_canvas dbname=infinite_canvas port=5432 sslmode=disable"`
	DatabaseSlowQueryThresholdMS int    `env:"DATABASE_SLOW_QUERY_THRESHOLD_MS" envDefault:"200"`
	AILogDir                     string `env:"AI_LOG_DIR" envDefault:"data/logs/ai-calls"`
	CredentialKey                string `env:"USER_CREDENTIAL_ENCRYPTION_KEY"`
	RedisURL                     string `env:"REDIS_URL" envDefault:"redis://127.0.0.1:6379/0"`
	VolcengineASRAPIKey          string `env:"VOLCENGINE_ASR_API_KEY"`
	VolcengineASRResourceID      string `env:"VOLCENGINE_ASR_RESOURCE_ID"`
}

var Cfg Config

func Load() error {
	_ = godotenv.Load()
	if err := env.Parse(&Cfg); err != nil {
		return err
	}
	if err := Cfg.ValidateMediaTTLs(); err != nil {
		return err
	}
	if err := Cfg.ValidateDatabaseSlowLog(); err != nil {
		return err
	}
	if strings.TrimSpace(Cfg.CredentialKey) == "" {
		return fmt.Errorf("USER_CREDENTIAL_ENCRYPTION_KEY is required")
	}
	if strings.TrimSpace(Cfg.JWTSecret) == "" || Cfg.JWTSecret == "infinite-canvas" {
		secret, err := randomSecret()
		if err != nil {
			return err
		}
		Cfg.JWTSecret = secret
	}
	return nil
}

func (c Config) ValidateMediaTTLs() error {
	if c.MediaBrowserTTLSeconds < 1 || c.MediaBrowserTTLSeconds > 86400 {
		return fmt.Errorf("MEDIA_BROWSER_TTL_SECONDS must be between 1 and 86400")
	}
	if c.MediaUpstreamTTLSeconds < 1 || c.MediaUpstreamTTLSeconds > 604800 {
		return fmt.Errorf("MEDIA_UPSTREAM_TTL_SECONDS must be between 1 and 604800")
	}
	return nil
}

func (c Config) ValidateDatabaseSlowLog() error {
	if c.DatabaseSlowQueryThresholdMS < 1 || int64(c.DatabaseSlowQueryThresholdMS) > int64(time.Duration(1<<63-1)/time.Millisecond) {
		return fmt.Errorf("DATABASE_SLOW_QUERY_THRESHOLD_MS must be positive and fit time.Duration")
	}
	return nil
}

func randomSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
