package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	_ "golang.org/x/image/webp"
)

type imageOperationCapability struct {
	Adapter   string   `json:"adapter"`
	Kinds     []string `json:"kinds"`
	MaxPixels int      `json:"maxPixels"`
	MaxEdge   int      `json:"maxEdge"`
	MaxInputs int      `json:"maxInputs"`
	MimeTypes []string `json:"mimeTypes"`
}

func imageCapability(raw string) (imageOperationCapability, error) {
	var root struct {
		ImageOperations imageOperationCapability `json:"imageOperations"`
	}
	if json.Unmarshal([]byte(raw), &root) != nil {
		return root.ImageOperations, errors.New("模型图片能力配置无效")
	}
	c := root.ImageOperations
	if c.MaxPixels <= 0 || c.MaxEdge <= 0 || c.MaxInputs < 1 || len(c.MimeTypes) == 0 || len(c.Kinds) == 0 {
		return c, errors.New("模型未配置经过验证的图片操作能力")
	}
	if c.Adapter != "openai-image-edit" {
		return c, errors.New("模型图片适配器不可用")
	}
	for _, kind := range c.Kinds {
		switch kind {
		case "camera_reframe", "lighting_edit", "multi_camera_grid":
		default:
			return c, errors.New("未知图片操作能力")
		}
	}
	return c, nil
}

