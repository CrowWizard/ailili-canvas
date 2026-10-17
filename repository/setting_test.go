package repository

import (
	"fmt"
	"sync"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func settingsTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.Setting{}, &model.PublicConfig{}, &model.PublicModelOption{}, &model.ModelPrice{}, &model.ImagePriceTier{}, &model.VideoPriceTier{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func settingsTestValue(rate int, enabled bool) model.Settings {
	return model.Settings{
		Public: model.PublicSetting{Auth: model.PublicAuthSetting{AllowRegister: &enabled}, ModelChannel: model.PublicModelChannelSetting{
			AllowCustomChannel: &enabled, AvailableModels: []string{"wan3.0-video"}, SystemPrompts: model.SystemPromptSetting{Video: fmt.Sprint(rate)},
			ModelCosts: []model.ModelCost{{Model: "wan3.0-video", Type: model.AIModelTypeVideo, Video: &model.VideoModelPrice{Unit: "second", Rules: []model.VideoPriceRule{{Size: "720p", Audio: "any", Credits: rate}}}}},
		}}, Private: model.PrivateSetting{Channels: []model.ModelChannel{{Name: "private", APIKey: "private-key"}}},
	}
}

func seedSettings(t *testing.T, db *gorm.DB) {
	t.Helper()
	value := settingsTestValue(12, true)
	if err := savePrivateSettings(db, value.Private, "seed"); err != nil {
		t.Fatal(err)
	}
	for _, group := range []model.PublicSettingsGroup{model.PublicSettingsModels, model.PublicSettingsPricing, model.PublicSettingsPrompts, model.PublicSettingsAccess} {
		if err := savePublicSettingsGroup(db, group, value.Public, "seed"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPublicGroupsDoNotOverwriteStaleUnrelatedValues(t *testing.T) {
	db := settingsTestDB(t)
	seedSettings(t, db)
	stale := settingsTestValue(0, true)
	latest := settingsTestValue(99, false)
	for _, group := range []model.PublicSettingsGroup{model.PublicSettingsAccess, model.PublicSettingsPrompts} {
		if err := savePublicSettingsGroup(db, group, latest.Public, "latest"); err != nil {
			t.Fatal(err)
		}
	}
	latest.Private.Channels[0].Name = "new-private"
	if err := savePrivateSettings(db, latest.Private, "latest"); err != nil {
		t.Fatal(err)
	}
	if err := savePublicSettingsGroup(db, model.PublicSettingsPricing, stale.Public, "pricing"); err != nil {
		t.Fatal(err)
	}
	stale.Public.ModelChannel.AvailableModels = nil
	if err := savePublicSettingsGroup(db, model.PublicSettingsModels, stale.Public, "models"); err != nil {
		t.Fatal(err)
	}
	got, err := getSettings(db)
	if err != nil {
		t.Fatal(err)
	}
	if *got.Public.Auth.AllowRegister || *got.Public.ModelChannel.AllowCustomChannel || got.Public.ModelChannel.SystemPrompts.Video != "99" || got.Private.Channels[0].Name != "new-private" {
		t.Fatalf("unrelated groups overwritten by stale values: %+v", got)
	}
	if len(got.Public.ModelChannel.AvailableModels) != 0 || got.Public.ModelChannel.ModelCosts[0].Video.Rules[0].Credits != 0 {
		t.Fatal("explicit empty list/zero price was not saved")
	}
	stale.Public.ModelChannel.ModelCosts = []model.ModelCost{}
	if err := savePublicSettingsGroup(db, model.PublicSettingsPricing, stale.Public, "clear"); err != nil {
		t.Fatal(err)
	}
	got, err = getSettings(db)
	if err != nil || len(got.Public.ModelChannel.ModelCosts) != 0 || got.Public.ModelChannel.SystemPrompts.Video != "99" {
		t.Fatalf("clearing prices changed other groups: %+v %v", got, err)
	}
}

func TestPublicPriceFailureRollsBackPriceAndTiers(t *testing.T) {
	db := settingsTestDB(t)
	seedSettings(t, db)
	invalid := settingsTestValue(24, false)
	invalid.Public.ModelChannel.ModelCosts[0].Video.Rules = append(invalid.Public.ModelChannel.ModelCosts[0].Video.Rules, model.VideoPriceRule{Size: "720p", Audio: "any", Credits: 99})
	if err := savePublicSettingsGroup(db, model.PublicSettingsPricing, invalid.Public, "failed"); err == nil {
		t.Fatal("duplicate price tier accepted")
	}
	got, err := getSettings(db)
	if err != nil {
		t.Fatal(err)
	}
	if !*got.Public.Auth.AllowRegister || got.Public.ModelChannel.SystemPrompts.Video != "12" || got.Public.ModelChannel.ModelCosts[0].Video.Rules[0].Credits != 12 || got.Private.Channels[0].Name != "private" {
		t.Fatalf("failed price save partially committed: %+v", got)
	}
}

func TestConcurrentPublicGroupsPreserveEachOtherAndPriceSnapshot(t *testing.T) {
	db := settingsTestDB(t)
	var wg sync.WaitGroup
	for _, group := range []model.PublicSettingsGroup{model.PublicSettingsPricing, model.PublicSettingsPrompts, model.PublicSettingsAccess} {
		wg.Add(1)
		go func(group model.PublicSettingsGroup) {
			defer wg.Done()
			for rate := 1; rate <= 8; rate++ {
				value := settingsTestValue(rate, false)
				value.Public.ModelChannel.ModelCosts[0].Video.Rules = append(value.Public.ModelChannel.ModelCosts[0].Video.Rules, model.VideoPriceRule{Size: "1080p", Audio: "any", Credits: rate * 2})
				if err := savePublicSettingsGroup(db, group, value.Public, "now"); err != nil {
					t.Error(err)
					return
				}
				got, err := getSettings(db)
				if err != nil {
					t.Error(err)
					return
				}
				if len(got.Public.ModelChannel.ModelCosts) > 0 {
					rules := got.Public.ModelChannel.ModelCosts[0].Video.Rules
					if len(rules) != 2 || rules[1].Credits != rules[0].Credits*2 {
						t.Error("read mixed price/tier versions")
						return
					}
				}
			}
		}(group)
	}
	wg.Wait()
	got, err := getSettings(db)
	if err != nil {
		t.Fatal(err)
	}
	if *got.Public.Auth.AllowRegister || got.Public.ModelChannel.SystemPrompts.Video != "8" || got.Public.ModelChannel.ModelCosts[0].Video.Rules[0].Credits != 8 {
		t.Fatalf("parallel groups lost updates: %+v", got)
	}
}
