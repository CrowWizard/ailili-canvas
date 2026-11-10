package model

import (
	"encoding/json"
	"testing"
)

func TestPricingJSONRequiresExplicitMonetaryFields(t *testing.T) {
	cases := []struct {
		name      string
		makePrice func() any
		valid     string
		invalid   []string
	}{
		{"text", func() any { return &TextModelPrice{} }, `{"inputCredits":0,"outputCredits":0,"cachedInputCredits":0}`, []string{`{}`, `{"inputCredits":1,"outputCredits":2}`, `{"inputCredits":null,"outputCredits":0,"cachedInputCredits":0}`, `{"inputCredits":1.5,"outputCredits":0,"cachedInputCredits":0}`}},
		{"audio", func() any { return &RequestModelPrice{} }, `{"credits":0}`, []string{`{}`, `{"credits":null}`, `{"credits":"0"}`}},
		{"image", func() any { return &ImagePriceRule{} }, `{"size":"1024x1024","quality":"high","credits":0}`, []string{`{"size":"1024x1024","quality":"high"}`, `{"credits":null}`}},
		{"video", func() any { return &VideoPriceRule{} }, `{"size":"720p","audio":"any","credits":0}`, []string{`{"size":"720p","audio":"any"}`, `{"credits":null}`}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			price := test.makePrice()
			if err := json.Unmarshal([]byte(test.valid), price); err != nil {
				t.Fatalf("explicit free pricing rejected: %v", err)
			}
			encoded, err := json.Marshal(price)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(encoded, test.makePrice()); err != nil {
				t.Fatalf("valid price snapshot cannot be restored: %v", err)
			}
			for _, raw := range test.invalid {
				if err := json.Unmarshal([]byte(raw), test.makePrice()); err == nil {
					t.Fatalf("missing, null, or invalid price was accepted as free: %s", raw)
				}
			}
		})
	}
}

func TestVideoPriceRuleKeepsRefVideo(t *testing.T) {
	var rule VideoPriceRule
	if err := json.Unmarshal([]byte(`{"size":"720p","audio":"any","refVideo":"on","credits":3}`), &rule); err != nil {
		t.Fatal(err)
	}
	if rule.RefVideo != "on" {
		t.Fatalf("refVideo = %q, want on", rule.RefVideo)
	}
	encoded, err := json.Marshal(rule)
	if err != nil {
		t.Fatal(err)
	}
	var restored VideoPriceRule
	if err := json.Unmarshal(encoded, &restored); err != nil || restored != rule {
		t.Fatalf("restored = %+v, err = %v, want %+v", restored, err, rule)
	}
}
