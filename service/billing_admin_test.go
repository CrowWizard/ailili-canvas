package service

import (
	"context"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestAdminVideoOutcomeUsesProviderResultNotBillingOrStorage(t *testing.T) {
	for _, test := range []struct {
		name string
		task model.VideoTask
		want string
	}{
		{"provider completed with local error", model.VideoTask{ProviderStatus: "completed", Status: "processing", Error: "billing pending"}, "success"},
		{"stored result awaiting usage", model.VideoTask{Status: "processing", VideoURL: "https://example.test/result.mp4"}, "success"},
		{"explicit failed provider", model.VideoTask{ProviderStatus: "failed", Status: "processing"}, "failed"},
		{"queued not submitted", model.VideoTask{Status: "queued"}, "not_accepted"},
		{"accepted queued", model.VideoTask{Status: "queued", UpstreamTaskID: "upstream"}, "processing"},
		{"uncertain submission", model.VideoTask{Status: "processing"}, "processing"},
		{"unrecognized", model.VideoTask{Status: "unexpected"}, "unknown"},
		{"missing", model.VideoTask{}, "unknown"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := adminVideoOutcome(test.task); got != test.want {
				t.Fatalf("result=%s want=%s", got, test.want)
			}
		})
	}
}

func TestAdminAICallOutcome(t *testing.T) {
	for _, test := range []struct {
		name string
		log  model.AICallLog
		want string
	}{
		{name: "successful response", log: model.AICallLog{Status: 200}, want: "success"},
		{name: "provider failure", log: model.AICallLog{Status: 400}, want: "failed"},
		{name: "transport unknown", log: model.AICallLog{Status: 0, Error: "请求结果未知"}, want: "unknown"},
		{name: "successful http with billing error", log: model.AICallLog{Status: 200, Error: "用量待核对"}, want: "success"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := adminAICallOutcome(test.log); got != test.want {
				t.Fatalf("result=%s want=%s", got, test.want)
			}
		})
	}
}

func TestAdminBillingQueriesAndResolutionRequireAuthentication(t *testing.T) {
	if _, err := ListAdminBillingCharges(context.Background(), model.Query{}, ""); err == nil {
		t.Fatal("anonymous billing query accepted")
	}
	if _, err := ListAdminCreditLogs(context.Background(), model.Query{}); err == nil {
		t.Fatal("anonymous credit query accepted")
	}
	if _, err := ResolveBillingCharge(context.Background(), "billing", nil, true, "confirmed failed"); err == nil {
		t.Fatal("anonymous refund accepted")
	}
}
