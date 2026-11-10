package service

import (
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func videoPriceWithRules(rules ...model.VideoPriceRule) model.ModelCost {
	return model.ModelCost{Model: "video", Type: model.AIModelTypeVideo, Video: &model.VideoModelPrice{Unit: "second", Rules: rules}}
}

func TestBillingVideoReferenceVideoTier(t *testing.T) {
	tiers := videoPriceWithRules(
		model.VideoPriceRule{Size: "720p", Audio: "any", RefVideo: "off", Credits: 4},
		model.VideoPriceRule{Size: "720p", Audio: "any", RefVideo: "on", Credits: 9},
	)
	fallback := videoPriceWithRules(
		model.VideoPriceRule{Size: "720p", Audio: "any", Credits: 5},
		model.VideoPriceRule{Size: "720p", Audio: "any", RefVideo: "on", Credits: 9},
	)
	cases := []struct {
		name     string
		body     string
		tiers    int
		fallback int
	}{
		{"no reference", `{"size":"720p","seconds":2}`, 4, 5},
		{"input_video", `{"size":"720p","seconds":2,"input_video":"https://a.test/v.mp4"}`, 9, 9},
		{"content video_url", `{"size":"720p","seconds":2,"content":[{"type":"video_url","video_url":{"url":"https://a.test/v.mp4"}}]}`, 9, 9},
		{"wan media", `{"size":"720p","seconds":2,"metadata":{"input":{"media":[{"type":"reference_video","url":"https://a.test/v.mp4"}]}}}`, 9, 9},
		{"image only", `{"size":"720p","seconds":2,"images":["https://a.test/i.png"]}`, 4, 5},
	}
	for _, tc := range cases {
		for _, item := range []struct {
			price model.ModelCost
			want  int
		}{{tiers, tc.tiers}, {fallback, tc.fallback}} {
			q, reserve, err := QuoteModelBilling(item.price, []byte(tc.body), "application/json")
			if err != nil || reserve != item.want*2 {
				t.Fatalf("%s: reserve %d err %v, want %d", tc.name, reserve, err, item.want*2)
			}
			actual, err := CalculateModelBilling(item.price, q, model.BillingUsage{Reported: true, DurationMillis: 2000})
			if err != nil || actual != reserve {
				t.Fatalf("%s: settlement %d err %v, want %d", tc.name, actual, err, reserve)
			}
		}
	}
}

func TestBillingVideoReferenceVideoRuleValidation(t *testing.T) {
	ok := videoPriceWithRules(
		model.VideoPriceRule{Size: "720p", Audio: "any", RefVideo: "on", Credits: 1},
		model.VideoPriceRule{Size: "720p", Audio: "any", RefVideo: "off", Credits: 1},
	)
	if err := ValidateModelCost(ok); err != nil {
		t.Fatal(err)
	}
	invalid := map[string]model.ModelCost{
		"duplicate": videoPriceWithRules(
			model.VideoPriceRule{Size: "720p", Audio: "any", RefVideo: "on", Credits: 1},
			model.VideoPriceRule{Size: "720p", Audio: "any", RefVideo: "on", Credits: 2},
		),
		"empty equals any": videoPriceWithRules(
			model.VideoPriceRule{Size: "720p", Audio: "any", Credits: 1},
			model.VideoPriceRule{Size: "720p", Audio: "any", RefVideo: "any", Credits: 2},
		),
		"unknown value": videoPriceWithRules(model.VideoPriceRule{Size: "720p", Audio: "any", RefVideo: "maybe", Credits: 1}),
	}
	for name, price := range invalid {
		if ValidateModelCost(price) == nil {
			t.Errorf("%s must be rejected", name)
		}
	}
}
