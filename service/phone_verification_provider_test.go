package service

import (
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestPhoneSMSConfigurationUsesSelectedProvider(t *testing.T) {
	base := model.PromotionSettings{
		AliyunAccessKeyID:     "key",
		AliyunAccessKeySecret: "secret",
		AliyunSignName:        "legacy-sign",
		AliyunTemplateCode:    "legacy-template",
	}
	if err := phoneSMSConfigurationError(base); err != nil || !promotionSMSEnabled(base) {
		t.Fatalf("default Dysmsapi config err=%v enabled=%t", err, promotionSMSEnabled(base))
	}

	dypns := base
	dypns.SMSSender = "dypnsapi"
	dypns.DypnsSignName = "gifted-sign"
	dypns.DypnsTemplateCode = "gifted-template"
	if err := phoneSMSConfigurationError(dypns); err != nil || !promotionSMSEnabled(dypns) {
		t.Fatalf("Dypnsapi config err=%v enabled=%t", err, promotionSMSEnabled(dypns))
	}

	dypns.DypnsTemplateCode = ""
	err := phoneSMSConfigurationError(dypns)
	if err == nil || !strings.Contains(err.(interface{ SafeMessage() string }).SafeMessage(), "系统赠送签名和模板") || promotionSMSEnabled(dypns) {
		t.Fatalf("incomplete Dypnsapi config err=%v enabled=%t", err, promotionSMSEnabled(dypns))
	}
}

func TestParseDypnsSMSResponseReadsNestedBody(t *testing.T) {
	result, err := parseDypnsSMSResponse(map[string]interface{}{
		"body": map[string]interface{}{"Code": "OK", "Message": "成功", "RequestId": "provider-request-id"},
	})
	if err != nil || result.code != "OK" || result.message != "成功" || result.requestID != "provider-request-id" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}
