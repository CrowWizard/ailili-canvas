package repository

import (
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestPublicVideoRefVideoTiersRoundTrip(t *testing.T) {
	db := settingsTestDB(t)
	public := model.PublicSetting{ModelChannel: model.PublicModelChannelSetting{ModelCosts: []model.ModelCost{{
		Model: "ref-video", Type: model.AIModelTypeVideo,
		Video: &model.VideoModelPrice{Unit: "second", Rules: []model.VideoPriceRule{
			{Size: "720p", Audio: "any", Credits: 4},
			{Size: "720p", Audio: "any", RefVideo: "on", Credits: 9},
			{Size: "720p", Audio: "any", RefVideo: "off", Credits: 3},
		}},
	}}}}
	if err := savePublicSettingsGroup(db, model.PublicSettingsPricing, public, "save"); err != nil {
		t.Fatal(err)
	}
	saved, err := getSettings(db)
	if err != nil {
		t.Fatal(err)
	}
	rules := saved.Public.ModelChannel.ModelCosts[0].Video.Rules
	want := []struct {
		refVideo string
		credits  int
	}{{"any", 4}, {"on", 9}, {"off", 3}}
	if len(rules) != len(want) {
		t.Fatalf("rules = %+v", rules)
	}
	for i, item := range want {
		if rules[i].RefVideo != item.refVideo || rules[i].Credits != item.credits {
			t.Fatalf("rule %d = %+v, want %+v", i, rules[i], item)
		}
	}
}
