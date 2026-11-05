package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func TestCanvasGraphImageRequestBoundary(t *testing.T) {
	for _, endpoint := range []string{"/images/generations", "/images/edits", "/chat/completions", "/responses"} {
		if err := validateCanvasGraphImageRequest(endpoint, json.RawMessage(`{"model":"image","prompt":"hello"}`)); err != nil {
			t.Fatal(err)
		}
	}
	for _, input := range []struct{ endpoint, body string }{
		{"/videos", `{"model":"video"}`}, {"https://provider/images", `{}`},
		{"/images/generations", `null`}, {"/images/generations", `{"api_key":"private"}`},
		{"/chat/completions", `{"nested":[{"authorization":"private"}]}`},
	} {
		if validateCanvasGraphImageRequest(input.endpoint, json.RawMessage(input.body)) == nil {
			t.Fatal("unsafe image request accepted", input.endpoint)
		}
	}
}

func TestCanvasGraphImagePersistsAllDecodedOutputs(t *testing.T) {
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	candidate := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(pngBytes.Bytes())
	calls := 0
	upload := func(_ context.Context, filename, contentType string, payload []byte) (UploadedStorageObject, error) {
		calls++
		if filename != "canvas-image.png" || contentType != "image/png" || !bytes.Equal(payload, pngBytes.Bytes()) {
			t.Fatal("claimed MIME used instead of decoded format", filename, contentType)
		}
		return UploadedStorageObject{StorageKey: "server:object", MimeType: contentType, Bytes: int64(len(payload))}, nil
	}
	outputs, err := persistCanvasGraphImages(context.Background(), []string{candidate, candidate}, upload)
	if err != nil || len(outputs) != 2 || calls != 2 {
		t.Fatal(outputs, calls, err)
	}
	for index, output := range outputs {
		if output.Role != "primary" || output.Ordinal != index || output.StorageObjectID != "object" ||
			output.Width != 3 || output.Height != 2 || output.MimeType != "image/png" {
			t.Fatal(output)
		}
	}
	if _, err := persistCanvasGraphImages(context.Background(), []string{"data:image/png;base64,bm90IGFuIGltYWdl"}, upload); err == nil || calls != 2 {
		t.Fatal("invalid file uploaded", calls, err)
	}
	if _, err := persistCanvasGraphImages(context.Background(), nil, upload); err == nil {
		t.Fatal("empty success")
	}
	failed := func(context.Context, string, string, []byte) (UploadedStorageObject, error) {
		return UploadedStorageObject{}, errors.New("storage unavailable")
	}
	if outputs, err := persistCanvasGraphImages(context.Background(), []string{candidate}, failed); err == nil || len(outputs) != 0 {
		t.Fatal("partial success returned", outputs, err)
	}
}

func TestCanvasGraphImagePaidUncertaintyIsNotRetryableFailure(t *testing.T) {
	for _, status := range []model.BillingStatus{model.BillingReserved, model.BillingAwaitingUsage,
		model.BillingAwaitingPayment, model.BillingSettled} {
		result := canvasGraphImageFailure(errors.New("unknown"), &ModelBilling{Charge: model.BillingCharge{Status: status}})
		if result.Status != "processing" || result.ErrorCode != "IMAGE_RESULT_UNCONFIRMED" {
			t.Fatal(result)
		}
	}
	if result := canvasGraphImageFailure(errors.New("rejected"), nil); result.Status != "failed" {
		t.Fatal(result)
	}
	if result := canvasGraphImageFailure(errCanvasImageCancelled, nil); result.Status != "cancelled" {
		t.Fatal(result)
	}
}

func TestCanvasGraphImageExecutionStoresOutputsBeforeSuccess(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"data": []map[string]string{
		{"b64_json": base64.StdEncoding.EncodeToString(data.Bytes())},
	}})
	paid := &ModelBilling{Charge: model.BillingCharge{ID: "bill", Status: model.BillingSettled}}
	uploadCalls := 0
	upload := func(context.Context, string, string, []byte) (UploadedStorageObject, error) {
		uploadCalls++
		return UploadedStorageObject{StorageKey: "server:image"}, nil
	}
	execute := func(ctx context.Context, request CanvasMediaRequest) ([]byte, int, string, *ModelBilling, error) {
		if request.GenerationID != "attempt" || request.Endpoint != "/images/generations" {
			t.Fatal(request)
		}
		if err := request.BillingReady("bill"); err != nil {
			return nil, 0, "", paid, err
		}
		if request.ValidateImageOutput == nil {
			t.Fatal("missing persisted output validation")
		}
		err := request.ValidateImageOutput([]string{"data:image/png;base64," + base64.StdEncoding.EncodeToString(data.Bytes())})
		return payload, 200, "application/json", paid, err
	}
	claimed := false
	request := CanvasMediaRequest{GenerationID: "attempt", Endpoint: "/images/generations",
		BillingReady: func(string) error { claimed = true; return nil }}
	result, err := executeCanvasGraphImage(context.Background(), request, execute, upload)
	if err != nil || !claimed || uploadCalls != 1 || result.Status != "completed" ||
		result.BillingID != "bill" || len(result.Outputs) != 1 {
		t.Fatal(result, uploadCalls, err)
	}
	request.BillingReady = func(string) error { return repository.ErrCanvasAttemptDispatched }
	_, err = executeCanvasGraphImage(context.Background(), request, execute, upload)
	if !errors.Is(err, repository.ErrCanvasAttemptDispatched) || uploadCalls != 1 {
		t.Fatal("duplicate executed", err)
	}
	request.BillingReady = func(string) error { return nil }
	failed := func(context.Context, string, string, []byte) (UploadedStorageObject, error) {
		return UploadedStorageObject{}, errors.New("storage failed after provider success")
	}
	result, err = executeCanvasGraphImage(context.Background(), request, execute, failed)
	if err != nil || result.Status != "processing" || len(result.Outputs) != 0 || result.BillingID != "bill" {
		t.Fatal("paid storage failure presented as success or retryable failure", result, err)
	}
}

func TestCanvasGraphImageRejectsOversizedDimensionsBeforeDecode(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	raw := data.Bytes()
	binary.BigEndian.PutUint32(raw[16:20], 9000)
	binary.BigEndian.PutUint32(raw[20:24], 9000)
	binary.BigEndian.PutUint32(raw[29:33], crc32.ChecksumIEEE(raw[12:29]))
	upload := func(context.Context, string, string, []byte) (UploadedStorageObject, error) {
		t.Fatal("oversized image uploaded")
		return UploadedStorageObject{}, nil
	}
	_, err := persistCanvasGraphImages(context.Background(), []string{
		"data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)}, upload)
	if err == nil || err.Error() != "模型输出规格超出能力限制" {
		t.Fatal("dimensions not checked before decode", err)
	}
}
