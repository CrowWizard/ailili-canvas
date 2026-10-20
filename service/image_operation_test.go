package service

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func imageOperationTestSpec(width, height int, parameters string) model.ImageOperationSpec {
	return model.ImageOperationSpec{Source: model.ImageOperationAsset{StorageKey: "server:source", MimeType: "image/png", Width: width, Height: height}, Parameters: json.RawMessage(parameters)}
}
func TestImageOperationSplitUsesAdjacentIntegerBounds(t *testing.T) {
	spec := imageOperationTestSpec(7, 5, `{"horizontalLines":[0.5],"verticalLines":[0.3333333333333333,0.6666666666666666],"selectedCells":[5,0,2]}`)
	if err := validateImageOperationSpec("grid_split", &spec); err != nil {
		t.Fatal(err)
	}
	expected := []model.ImageOperationCell{{CellIndex: 0, X: 0, Y: 0, Width: 2, Height: 3}, {CellIndex: 2, X: 5, Y: 0, Width: 2, Height: 3}, {CellIndex: 5, X: 5, Y: 3, Width: 2, Height: 2}}
	if len(spec.Cells) != len(expected) {
		t.Fatalf("cells=%+v", spec.Cells)
	}
	for i, want := range expected {
		if spec.Cells[i] != want {
			t.Fatalf("cell %d=%+v; want %+v", i, spec.Cells[i], want)
		}
	}
	for _, parameters := range []string{
		`{"horizontalLines":[],"verticalLines":[0.01,0.02],"selectedCells":[0]}`,
		`{"horizontalLines":[],"verticalLines":[0.5,0.5],"selectedCells":[0]}`,
		`{"horizontalLines":[],"verticalLines":[0.7,0.3],"selectedCells":[0]}`,
		`{"horizontalLines":[],"verticalLines":[],"selectedCells":[0,0]}`,
		`{"horizontalLines":[],"verticalLines":[],"selectedCells":[1]}`,
		`{"horizontalLines":[],"verticalLines":[],"selectedCells":[]}`,
		`{"horizontalLines":[],"verticalLines":[1e999],"selectedCells":[0]}`,
	} {
		invalid := imageOperationTestSpec(7, 5, parameters)
		if err := validateImageOperationSpec("grid_split", &invalid); err == nil {
			t.Fatalf("accepted invalid crop: %s", parameters)
		}
	}
}
func TestImageOperationAllKindsFreezeValidatedPrompts(t *testing.T) {
	valid := map[string]string{
		"camera_reframe":    `{"azimuthDeg":45,"elevationDeg":20,"fovDeg":60,"distance":1.2,"prompt":"side view"}`,
		"lighting_edit":     `{"main":{"enabled":true,"azimuthDeg":45,"elevationDeg":30,"intensity":0.75,"colorHex":"#ffffff"},"fill":{"enabled":false,"azimuthDeg":0,"elevationDeg":0,"intensity":0,"colorHex":"#ffffff"},"smartPrompt":"soft shadows"}`,
		"multi_camera_grid": `{"presetKey":"multi-camera-9","presetVersion":1}`,
		"enhance":           `{}`,
		"element_edit":      `{"action":"modify","selections":[{"kind":"stroke","mode":"paint","points":[{"x":0.2,"y":0.3}],"width":0.02}],"label":"shirt","instruction":"make red","moveTarget":null}`,
		"grid_split":        `{"horizontalLines":[],"verticalLines":[],"selectedCells":[0]}`,
	}
	for kind, parameters := range valid {
		t.Run(kind, func(t *testing.T) {
			spec := imageOperationTestSpec(7, 5, parameters)
			if err := validateImageOperationSpec(kind, &spec); err != nil {
				t.Fatal(err)
			}
			if string(spec.Parameters) != parameters {
				t.Fatal("validation changed input snapshot")
			}
		})
	}
	invalid := map[string]string{
		"camera_reframe":    `{"azimuthDeg":360,"elevationDeg":0,"fovDeg":60,"distance":1,"prompt":""}`,
		"lighting_edit":     `{"main":{"enabled":false,"azimuthDeg":0,"elevationDeg":0,"intensity":0,"colorHex":"#ffffff"},"fill":{"enabled":false,"azimuthDeg":0,"elevationDeg":0,"intensity":0,"colorHex":"#ffffff"},"smartPrompt":""}`,
		"multi_camera_grid": `{"presetKey":"multi-camera-9","presetVersion":2}`,
		"enhance":           `{"scale":4}`,
		"element_edit":      `{"action":"move","selections":[{"kind":"rect","start":{"x":0,"y":0},"end":{"x":0.2,"y":0.3}}],"label":"shirt","instruction":"","moveTarget":null}`,
	}
	for kind, parameters := range invalid {
		spec := imageOperationTestSpec(7, 5, parameters)
		if err := validateImageOperationSpec(kind, &spec); err == nil {
			t.Fatalf("accepted invalid %s", kind)
		}
	}
}
func TestImageOperationNativeMaskConvertsWhiteToTransparent(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	source.SetNRGBA(0, 0, color.NRGBA{255, 255, 255, 255})
	source.SetNRGBA(1, 0, color.NRGBA{0, 0, 0, 255})
	raw, err := imageOperationNativeMask(source)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, selected := decoded.At(0, 0).RGBA()
	_, _, _, preserved := decoded.At(1, 0).RGBA()
	if selected != 0 || preserved != 65535 {
		t.Fatalf("native mask alpha selected=%d preserved=%d", selected, preserved)
	}
	spec := imageOperationTestSpec(2, 1, `{}`)
	spec.Inputs = []model.ImageOperationInput{{ImageOperationAsset: model.ImageOperationAsset{StorageKey: "server:png", MimeType: "image/png", Width: 2, Height: 1}, Role: "source_png"}, {ImageOperationAsset: model.ImageOperationAsset{StorageKey: "server:mask", MimeType: "image/png", Width: 2, Height: 1}, Role: "mask"}}
	if err := validateImageOperationInputs("element_edit", spec, map[string]image.Image{"mask": source}); err != nil {
		t.Fatal(err)
	}
	if err := validateImageOperationInputs("element_edit", spec, map[string]image.Image{"mask": image.NewNRGBA(image.Rect(0, 0, 2, 1))}); err == nil {
		t.Fatal("accepted empty mask")
	}
	spec.Inputs[1].Width = 1
	if err := validateImageOperationInputs("element_edit", spec, map[string]image.Image{"mask": source}); err == nil {
		t.Fatal("accepted wrong mask dimensions")
	}
}
func TestImageEnhancementOutputRequiresDecodedImage(t *testing.T) {
	capability := imageOperationCapability{MaxEdge: 100, MaxPixels: 10000, MimeTypes: []string{"image/png"}}
	for _, dimensions := range []image.Point{{7, 5}, {14, 10}} {
		var buffer bytes.Buffer
		if err := png.Encode(&buffer, image.NewNRGBA(image.Rectangle{Max: dimensions})); err != nil {
			t.Fatal(err)
		}
		asset, err := validateImageOperationOutput(buffer.Bytes(), capability)
		if err != nil {
			t.Fatal(err)
		}
		if asset.Width != dimensions.X || asset.Height != dimensions.Y {
			t.Fatalf("actual output dimensions lost: %+v", asset)
		}
		raw := buffer.Bytes()
		if _, err := validateImageOperationOutput(raw[:len(raw)/2], capability); err == nil {
			t.Fatal("accepted truncated image bytes")
		}
	}
	if _, err := validateImageOperationOutput([]byte(`{"status":"succeeded"}`), capability); err == nil {
		t.Fatal("accepted success text without image")
	}
}
func TestImageOperationInputOwnershipAndCapabilities(t *testing.T) {
	owner := model.StorageObject{CreatedBy: "owner", Bytes: 100}
	if err := validateOwnedImageOperationAsset("owner", owner); err != nil {
		t.Fatal(err)
	}
	if err := validateOwnedImageOperationAsset("other", owner); err == nil {
		t.Fatal("accepted cross-account image")
	}
	owner.DeletedAt = "deleted"
	if err := validateOwnedImageOperationAsset("owner", owner); err == nil {
		t.Fatal("accepted deleted image")
	}
	for _, raw := range []string{`{}`, `{"imageOperations":{"adapter":"openai-image-edit","kinds":["upscale"],"maxPixels":1000,"maxEdge":100,"maxInputs":1,"mimeTypes":["image/png"]}}`, `{"imageOperations":{"adapter":"openai-image-edit","kinds":["element_edit"],"maxPixels":1000,"maxEdge":100,"maxInputs":3,"mimeTypes":["image/png"]}}`} {
		if _, err := imageCapability(raw); err == nil {
			t.Fatalf("invented unsupported capability: %s", raw)
		}
	}
}