func imageOperationModelCapability(kind, raw string) (imageOperationCapability, error) {
	if kind == "enhance" || kind == "element_edit" {
		// Shared decoder guards, not claims about the provider's output limits.
		c := imageOperationCapability{Adapter: "image-enhance", Kinds: []string{kind}, MaxPixels: 64_000_000, MaxEdge: 64_000_000, MaxInputs: 1, MimeTypes: []string{"image/png", "image/jpeg", "image/webp", "image/gif"}}
		if kind == "element_edit" {
			c.Adapter = "openai-mask-edit"
			c.MaxInputs = 3
		}
		return c, nil
	}
	c, err := imageCapability(raw)
	if err == nil && !containsImageString(c.Kinds, kind) {
		err = errors.New("模型不支持该图片操作")
	}
	return c, err
}
func containsImageString(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func decodeImageOperationParameters(raw json.RawMessage, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		return errors.New("图片操作参数无效")
	}
	return nil
}
func imageOperationRange(value, minValue, maxValue float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= minValue && value <= maxValue
}
func imageOperationPointValid(p *model.ImageOperationPoint) bool {
	return p != nil && imageOperationRange(p.X, 0, 1) && imageOperationRange(p.Y, 0, 1)
}
func readImageOperationAsset(ctx context.Context, key string) (model.ImageOperationAsset, image.Image, []byte, error) {
	asset := model.ImageOperationAsset{StorageKey: strings.TrimSpace(key)}
	id := serverStorageObjectID(asset.StorageKey)
	if id == "" {
		return asset, nil, nil, errors.New("图片必须是已上传的 server: 存储对象")
	}
	object, err := ReadableStorageObject(ctx, id)
	if err != nil {
		return asset, nil, nil, err
	}
	user, _ := UserFromContext(ctx)
	if err := validateOwnedImageOperationAsset(user.ID, object); err != nil {
		return asset, nil, nil, err
	}
	downloaded, err := DownloadStorageObject(id, "")
	if err != nil {
		return asset, nil, nil, err
	}
	defer downloaded.Stream.Close()
	raw, err := io.ReadAll(io.LimitReader(downloaded.Stream, (64<<20)+1))
	if err != nil || len(raw) > 64<<20 {
		return asset, nil, nil, errors.New("图片读取失败或文件过大")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 64_000_000 {
		return asset, nil, nil, errors.New("图片无法解码或像素超出限制")
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return asset, nil, nil, errors.New("图片字节解码失败")
	}
	asset.Width, asset.Height = config.Width, config.Height
	if format == "jpeg" {
		decoded = imageOperationOrientedImage{Image: decoded, orientation: imageOperationEXIFOrientation(raw)}
		asset.Width, asset.Height = decoded.Bounds().Dx(), decoded.Bounds().Dy()
	}
	switch format {
	case "png":
		asset.MimeType = "image/png"
	case "jpeg":
		asset.MimeType = "image/jpeg"
	case "webp":
		asset.MimeType = "image/webp"
	case "gif":
		asset.MimeType = "image/gif"
	default:
		return asset, nil, nil, errors.New("不支持的图片编码")
	}
	return asset, decoded, raw, nil
}
func validateImageOperationSpec(kind string, spec *model.ImageOperationSpec) error {
	switch kind {
	case "camera_reframe":
		var p model.ImageOperationCamera
		if err := decodeImageOperationParameters(spec.Parameters, &p); err != nil {
			return err
		}
		if !imageOperationRange(p.Azimuth, 0, 359.999999999) || !imageOperationRange(p.Elevation, -45, 45) || !imageOperationRange(p.FOV, 28, 110) || !imageOperationRange(p.Distance, .7, 3.8) || len(p.Prompt) > 4000 {
			return errors.New("机位参数越界")
		}
		spec.Prompt = fmt.Sprintf("Reconstruct the source photograph at azimuth %.2f degrees, elevation %.2f degrees, field of view %.2f degrees, relative camera distance %.2f. Preserve the subject identity, exact clothing, props and spatial layout. Change only the camera viewpoint; do not add subjects. Unseen surfaces may need plausible reconstruction. Additional camera direction: %s", p.Azimuth, p.Elevation, p.FOV, p.Distance, p.Prompt)
	case "lighting_edit":
		var p model.ImageOperationLighting
		if err := decodeImageOperationParameters(spec.Parameters, &p); err != nil {
			return err
		}
		if (!p.Main.Enabled || p.Main.Intensity == 0) && (!p.Fill.Enabled || p.Fill.Intensity == 0) && strings.TrimSpace(p.Prompt) == "" && len(spec.Inputs) == 0 {
			return errors.New("请启用有效光源或填写光影要求")
		}
		if len(p.Prompt) > 4000 {
			return errors.New("光影说明过长")
		}
		descriptions := []string{}
		for index, light := range []model.ImageOperationLight{p.Main, p.Fill} {
			if !imageOperationRange(light.Azimuth, 0, 359.999999999) || !imageOperationRange(light.Elevation, -90, 90) || !imageOperationRange(light.Intensity, 0, 1) || !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(light.Color) {
				return errors.New("光源参数无效")
			}
			band := "off"
			if light.Enabled {
				switch {
				case light.Intensity == 0:
					band = "none"
				case light.Intensity <= .25:
					band = "low"
				case light.Intensity <= .5:
					band = "medium"
				case light.Intensity <= .75:
					band = "high"
				default:
					band = "very high"
				}
			}
			descriptions = append(descriptions, fmt.Sprintf("light %d enabled=%t azimuth=%.2f elevation=%.2f intensity=%.3f (%s) color=%s", index+1, light.Enabled, light.Azimuth, light.Elevation, light.Intensity, band, light.Color))
		}
		spec.Prompt = "Relight the original photograph. Preserve identity, camera viewpoint, composition, subject positions and geometry. " + strings.Join(descriptions, "; ") + ". Optional additional reference is lighting guidance only. Additional lighting direction: " + p.Prompt
	case "multi_camera_grid":
		var p model.ImageOperationGrid
		if err := decodeImageOperationParameters(spec.Parameters, &p); err != nil {
			return err
		}
		if p.PresetKey != "multi-camera-9" || p.PresetVersion != 1 {
			return errors.New("九宫格预设或版本无效")
		}
		spec.Prompt = "Generate exactly ONE image containing a clearly separated 3 by 3 grid of nine different camera views of the source scene. Read left to right, top to bottom: front wide shot, left-front 45 degrees, right-front 45 degrees, left profile, front medium shot, right profile, elevated overhead, low angle, rear view. Preserve the same subject identity, clothing, props, spatial layout, lighting and visual style in all nine cells. Compose every cell independently. Do not return nine files. Do not duplicate the source frame nine times."
	case "enhance":
		if err := decodeImageOperationParameters(spec.Parameters, &struct{}{}); err != nil {
			return err
		}
		spec.Prompt = "Enhance the source image's clarity and fine detail, reduce compression artifacts and noise, and improve natural sharpness. Preserve the original subject identity, composition, aspect ratio, colors, text and scene content as closely as possible. Do not add or remove objects, crop, stretch or stylize the scene. Return exactly one enhanced image."
	case "element_edit":
		var p model.ImageOperationElement
		if err := decodeImageOperationParameters(spec.Parameters, &p); err != nil {
			return err
		}
		if len(p.Selections) == 0 || len(p.Selections) > 1000 || len(p.Instruction) > 4000 || len(p.Label) > 500 {
			return errors.New("请选择有效的编辑范围")
		}
		for _, selection := range p.Selections {
			switch selection.Kind {
			case "rect":
				if !imageOperationPointValid(selection.Start) || !imageOperationPointValid(selection.End) || selection.Start.X == selection.End.X || selection.Start.Y == selection.End.Y {
					return errors.New("框选范围无效")
				}
			case "stroke":
				if !imageOperationRange(selection.Width, .000001, 1) || len(selection.Points) == 0 || len(selection.Points) > 100000 || (selection.Mode != "" && selection.Mode != "paint" && selection.Mode != "erase") {
					return errors.New("笔刷范围无效")
				}
				for _, point := range selection.Points {
					if !imageOperationPointValid(&point) {
						return errors.New("笔刷坐标越界")
					}
				}
			default:
				return errors.New("未知选区类型")
			}
		}
		switch p.Action {
		case "modify":
			if strings.TrimSpace(p.Instruction) == "" {
				return errors.New("修改操作需要指令")
			}
			spec.Prompt = "Edit only the independent mask selection in the source image. Preserve the unselected scene as closely as possible. Selected element: " + p.Label + ". Requested modification: " + p.Instruction
		case "move":
			if !imageOperationPointValid(p.Target) {
				return errors.New("移动操作需要归一化目标点")
			}
			spec.Prompt = fmt.Sprintf("Move the selected object (%s) to normalized image coordinate (%.5f, %.5f). The mask covers source object, destination and background repair. Naturally reconstruct the vacated background; preserve object identity, scale and the unselected scene. %s", p.Label, p.Target.X, p.Target.Y, p.Instruction)
		default:
			return errors.New("元素操作只支持修改或移动")
		}
	case "grid_split":
		var p model.ImageOperationSplit
		if err := decodeImageOperationParameters(spec.Parameters, &p); err != nil {
			return err
		}
		if len(p.Horizontal) > 11 || len(p.Vertical) > 11 {
			return errors.New("切分最多支持12行12列")
		}
		boundaries := func(lines []float64, size int) ([]int, error) {
			result := []int{0}
			prev := 0.
			for _, line := range lines {
				if !imageOperationRange(line, 0, 1) || line <= prev || line >= 1 {
					return nil, errors.New("切分线必须有限、递增且位于图像内部")
				}
				pixel := int(math.Floor(line*float64(size) + .5))
				if pixel <= result[len(result)-1] || pixel >= size {
					return nil, errors.New("切分产生了零面积单元格")
				}
				result = append(result, pixel)
				prev = line
			}
			return append(result, size), nil
		}
		xs, err := boundaries(p.Vertical, spec.Source.Width)
		if err != nil {
			return err
		}
		ys, err := boundaries(p.Horizontal, spec.Source.Height)
		if err != nil {
			return err
		}
		if len(p.Selected) == 0 || len(p.Selected) > (len(xs)-1)*(len(ys)-1) {
			return errors.New("请选择合法切片")
		}
		selected := append([]int(nil), p.Selected...)
		sort.Ints(selected)
		for index, cell := range selected {
			if cell < 0 || cell >= (len(xs)-1)*(len(ys)-1) || (index > 0 && cell == selected[index-1]) {
				return errors.New("切片索引无效或重复")
			}
			row, col := cell/(len(xs)-1), cell%(len(xs)-1)
			spec.Cells = append(spec.Cells, model.ImageOperationCell{CellIndex: cell, X: xs[col], Y: ys[row], Width: xs[col+1] - xs[col], Height: ys[row+1] - ys[row]})
		}
		spec.Prompt = "Local lossless PNG grid crop; no AI inference or billing."
	default:
		return errors.New("未知图片操作")
	}
	return nil
}
func validateImageOperationInputs(kind string, spec model.ImageOperationSpec, images map[string]image.Image) error {
	roles := map[string]int{}
	for _, input := range spec.Inputs {
		roles[input.Role]++
		if roles[input.Role] > 1 {
			return errors.New("输入角色重复")
		}
		switch input.Role {
		case "reference":
			if kind != "lighting_edit" {
				return errors.New("该操作不接受附加参考图")
			}
		case "source_png", "mask":
			if kind != "element_edit" {
				return errors.New("该操作不接受蒙版输入")
			}
			if input.MimeType != "image/png" || input.Width != spec.Source.Width || input.Height != spec.Source.Height {
				return errors.New("标准源PNG和蒙版必须与原图同尺寸")
			}
		default:
			return errors.New("未知输入角色")
		}
	}
	if kind != "element_edit" {
		return nil
	}
	if roles["mask"] != 1 || roles["source_png"] != 1 {
		return errors.New("元素编辑需要独立原图PNG和蒙版PNG")
	}
	mask := images["mask"]
	nonempty := false
	bounds := mask.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y && !nonempty; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := mask.At(x, y).RGBA()
			if a > 0 && (r+g+b)/3 > 32767 {
				nonempty = true
				break
			}
		}
	}
	if !nonempty {
		return errors.New("蒙版没有有效的白色编辑区域")
	}
	return nil
}

