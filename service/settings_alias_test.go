package service

import (
	"reflect"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestSettingsAliasesExposeAndSelectPlatformNames(t *testing.T) {
	channels := []model.ModelChannel{
		{ID: "original", Enabled: true, BaseURL: "https://example.test", APIKey: "secret", Models: []string{"wan3.0-video"}},
		{ID: "pro", Enabled: true, BaseURL: "https://example.test", APIKey: "secret", Models: []string{"wan3.0-video", "plain"}, ModelAliases: map[string]string{"wan3.0-video": "wan3.0-video-pro"}},
		{ID: "disabled", BaseURL: "https://example.test", Models: []string{"hidden"}},
	}
	want := []string{"wan3.0-video", "wan3.0-video-pro", "plain"}
	if got := enabledChannelModels(channels); !reflect.DeepEqual(got, want) {
		t.Errorf("enabled models = %v, want %v", got, want)
	}
	if got := collectChannelModels(channels); !reflect.DeepEqual(got, []string{"plain", "wan3.0-video", "wan3.0-video-pro"}) {
		t.Errorf("collected models = %v", got)
	}
	public := publicChannelInfos(channels)
	if len(public) != 2 || !reflect.DeepEqual(public[1].Models, []string{"wan3.0-video-pro", "plain"}) {
		t.Fatalf("public channels = %+v", public)
	}
	public[1].Models[0] = "mutated"
	if channels[1].Models[0] != "wan3.0-video" {
		t.Fatal("public models modified upstream configuration")
	}
	for name, id := range map[string]string{"wan3.0-video": "original", "wan3.0-video-pro": "pro", "plain": "pro"} {
		got := modelChannelsForModel(channels, name)
		if len(got) != 1 || got[0].ID != id {
			t.Errorf("channels for %q = %+v, want only %s", name, got, id)
		}
	}
	setting := normalizePublicSettingWithChannels(model.PublicSetting{ModelChannel: model.PublicModelChannelSetting{
		AvailableModels: []string{"wan3.0-video", "wan3.0-video-pro"}, DefaultVideoModel: "wan3.0-video-pro",
	}}, channels[1:])
	if !reflect.DeepEqual(setting.ModelChannel.AvailableModels, []string{"wan3.0-video-pro"}) || setting.ModelChannel.DefaultVideoModel != "wan3.0-video-pro" {
		t.Fatalf("public model selection = %+v", setting.ModelChannel)
	}
}

func TestSavePrivateSettingsRejectsInvalidAliasesBeforeDatabaseAccess(t *testing.T) {
	for _, tc := range []struct {
		name    string
		aliases map[string]string
	}{
		{"unknown upstream", map[string]string{"missing": "platform"}},
		{"empty alias", map[string]string{"first": ""}},
		{"blank alias", map[string]string{"first": "  "}},
		{"padded alias", map[string]string{"first": " platform "}},
		{"duplicate aliases", map[string]string{"first": "platform", "second": "platform"}},
		{"collision with unaliased model", map[string]string{"first": "second"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := SavePrivateSettings(model.PrivateSetting{Channels: []model.ModelChannel{{Models: []string{"first", "second"}, ModelAliases: tc.aliases}}})
			if err == nil || !strings.Contains(err.Error(), "模型别名") {
				t.Fatalf("expected alias validation error before database access, got %v", err)
			}
		})
	}
}

func TestSettingsAliasesAllowUnambiguousChannelLocalMappings(t *testing.T) {
	for _, aliases := range []map[string]string{
		nil,
		{"first": "first"},
		{"first": "second", "second": "third"},
		{"first": "second", "second": "first"},
	} {
		channel := model.ModelChannel{Models: []string{"first", "second"}, ModelAliases: aliases}
		if err := validateModelChannelAliases([]model.ModelChannel{channel, channel}); err != nil {
			t.Errorf("valid channel-local aliases %v rejected: %v", aliases, err)
		}
	}
}
