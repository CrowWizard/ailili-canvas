package handler

import (
	"fmt"
	"testing"
)

type anatomySafeTestError struct{}

func (anatomySafeTestError) Error() string       { return "internal failure" }
func (anatomySafeTestError) SafeMessage() string { return "实体配图失败：额度不足" }

func TestAnatomyStreamErrorMessageFindsWrappedSafeError(t *testing.T) {
	got := anatomyStreamErrorMessage(fmt.Errorf("image generation: %w", anatomySafeTestError{}))
	if got != "实体配图失败：额度不足" {
		t.Fatalf("anatomy stream hid the safe error: %q", got)
	}
}
