package config

import (
	"testing"

	"github.com/caarlos0/env/v11"
)

func TestDatabaseSlowLogThresholdDefaultsAndValidation(t *testing.T) {
	t.Setenv("DATABASE_SLOW_QUERY_THRESHOLD_MS", "")
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseSlowQueryThresholdMS != 200 {
		t.Fatalf("default threshold = %d, want 200", cfg.DatabaseSlowQueryThresholdMS)
	}
	for _, threshold := range []int{1, 200, 10000} {
		cfg.DatabaseSlowQueryThresholdMS = threshold
		if err := cfg.ValidateDatabaseSlowLog(); err != nil {
			t.Fatalf("valid threshold %d rejected: %v", threshold, err)
		}
	}
	for _, threshold := range []int{0, -1} {
		cfg.DatabaseSlowQueryThresholdMS = threshold
		if err := cfg.ValidateDatabaseSlowLog(); err == nil {
			t.Fatalf("invalid threshold %d accepted", threshold)
		}
	}
}
