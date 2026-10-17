package config

import (
	"testing"

	"github.com/caarlos0/env/v11"
)

func TestMediaTTLEnvironmentLimits(t *testing.T) {
	for _, test := range []struct { browser, upstream string; valid bool }{
		{"1", "1", true}, {"86400", "604800", true},
		{"0", "7200", false}, {"-1", "7200", false}, {"86401", "7200", false},
		{"1800", "0", false}, {"1800", "604801", false}, {"invalid", "7200", false},
	} {
		t.Run(test.browser+"_"+test.upstream, func(t *testing.T) {
			var cfg Config
			err := env.ParseWithOptions(&cfg, env.Options{Environment: map[string]string{"MEDIA_BROWSER_TTL_SECONDS": test.browser, "MEDIA_UPSTREAM_TTL_SECONDS": test.upstream}})
			if err == nil { err = cfg.ValidateMediaTTLs() }
			if (err == nil) != test.valid { t.Fatalf("valid=%v err=%v", test.valid, err) }
		})
	}
}
