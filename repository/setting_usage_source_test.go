package repository

import (
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestPublicPriceUsageSourceRoundTrip(t *testing.T) {
	db := settingsTestDB(t)
	seedSettings(t, db)
	for _, source := range []string{"request", "result"} {
		value := settingsTestValue(16, true)
		value.Public.ModelChannel.ModelCosts[0].UsageSource = source
		if err := savePublicSettingsGroup(db, model.PublicSettingsPricing, value.Public, "source-test"); err != nil {
			t.Fatal(err)
		}
		got, err := getSettings(db)
		if err != nil || len(got.Public.ModelChannel.ModelCosts) != 1 ||
			got.Public.ModelChannel.ModelCosts[0].UsageSource != source {
			t.Fatalf("source=%s settings=%+v err=%v", source, got.Public.ModelChannel.ModelCosts, err)
		}
	}
}
