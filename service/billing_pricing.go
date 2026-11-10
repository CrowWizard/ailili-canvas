package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"strconv"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func billingDimension(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "auto"
	}
	return s
}
func billingVideoSize(s string) string {
	s = billingDimension(s)
	if parts := strings.Split(s, "x"); len(parts) == 2 {
		w, e1 := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 32)
		h, e2 := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 32)
		if e1 == nil && e2 == nil && w > 0 && h > 0 {
			return strconv.FormatInt(min(w, h), 10) + "p"
		}
	}
	return s
}
func normalizeModelPrice(p model.ModelCost) model.ModelCost {
	p.Model = strings.TrimSpace(p.Model)
	p.UsageSource = strings.ToLower(strings.TrimSpace(p.UsageSource))
	if p.UsageSource == "" {
		p.UsageSource = "result"
	}
	if p.Image != nil {
		v := *p.Image
		v.Unit = strings.ToLower(strings.TrimSpace(v.Unit))
		if v.Unit == "" {
			v.Unit = "image"
		}
		v.Rules = append([]model.ImagePriceRule(nil), v.Rules...)
		for i := range v.Rules {
			v.Rules[i].Size = billingDimension(v.Rules[i].Size)
			v.Rules[i].Quality = billingDimension(v.Rules[i].Quality)
		}
		p.Image = &v
	}
	if p.Video != nil {
		v := *p.Video
		v.Unit = strings.ToLower(strings.TrimSpace(v.Unit))
		v.TokenField = strings.ToLower(strings.TrimSpace(v.TokenField))
		v.Rules = append([]model.VideoPriceRule(nil), v.Rules...)
		for i := range v.Rules {
			v.Rules[i].Size = billingVideoSize(v.Rules[i].Size)
			v.Rules[i].Audio = strings.ToLower(strings.TrimSpace(v.Rules[i].Audio))
			v.Rules[i].RefVideo = billingRefVideoRule(v.Rules[i].RefVideo)
		}
		p.Video = &v
	}
	if p.Type != model.AIModelTypeVideo || p.Video == nil || p.Video.Unit != "token" {
		p.ReserveCredits = 0
	}
	return p
}
func ValidateModelCost(p model.ModelCost) error {
	p = normalizeModelPrice(p)
	invalid := func() error { return fmt.Errorf("模型 %s 的计价配置无效", p.Model) }
	if p.Model == "" || p.ReserveCredits < 0 || (p.UsageSource != "request" && p.UsageSource != "result") {
		return invalid()
	}
	if p.UsageSource == "request" && (p.Type == model.AIModelTypeText ||
		p.Type == model.AIModelTypeVideo && p.Video != nil && p.Video.Unit == "token") {
		return invalid()
	}
	n := 0
	for _, present := range []bool{p.Text != nil, p.Image != nil, p.Video != nil, p.Audio != nil} {
		if present {
			n++
		}
	}
	if n != 1 {
		return invalid()
	}
	switch p.Type {
	case model.AIModelTypeText:
		if p.Text == nil {
			return invalid()
		}
		t := p.Text
		if t.InputCredits < 0 || t.OutputCredits < 0 || t.CachedInputCredits < 0 {
			return invalid()
		}
	case model.AIModelTypeImage:
		if p.Image == nil || len(p.Image.Rules) == 0 {
			return invalid()
		}
		if p.Image.Unit != "image" && p.Image.Unit != "request" {
			return invalid()
		}
		seen := map[string]bool{}
		for _, r := range p.Image.Rules {
			k := r.Size + "\x00" + r.Quality
			if r.Credits < 0 || seen[k] {
				return invalid()
			}
			seen[k] = true
		}
	case model.AIModelTypeVideo:
		if p.Video == nil || len(p.Video.Rules) == 0 {
			return invalid()
		}
		v := p.Video
		if v.Unit != "second" && v.Unit != "request" && v.Unit != "token" {
			return invalid()
		}
		if v.Unit == "token" && v.TokenField != "output" && v.TokenField != "total" {
			return invalid()
		}
		if v.Unit != "token" && v.TokenField != "" {
			return invalid()
		}
		seen := map[string]bool{}
		for _, r := range v.Rules {
			k := r.Size + "\x00" + r.Audio + "/" + billingRefVideoRule(r.RefVideo)
			if r.Credits < 0 || seen[k] || (r.Audio != "any" && r.Audio != "on" && r.Audio != "off") || !billingRefVideoValid(r.RefVideo) || (v.Unit == "token" && r.Credits > 0 && p.ReserveCredits == 0) {
				return invalid()
			}
			seen[k] = true
		}
	case model.AIModelTypeAudio:
		if p.Audio == nil || p.Audio.Credits < 0 {
			return invalid()
		}
	default:
		return invalid()
	}
	return nil
}
func validateConfiguredModelPrices(prices []model.ModelCost) error {
	modelIDs := make([]string, 0, len(prices))
	seen := make(map[string]bool, len(prices))
	for _, p := range prices {
		p.Model = strings.TrimSpace(p.Model)
		if err := ValidateModelCost(p); err != nil {
			return err
		}
		if seen[p.Model] {
			return fmt.Errorf("模型 %s 存在重复计价配置", p.Model)
		}
		seen[p.Model] = true
		modelIDs = append(modelIDs, p.Model)
	}
	types, err := repository.GetAIModelTypes(modelIDs)
	if err != nil {
		return err
	}
	for i, p := range prices {
		name := modelIDs[i]
		if catalogType, ok := types[name]; !ok || catalogType != p.Type {
			return fmt.Errorf("模型 %s 的计价类型与全局模型配置不一致", name)
		}
	}
	return nil
}
func GetModelPrice(name string) (model.ModelCost, error) {
	name = strings.TrimSpace(name)
	settings, err := repository.GetSettings()
	if err != nil {
		return model.ModelCost{}, err
	}
	var found *model.ModelCost
	for _, p := range settings.Public.ModelChannel.ModelCosts {
		if strings.TrimSpace(p.Model) == name {
			if found != nil {
				return model.ModelCost{}, safeMessageError{message: "模型存在重复计价配置"}
			}
			p = normalizeModelPrice(p)
			found = &p
		}
	}
	if found == nil {
		return model.ModelCost{}, safeMessageError{message: "模型尚未配置计价，请联系管理员"}
	}
	if err = ValidateModelCost(*found); err != nil {
		return model.ModelCost{}, safeMessageError{message: err.Error()}
	}
	catalog, ok, err := repository.GetAIModelByModelID(name)
	if err != nil {
		return model.ModelCost{}, err
	}
	if !ok || !catalog.Enabled || catalog.ModelType != found.Type {
		return model.ModelCost{}, safeMessageError{message: "模型计价类型与全局模型配置不一致"}
	}
	return *found, nil
}
func billingJSONObject(body []byte) (map[string]any, error) {
	var m map[string]any
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	if err := d.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("计量 JSON 必须为对象")
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return nil, errors.New("计量 JSON 包含多余内容")
	}
	return m, nil
}
func billingRequestObject(body []byte, contentType string) (map[string]any, error) {
	media, params, err := mime.ParseMediaType(contentType)
	if err != nil && contentType != "" {
		return nil, err
	}
	if media != "multipart/form-data" {
		return billingJSONObject(body)
	}
	if params["boundary"] == "" {
		return nil, errors.New("缺少 multipart boundary")
	}
	r := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	m := map[string]any{}
	for {
		p, err := r.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		name := p.FormName()
		if p.FileName() != "" && videoReferenceRole(name) == "reference_video" {
			m["input_video"] = "file"
		}
		if p.FileName() == "" && billingRequestField(name) {
			b, e := io.ReadAll(io.LimitReader(p, 4097))
			if e != nil {
				return nil, e
			}
			if len(b) > 4096 {
				return nil, errors.New("计价参数过长")
			}
			if _, exists := m[name]; exists {
				return nil, errors.New("重复计价参数")
			}
			m[name] = string(b)
		}
		if err = p.Close(); err != nil {
			return nil, err
		}
	}
	return m, nil
}
func billingRequestField(s string) bool {
	switch s {
	case "resolution_name":
		return true
	case "size", "resolution", "quality", "n", "count", "num_images", "sampleCount", "duration", "seconds", "durationSeconds", "duration_seconds", "generate_audio", "generateAudio", "audio", "durationMillis":
		return true
	}
	return false
}
func billingString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return string(x)
	case bool:
		if x {
			return "on"
		}
		return "off"
	}
	return ""
}
func billingFirst(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return v
		}
	}
	return nil
}
func billingRequestDimension(m map[string]any, keys ...string) (string, error) {
	for _, key := range keys {
		if v, exists := m[key]; exists && v != nil {
			s, ok := v.(string)
			if !ok {
				return "", errors.New("计价规格必须为字符串")
			}
			return billingDimension(s), nil
		}
	}
	return "auto", nil
}
func billingInteger(v any) (int64, error) {
	s := billingString(v)
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, errors.New("用量必须为非负且未溢出的整数")
	}
	return n, nil
}
func billingMillis(v any) (int64, error) {
	s := strings.TrimSpace(billingString(v))
	if strings.HasSuffix(s, "s") {
		s = strings.TrimSuffix(s, "s")
	}
	if len(s) > 128 || strings.Contains(s, "/") {
		return 0, errors.New("视频时长必须为十进制秒数")
	}
	for i, r := range s {
		if r >= '0' && r <= '9' || r == '.' || i == 0 && (r == '+' || r == '-') {
			continue
		}
		return 0, errors.New("视频时长必须为十进制秒数")
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Sign() < 0 {
		return 0, errors.New("视频时长无效")
	}
	r.Mul(r, big.NewRat(1000, 1))
	if !r.IsInt() || !r.Num().IsInt64() {
		return 0, errors.New("视频时长超出毫秒精度或范围")
	}
	return r.Num().Int64(), nil
}
func billingAudio(v any) (string, error) {
	if v == nil {
		return "any", nil
	}
	s := strings.ToLower(strings.TrimSpace(billingString(v)))
	switch s {
	case "true", "1", "on":
		return "on", nil
	case "false", "0", "off":
		return "off", nil
	case "any", "auto", "":
		return "any", nil
	}
	return "", errors.New("音频计价参数无效")
}
func imageBillingRate(p model.ModelCost, size, quality string) (int, error) {
	size, quality = billingDimension(size), billingDimension(quality)
	rate, best := 0, -1
	for _, r := range p.Image.Rules {
		rs, rq := billingDimension(r.Size), billingDimension(r.Quality)
		if (rs != "auto" && rs != size) || (rq != "auto" && rq != quality) {
			continue
		}
		// Exact combinations win; among single-dimension overrides size wins.
		score := 0
		if rs != "auto" {
			score += 2
		}
		if rq != "auto" {
			score++
		}
		if score > best {
			rate, best = r.Credits, score
		}
	}
	if best >= 0 {
		return rate, nil
	}
	return 0, safeMessageError{message: "未配置此图片尺寸和质量的计价规则"}
}
func videoBillingRate(p model.ModelCost, size, audio, refVideo string) (int, error) {
	refVideo = billingRefVideoRule(refVideo)
	size = billingVideoSize(size)
	rate, best := 0, -1
	for _, r := range p.Video.Rules {
		rs := billingVideoSize(r.Size)
		rv := billingRefVideoRule(r.RefVideo)
		if (rs != "auto" && rs != size) || (r.Audio != "any" && r.Audio != audio) || (rv != "any" && rv != refVideo) {
			continue
		}
		// Keep exact audio ahead of any within each size; explicit size wins ties.
		score := 0
		if rs != "auto" {
			score += 4
		}
		if r.Audio != "any" {
			score += 2
		}
		if rv != "any" {
			score++
		}
		if score > best {
			rate, best = r.Credits, score
		}
	}
	if best >= 0 {
		return rate, nil
	}
	return 0, safeMessageError{message: "未配置此视频规格和音频的计价规则"}
}

// billingRounded sums exact fixed-point numerators, then rounds up once to an integer point.
func billingRounded(denominator int64, terms ...[2]int64) (int, error) {
	total := new(big.Int)
	product := new(big.Int)
	for _, term := range terms {
		if term[0] < 0 || term[1] < 0 {
			return 0, errors.New("负计量值")
		}
		product.Mul(big.NewInt(term[0]), big.NewInt(term[1]))
		total.Add(total, product)
	}
	total.Add(total, big.NewInt(denominator-1))
	total.Quo(total, big.NewInt(denominator))
	maxInt := int64(^uint(0) >> 1)
	if !total.IsInt64() || total.Int64() > maxInt {
		return 0, errors.New("计费金额溢出")
	}
	return int(total.Int64()), nil
}
func QuoteModelBilling(p model.ModelCost, body []byte, contentType string) (model.BillingRequest, int, error) {
	q := model.BillingRequest{Size: "auto", Quality: "auto", Audio: "any", Count: 1}
	if err := ValidateModelCost(p); err != nil {
		return q, 0, err
	}
	p = normalizeModelPrice(p)
	m, err := billingRequestObject(body, contentType)
	if err != nil {
		return q, 0, err
	}
	if p.Type == model.AIModelTypeText {
		q.EstimatedInputTokens, err = EstimateBillingInputTokens(p.Model, m)
		if err != nil {
			return q, 0, err
		}
		reserved, err := billingRounded(1000000, [2]int64{q.EstimatedInputTokens, p.Text.InputCredits})
		if err == nil && (p.Text.InputCredits > 0 || p.Text.OutputCredits > 0 || p.Text.CachedInputCredits > 0) {
			reserved = max(1, reserved)
		}
		return q, reserved, err
	}
	if p.Type == model.AIModelTypeAudio {
		return q, p.Audio.Credits, nil
	}
	// Native Gemini uses generationConfig / parameters instead of OpenAI top-level fields.
	if g, ok := m["generationConfig"].(map[string]any); ok {
		for k, v := range g {
			if _, exists := m[k]; !exists {
				m[k] = v
			}
		}
		if image, ok := g["imageConfig"].(map[string]any); ok {
			if m["size"] == nil {
				m["size"] = image["imageSize"]
			}
		}
	}
	if g, ok := m["parameters"].(map[string]any); ok {
		for k, v := range g {
			if _, exists := m[k]; !exists {
				m[k] = v
			}
		}
	}
	if p.Type == model.AIModelTypeVideo {
		if metadata, ok := m["metadata"].(map[string]any); ok {
			for _, field := range []string{"resolution", "generate_audio", "generateAudio", "audio"} {
				if _, exists := m[field]; !exists && metadata[field] != nil {
					m[field] = metadata[field]
				}
			}
			if parameters, ok := metadata["parameters"].(map[string]any); ok {
				for _, field := range []string{"resolution", "generate_audio", "generateAudio", "audio"} {
					if _, exists := m[field]; !exists {
						m[field] = parameters[field]
					}
				}
			}
		}
	}
	if p.Type == model.AIModelTypeVideo {
		q.RefVideo = "off"
		if billingHasReferenceVideo(m) {
			q.RefVideo = "on"
		}
	}
	q.Size, err = billingRequestDimension(m, "size", "resolution")
	if p.Type == model.AIModelTypeVideo {
		// 名义分辨率决定计价档位，编码对齐后的像素尺寸只作未声明档位时的回退。
		q.Size, err = billingRequestDimension(m, "resolution", "resolution_name", "size")
	}
	if err != nil {
		return q, 0, err
	}
	q.Quality, err = billingRequestDimension(m, "quality")
	if err != nil {
		return q, 0, err
	}
	if v := billingFirst(m, "n", "count", "num_images", "sampleCount"); v != nil {
		n, e := billingInteger(v)
		if e != nil || n < 1 || uint64(n) > uint64(^uint(0)>>1) {
			return q, 0, errors.New("输出数量无效")
		}
		q.Count = int(n)
	}
	q.Audio, err = billingAudio(billingFirst(m, "generate_audio", "generateAudio", "audio"))
	if err != nil {
		return q, 0, err
	}
	if v := billingFirst(m, "seconds", "duration", "durationSeconds", "duration_seconds"); v != nil {
		q.DurationMillis, err = billingMillis(v)
		if err != nil {
			return q, 0, err
		}
	}
	if v := m["durationMillis"]; v != nil {
		q.DurationMillis, err = billingInteger(v)
		if err != nil {
			return q, 0, err
		}
	}
	switch p.Type {
	case model.AIModelTypeImage:
		r, e := imageBillingRate(p, q.Size, q.Quality)
		if e != nil {
			return q, 0, e
		}
		count := q.Count
		if p.Image.Unit == "request" {
			count = 1
		}
		n, e := billingRounded(1, [2]int64{int64(r), int64(count)})
		return q, n, e
	case model.AIModelTypeVideo:
		q.Size = billingVideoSize(q.Size)
		r, e := videoBillingRate(p, q.Size, q.Audio, q.RefVideo)
		if e != nil {
			return q, 0, e
		}
		switch p.Video.Unit {
		case "token":
			return q, p.ReserveCredits, nil
		case "request":
			return q, r, nil
		case "second":
			if q.DurationMillis <= 0 {
				return q, 0, errors.New("按秒计价的视频必须提供时长")
			}
			n, e := billingRounded(1000, [2]int64{int64(r), q.DurationMillis})
			return q, n, e
		}
	}
	return q, 0, errors.New("计价类型无效")
}
func validateBillingUsage(u model.BillingUsage) error {
	if !u.Reported && !u.Estimated && !u.Requested {
		return errors.New("缺少可结算用量")
	}
	if u.Requested && (u.Reported || u.Estimated) {
		return errors.New("请求参数计量不能同时标记为供应商报告或 Token 估算")
	}
	if u.Estimated && (u.Reported || u.CachedInputTokens != 0) {
		return errors.New("本地估算不能标记为供应商报告或推测缓存命中")
	}
	if u.InputTokens < 0 || u.OutputTokens < 0 || u.CachedInputTokens < 0 || u.TotalTokens < 0 || u.Images < 0 || u.DurationMillis < 0 || u.CachedInputTokens > u.InputTokens {
		return errors.New("供应商用量计数无效")
	}
	if (u.TotalTokensReported || u.TotalTokens > 0) && (u.InputTokens > u.TotalTokens || u.OutputTokens > u.TotalTokens-u.InputTokens) {
		return errors.New("供应商总 Token 计数不一致")
	}
	return nil
}
func CalculateModelBilling(p model.ModelCost, q model.BillingRequest, u model.BillingUsage) (int, error) {
	if err := ValidateModelCost(p); err != nil {
		return 0, err
	}
	if err := validateBillingUsage(u); err != nil {
		return 0, err
	}
	if u.Estimated && p.Type != model.AIModelTypeText {
		return 0, errors.New("本地 Token 估算仅用于文本模型")
	}
	p = normalizeModelPrice(p)
	if u.Requested && p.UsageSource != "request" {
		return 0, errors.New("账单未配置使用请求参数计量")
	}
	if p.UsageSource == "request" {
		var err error
		u, err = billingRequestedUsage(p, q)
		if err != nil {
			return 0, err
		}
	}
	switch p.Type {
	case model.AIModelTypeText:
		t := p.Text
		return billingRounded(1000000, [2]int64{u.InputTokens - u.CachedInputTokens, t.InputCredits}, [2]int64{u.CachedInputTokens, t.CachedInputCredits}, [2]int64{u.OutputTokens, t.OutputCredits})
	case model.AIModelTypeImage:
		if billingDimension(q.Size) != "auto" && u.Size != "" && billingDimension(q.Size) != billingDimension(u.Size) {
			return 0, errors.New("供应商图片尺寸与报价规格不符")
		}
		if billingDimension(q.Quality) != "auto" && u.Quality != "" && billingDimension(q.Quality) != billingDimension(u.Quality) {
			return 0, errors.New("供应商图片质量与报价规格不符")
		}
		r, e := imageBillingRate(p, q.Size, q.Quality)
		if e != nil {
			return 0, e
		}
		count := u.Images
		if p.Image.Unit == "request" && count > 0 {
			count = 1
		}
		return billingRounded(1, [2]int64{int64(r), int64(count)})
	case model.AIModelTypeAudio:
		return p.Audio.Credits, nil
	case model.AIModelTypeVideo:
		if billingVideoSize(q.Size) != "auto" && u.Size != "" && billingVideoSize(q.Size) != billingVideoSize(u.Size) {
			return 0, errors.New("供应商视频尺寸与报价规格不符")
		}
		if q.Audio != "any" && u.Audio != "" && u.Audio != q.Audio {
			return 0, errors.New("供应商视频音频与报价规格不符")
		}
		r, e := videoBillingRate(p, q.Size, q.Audio, q.RefVideo)
		if e != nil {
			return 0, e
		}
		switch p.Video.Unit {
		case "request":
			return r, nil
		case "second":
			duration := u.DurationMillis
			if duration <= 0 {
				return 0, errors.New("缺少视频实际时长")
			}
			return billingRounded(1000, [2]int64{int64(r), duration})
		case "token":
			n := u.OutputTokens
			if p.Video.TokenField == "total" {
				if !u.TotalTokensReported {
					return 0, errBillingUsageMissing
				}
				n = u.TotalTokens
			} else if !u.OutputTokensReported {
				return 0, errBillingUsageMissing
			}
			return billingRounded(1000000, [2]int64{int64(r), n})
		}
	}
	return 0, errors.New("计价类型无效")
}