func validateOwnedImageOperationAsset(userID string, object model.StorageObject) error {
	if userID == "" || object.CreatedBy != userID || object.DeletedAt != "" {
		return errors.New("图片不属于当前用户或已删除")
	}
	if object.Bytes <= 0 || object.Bytes > 64<<20 {
		return errors.New("图片文件大小超出限制")
	}
	return nil
}

func validateImageOperationOutput(raw []byte, capability imageOperationCapability) (model.ImageOperationAsset, error) {
	asset := model.ImageOperationAsset{}
	if len(raw) == 0 || len(raw) > 64<<20 {
		return asset, errors.New("模型输出文件为空或过大")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > int64(capability.MaxPixels) || config.Width > capability.MaxEdge || config.Height > capability.MaxEdge {
		return asset, errors.New("模型输出规格超出能力限制")
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return asset, errors.New("模型输出图片字节解码失败")
	}
	if format == "jpeg" {
		decoded = imageOperationOrientedImage{Image: decoded, orientation: imageOperationEXIFOrientation(raw)}
	}
	asset.Width, asset.Height = decoded.Bounds().Dx(), decoded.Bounds().Dy()
	switch format {
	case "png":
		asset.MimeType = "image/png"
	case "jpeg":
		asset.MimeType = "image/jpeg"
	case "webp":
		asset.MimeType = "image/webp"
	case "gif":
		asset.MimeType = "image/gif"
	default:
		return asset, errors.New("模型输出图片编码不支持")
	}
	if !containsImageString(capability.MimeTypes, asset.MimeType) {
		return asset, errors.New("模型输出格式未声明支持")
	}
	return asset, nil
}

func syncImageOperationStorageOrigins(op model.ImageOperation) {
	refs := []storageOriginRef{{Kind: "image", Role: "source", StorageKey: op.Spec.Source.StorageKey, MimeType: op.Spec.Source.MimeType}}
	for _, input := range op.Spec.Inputs {
		refs = append(refs, storageOriginRef{Kind: "image", Role: input.Role, StorageKey: input.StorageKey, MimeType: input.MimeType})
	}
	for _, result := range op.Results {
		origin := storageOrigin{ProjectID: op.ProjectID, Prompt: op.Spec.Prompt, Title: op.Kind, Width: result.Width, Height: result.Height, References: refs, Settings: map[string]any{"imageOperation": map[string]any{"kind": op.Kind, "execution": op.Execution, "parameters": json.RawMessage(op.Spec.Parameters), "sourceNodeId": op.SourceNodeID, "sourceStorageKey": op.Spec.Source.StorageKey}, "model": op.Spec.Model, "channelId": op.Spec.ChannelID}}
		_ = repository.UpdateStorageObjectOrigin(op.UserID, serverStorageObjectID(result.StorageKey), op.ProjectID, op.Spec.Prompt, "", encodeStorageOrigin(origin))
	}
}
