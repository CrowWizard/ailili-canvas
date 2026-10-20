package service

import (
	"encoding/json"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestBillingTextQuoteUsesInputPriceNotFixedReservation(t *testing.T) {
	price := billingTestTextPrice()
	price.Model = "gpt-4o"
	price.ReserveCredits = 999999
	body := []byte(`{"messages":[{"role":"user","content":"Explain this code in 中文"}],"max_tokens":1000}`)
	request, reserved, err := QuoteModelBilling(price, body, "application/json")
	if err != nil {
		t.Fatal(err)
	}
	if reserved != int(request.EstimatedInputTokens) || reserved == price.ReserveCredits {
		t.Fatalf("input-priced quote=%+v reserved=%d", request, reserved)
	}
	price.Text.InputCredits *= 2
	_, doubled, err := QuoteModelBilling(price, body, "application/json")
	if err != nil || doubled != reserved*2 {
		t.Fatalf("rate scaling: %d %v", doubled, err)
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot model.BillingRequest
	if err := json.Unmarshal(encoded, &snapshot); err != nil || snapshot.EstimatedInputTokens != request.EstimatedInputTokens {
		t.Fatalf("estimated input lost from billing snapshot: %+v %v", snapshot, err)
	}
}

func TestBillingTextQuoteFreeAndOutputOnlyPricing(t *testing.T) {
	body := []byte(`{"input":"hello"}`)
	price := billingTestTextPrice()
	price.Text = &model.TextModelPrice{OutputCredits: 1}
	if _, reserved, err := QuoteModelBilling(price, body, "application/json"); err != nil || reserved != 1 {
		t.Fatalf("output-only paid model reserved=%d err=%v", reserved, err)
	}
	price.Text.OutputCredits = 0
	if _, reserved, err := QuoteModelBilling(price, body, "application/json"); err != nil || reserved != 0 {
		t.Fatalf("explicit free model reserved=%d err=%v", reserved, err)
	}
	price.Text.InputCredits = 1
	if _, reserved, err := QuoteModelBilling(price, body, "application/json"); err != nil || reserved != 1 {
		t.Fatalf("fractional point quote must round up once: %d %v", reserved, err)
	}
}

func TestEstimatedTextUsageCannotClaimProviderCacheOrBillMedia(t *testing.T) {
	price := billingTestTextPrice()
	usage := model.BillingUsage{Estimated: true, InputTokens: 2, OutputTokens: 3, TotalTokens: 5}
	if credits, err := CalculateModelBilling(price, model.BillingRequest{}, usage); err != nil || credits != 8 {
		t.Fatalf("explicit estimated text charge=%d %v", credits, err)
	}
	for _, invalid := range []model.BillingUsage{
		{Estimated: true, Reported: true},
		{Estimated: true, InputTokens: 2, CachedInputTokens: 1},
		{Estimated: true, InputTokens: -1},
	} {
		if _, err := CalculateModelBilling(price, model.BillingRequest{}, invalid); err == nil {
			t.Fatalf("invalid provenance accepted: %+v", invalid)
		}
	}
	audio := model.ModelCost{Model: "audio", Type: model.AIModelTypeAudio, Audio: &model.RequestModelPrice{Credits: 2}}
	if _, err := CalculateModelBilling(audio, model.BillingRequest{}, usage); err == nil {
		t.Fatal("text estimate billed as audio usage")
	}
}