func TestImageOperationManualMaskUsesDefaultImageModel(t *testing.T) {
	c, err := imageOperationModelCapability("element_edit", "{}")
	if err != nil {
		t.Fatal(err)
	}
	if c.Adapter != "openai-mask-edit" {
		t.Fatalf("manual selection lost its independent native mask: %s", c.Adapter)
	}
	if _, err := imageOperationModelCapability("camera_reframe", "{}"); err == nil {
		t.Fatal("manual editing must not enable unrelated unconfigured operations")
	}
	for _, parameters := range []string{
		`{"action":"modify","selections":[],"label":"","instruction":"change color","moveTarget":null}`,
		`{"action":"modify","selections":[{"kind":"segment"}],"label":"","instruction":"change color","moveTarget":null}`,
	} {
		spec := imageOperationTestSpec(7, 5, parameters)
		if err := validateImageOperationSpec("element_edit", &spec); err == nil {
			t.Fatalf("accepted missing or automatic selection: %s", parameters)
		}
	}
}
func TestImageOperationEXIFOrientationMatchesBrowserPixels(t *testing.T) {
	tiff := make([]byte, 26)
	copy(tiff, "II")
	binary.LittleEndian.PutUint16(tiff[2:4], 42)
	binary.LittleEndian.PutUint32(tiff[4:8], 8)
	binary.LittleEndian.PutUint16(tiff[8:10], 1)
	binary.LittleEndian.PutUint16(tiff[10:12], 0x112)
	binary.LittleEndian.PutUint16(tiff[12:14], 3)
	binary.LittleEndian.PutUint32(tiff[14:18], 1)
	binary.LittleEndian.PutUint16(tiff[18:20], 6)
	segment := append([]byte("Exif\x00\x00"), tiff...)
	raw := []byte{0xff, 0xd8, 0xff, 0xe1, 0, byte(len(segment) + 2)}
	raw = append(raw, segment...)
	if orientation := imageOperationEXIFOrientation(raw); orientation != 6 {
		t.Fatalf("orientation=%d", orientation)
	}
	original := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	original.SetNRGBA(0, 1, color.NRGBA{R: 255, A: 255})
	oriented := imageOperationOrientedImage{Image: original, orientation: 6}
	if oriented.Bounds() != image.Rect(0, 0, 2, 3) {
		t.Fatalf("bounds=%v", oriented.Bounds())
	}
	r, _, _, _ := oriented.At(0, 0).RGBA()
	if r != 65535 {
		t.Fatal("orientation pixel mapping differs from browser")
	}
}
