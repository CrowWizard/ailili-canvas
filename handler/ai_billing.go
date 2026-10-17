package handler

import (
	"encoding/json"
	"log"
	"net/http"
)

func failAIProxyBilling(context aiLogContext, reason string, definite bool) {
	var err error
	if definite {
		err = context.Billing.Refund(reason)
	} else {
		err = context.Billing.Hold(reason)
	}
	if err != nil {
		log.Printf("AI billing failure handling failed: billing=%s err=%v", context.Billing.ID(), err)
	}
}

func settleAIProxyBilling(context aiLogContext, payload []byte, contentType string) error {
	err := context.Billing.SettleResponse(payload, contentType)
	if err != nil {
		log.Printf("AI billing pending: billing=%s err=%v", context.Billing.ID(), err)
	}
	return err
}

func setAIProxyBillingHeaders(w http.ResponseWriter, context aiLogContext) {
	if context.Billing != nil {
		w.Header().Set("X-Billing-ID", context.Billing.ID())
		w.Header().Set("X-Billing-State", string(context.Billing.Charge.Status))
	}
}

func aiResponseDeclaredFailure(payload []byte) bool {
	var result struct {
		Error  json.RawMessage `json:"error"`
		Status string          `json:"status"`
	}
	if json.Unmarshal(payload, &result) != nil {
		return false
	}
	return hasAIJSONValue(result.Error) || result.Status == "failed" || result.Status == "cancelled" || result.Status == "incomplete"
}

func logAIBillingError(context aiLogContext, err error) {
	if err != nil {
		log.Printf("AI billing pending: billing=%s err=%v", context.Billing.ID(), err)
	}
}

func billingErrorText(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

func noteAIProxyStreamBillingFailure(w http.ResponseWriter) {
	_, _ = w.Write([]byte("\n\ndata: {\"error\":{\"message\":\"模型用量待核对，预冻结算力点已保留\"}}\n\n"))
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}
