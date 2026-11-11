package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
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
	return model.Settings{Public: model.PublicSetting{Auth: model.PublicAuthSetting{AllowRegister: &enabled}, ModelChannel: model.PublicModelChannelSetting{
		AllowCustomChannel: &enabled, AvailableModels: []string{"wan3.0-video", "seed-audio-1.0", "gpt-5.5"}, DefaultTextModel: "gpt-5.5", DefaultAudioModel: "seed-audio-1.0", SystemPrompts: model.SystemPromptSetting{Video: fmt.Sprint(rate)},
		ModelCosts: []model.ModelCost{{Model: "wan3.0-video", Type: model.AIModelTypeVideo, Video: &model.VideoModelPrice{Unit: "second", Rules: []model.VideoPriceRule{{Size: "720p", Audio: "any", Credits: rate}}}}},
	}}, Private: model.PrivateSetting{Channels: []model.ModelChannel{{Name: "private", APIKey: "private-key"}}}}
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

func TestPublicTextAndAudioDefaultsRoundTrip(t *testing.T) {
	db := settingsTestDB(t)
	seedSettings(t, db)
	got, err := getSettings(db)
	if err != nil {
		t.Fatal(err)
	}
	channel := got.Public.ModelChannel
	if channel.DefaultTextModel != "gpt-5.5" || channel.DefaultAudioModel != "seed-audio-1.0" {
		t.Fatalf("default models = text %q, audio %q", channel.DefaultTextModel, channel.DefaultAudioModel)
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

func TestPublicGenericPricesPersistOneTierAndKeepExplicitOverrides(t *testing.T) {
	db := settingsTestDB(t)
	public := model.PublicSetting{ModelChannel: model.PublicModelChannelSetting{ModelCosts: []model.ModelCost{
		{Model: "generic-image", Type: model.AIModelTypeImage, Image: &model.ImageModelPrice{Rules: []model.ImagePriceRule{{Size: "auto", Quality: "auto", Credits: 3}}}},
		{Model: "generic-video", Type: model.AIModelTypeVideo, Video: &model.VideoModelPrice{Unit: "second", Rules: []model.VideoPriceRule{{Size: "auto", Audio: "any", RefVideo: "any", Credits: 5}}}},
	}}}
	for _, withOverrides := range []bool{false, true} {
		if withOverrides {
			// Equal prices remain intentional tiers too, rather than being folded into auto.
			public.ModelChannel.ModelCosts[0].Image.Rules = append(public.ModelChannel.ModelCosts[0].Image.Rules,
				model.ImagePriceRule{Size: "1024x1024", Quality: "high", Credits: 9},
				model.ImagePriceRule{Size: "21:9", Quality: "high", Credits: 3})
			public.ModelChannel.ModelCosts[1].Video.Rules = append(public.ModelChannel.ModelCosts[1].Video.Rules,
				model.VideoPriceRule{Size: "1080p", Audio: "on", RefVideo: "any", Credits: 11},
				model.VideoPriceRule{Size: "720p", Audio: "off", RefVideo: "on", Credits: 8},
				model.VideoPriceRule{Size: "720p", Audio: "off", RefVideo: "any", Credits: 5})
		}
		want, err := json.Marshal(public.ModelChannel.ModelCosts)
		if err != nil {
			t.Fatal(err)
		}
		// Save the read-back form again, as the editor does after loading settings.
		for range 2 {
			if err := savePublicSettingsGroup(db, model.PublicSettingsPricing, public, "save"); err != nil {
				t.Fatal(err)
			}
			for _, price := range public.ModelChannel.ModelCosts {
				var bases int64
				if err := db.Model(&model.ModelPrice{}).Where("model = ?", price.Model).Count(&bases).Error; err != nil {
					t.Fatal(err)
				}
				if bases != 1 {
					t.Fatalf("model %s has %d base rows, want 1", price.Model, bases)
				}
				var tiers int64
				var table any = &model.ImagePriceTier{}
				wantTiers := len(public.ModelChannel.ModelCosts[0].Image.Rules)
				if price.Type == model.AIModelTypeVideo {
					table = &model.VideoPriceTier{}
					wantTiers = len(price.Video.Rules)
				}
				if err := db.Model(table).Where("model = ?", price.Model).Count(&tiers).Error; err != nil {
					t.Fatal(err)
				}
				if tiers != int64(wantTiers) {
					t.Fatalf("model %s has %d tier rows, want %d", price.Model, tiers, wantTiers)
				}
			}
			saved, err := getSettings(db)
			if err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(saved.Public.ModelChannel.ModelCosts)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(want) {
				t.Fatalf("saved prices = %s, want %s", got, want)
			}
			public = saved.Public
		}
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

type settingsQueryCounter struct {
	logger.Interface
	count int
}

func (c *settingsQueryCounter) Trace(_ context.Context, _ time.Time, _ func() (string, int64), _ error) {
	c.count++
}

func TestSettingsSnapshotUsesOneQueryAndPreservesOrderedPriceTypes(t *testing.T) {
	db := settingsTestDB(t)
	seedSettings(t, db)
	public := settingsTestValue(12, true).Public
	public.ModelChannel.AvailableModels = []string{"image-z", "text-a", "video-m", "audio-b"}
	public.ModelChannel.ModelCosts = []model.ModelCost{
		{Model: "image-z", Type: model.AIModelTypeImage, Image: &model.ImageModelPrice{Unit: "request", Rules: []model.ImagePriceRule{{Size: "large", Quality: "high", Credits: 9}, {Size: "auto", Quality: "auto", Credits: 3}}}},
		{Model: "text-a", Type: model.AIModelTypeText, Text: &model.TextModelPrice{InputCredits: 2, OutputCredits: 4, CachedInputCredits: 1}},
		{Model: "video-m", Type: model.AIModelTypeVideo, Video: &model.VideoModelPrice{Unit: "token", TokenField: "total", Rules: []model.VideoPriceRule{{Size: "1080p", Audio: "on", RefVideo: "any", Credits: 8}, {Size: "auto", Audio: "any", RefVideo: "any", Credits: 5}}}},
		{Model: "audio-b", Type: model.AIModelTypeAudio, Audio: &model.RequestModelPrice{Credits: 6}},
	}
	for _, group := range []model.PublicSettingsGroup{model.PublicSettingsModels, model.PublicSettingsPricing} {
		if err := savePublicSettingsGroup(db, group, public, "ordered"); err != nil {
			t.Fatal(err)
		}
	}
	counter := &settingsQueryCounter{Interface: logger.Default}
	got, err := getSettings(db.Session(&gorm.Session{Logger: counter}))
	if err != nil {
		t.Fatal(err)
	}
	if counter.count != 1 {
		t.Fatalf("settings read used %d statements, want 1", counter.count)
	}
	for _, pair := range [][2]any{{got.Public.ModelChannel.AvailableModels, public.ModelChannel.AvailableModels}, {got.Public.ModelChannel.ModelCosts, public.ModelChannel.ModelCosts}} {
		actual, _ := json.Marshal(pair[0])
		want, _ := json.Marshal(pair[1])
		if string(actual) != string(want) {
			t.Fatalf("snapshot = %s, want %s", actual, want)
		}
	}
	if got.Private.Channels[0].APIKey != "private-key" || got.Public.ModelChannel.SystemPrompts.Video != "12" || !*got.Public.Auth.AllowRegister {
		t.Fatal("snapshot lost private configuration or unrelated public groups")
	}
}

func TestSettingsReadsExternalWritesAndReturnsDetachedValues(t *testing.T) {
	db := settingsTestDB(t)
	seedSettings(t, db)
	first, err := getSettings(db)
	if err != nil {
		t.Fatal(err)
	}
	first.Private.Channels[0].APIKey = "caller-mutation"
	first.Public.ModelChannel.AvailableModels[0] = "caller-mutation"
	first.Public.ModelChannel.ModelCosts[0].Video.Rules[0].Credits = -1
	*first.Public.Auth.AllowRegister = false
	second, err := getSettings(db)
	if err != nil {
		t.Fatal(err)
	}
	if second.Private.Channels[0].APIKey != "private-key" || second.Public.ModelChannel.AvailableModels[0] != "wan3.0-video" || second.Public.ModelChannel.ModelCosts[0].Video.Rules[0].Credits != 12 || !*second.Public.Auth.AllowRegister {
		t.Fatal("caller mutation polluted later settings reads")
	}
	// Direct database writes bypass application save functions, as another process does.
	if err := db.Model(&model.PublicConfig{}).Where("id = ?", 1).Updates(map[string]any{"allow_register": false, "video_system_prompt": "external"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.VideoPriceTier{}).Where("model = ?", "wan3.0-video").Update("credits", 27).Error; err != nil {
		t.Fatal(err)
	}
	private, err := json.Marshal(model.PrivateSetting{Channels: []model.ModelChannel{{APIKey: "external-key"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE settings SET value = ? WHERE key = ?", string(private), model.SettingKeyPrivate).Error; err != nil {
		t.Fatal(err)
	}
	latest, err := getSettings(db)
	if err != nil {
		t.Fatal(err)
	}
	if *latest.Public.Auth.AllowRegister || latest.Public.ModelChannel.SystemPrompts.Video != "external" || latest.Public.ModelChannel.ModelCosts[0].Video.Rules[0].Credits != 27 || latest.Private.Channels[0].APIKey != "external-key" {
		t.Fatal("settings read retained stale values after external writes")
	}
}

func TestSettingsSnapshotHandlesEmptyTablesAndMissingTiers(t *testing.T) {
	db := settingsTestDB(t)
	got, err := getSettings(db)
	if err != nil {
		t.Fatal(err)
	}
	if got.Public.ModelChannel.AvailableModels == nil || got.Public.ModelChannel.ModelCosts == nil || got.Public.Auth.AllowRegister != nil || len(got.Private.Channels) != 0 {
		t.Fatal("empty database settings changed shape")
	}
	public := model.PublicSetting{ModelChannel: model.PublicModelChannelSetting{ModelCosts: []model.ModelCost{{Model: "empty-image", Type: model.AIModelTypeImage, Image: &model.ImageModelPrice{}}}}}
	if err := savePublicSettingsGroup(db, model.PublicSettingsPricing, public, "empty-tiers"); err != nil {
		t.Fatal(err)
	}
	got, err = getSettings(db)
	if err != nil {
		t.Fatal(err)
	}
	price := got.Public.ModelChannel.ModelCosts[0]
	if price.Image == nil || price.Image.Rules != nil || price.Text != nil || price.Video != nil || price.Audio != nil {
		t.Fatal("price subtype or missing tier shape changed")
	}
}

func TestPriceCatalogTypesUseOneQueryAndObserveDatabaseChanges(t *testing.T) {
	db := settingsTestDB(t)
	if err := db.AutoMigrate(&model.AIModel{}); err != nil {
		t.Fatal(err)
	}
	models := []model.AIModel{
		{ID: "text", ModelID: "text-model", ModelType: model.AIModelTypeText, Capabilities: "{}"},
		{ID: "video", ModelID: "video-model", ModelType: model.AIModelTypeVideo, Capabilities: "{}"},
		{ID: "other", ModelID: "other-model", ModelType: model.AIModelTypeAudio, Capabilities: "{}"},
	}
	if err := db.Create(&models).Error; err != nil {
		t.Fatal(err)
	}
	counter := &settingsQueryCounter{Interface: logger.Default}
	got, err := getAIModelTypes(db.Session(&gorm.Session{Logger: counter}), []string{"text-model", "video-model", "missing-model"})
	if err != nil {
		t.Fatal(err)
	}
	if counter.count != 1 || len(got) != 2 || got["text-model"] != model.AIModelTypeText || got["video-model"] != model.AIModelTypeVideo {
		t.Fatalf("catalog types = %#v in %d statements", got, counter.count)
	}
	if err := db.Model(&model.AIModel{}).Where("model_id = ?", "video-model").Update("model_type", model.AIModelTypeImage).Error; err != nil {
		t.Fatal(err)
	}
	got, err = getAIModelTypes(db, []string{"video-model"})
	if err != nil || got["video-model"] != model.AIModelTypeImage {
		t.Fatalf("catalog types retained stale type: %#v %v", got, err)
	}
}

func TestSettingsSnapshotRejectsMalformedPrivateConfiguration(t *testing.T) {
	db := settingsTestDB(t)
	if err := db.Exec("INSERT INTO settings (key, value) VALUES (?, ?)", model.SettingKeyPrivate, "{").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := getSettings(db); err == nil {
		t.Fatal("malformed private configuration was silently accepted")
	}
}
