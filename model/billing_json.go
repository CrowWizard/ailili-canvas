package model

import (
	"encoding/json"
	"errors"
)

func (price *TextModelPrice) UnmarshalJSON(data []byte) error {
	var fields struct {
		Input  *int64 `json:"inputCredits"`
		Output *int64 `json:"outputCredits"`
		Cached *int64 `json:"cachedInputCredits"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields.Input == nil || fields.Output == nil || fields.Cached == nil {
		return errors.New("文本模型必须明确填写输入、输出和缓存 Token 单价；免费请填 0")
	}
	*price = TextModelPrice{InputCredits: *fields.Input, OutputCredits: *fields.Output, CachedInputCredits: *fields.Cached}
	return nil
}

func (price *RequestModelPrice) UnmarshalJSON(data []byte) error {
	var fields struct {
		Credits *int `json:"credits"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields.Credits == nil {
		return errors.New("按次计价必须明确填写单价；免费请填 0")
	}
	price.Credits = *fields.Credits
	return nil
}

func (price *ImagePriceRule) UnmarshalJSON(data []byte) error {
	var fields struct {
		Size    string `json:"size"`
		Quality string `json:"quality"`
		Credits *int   `json:"credits"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields.Credits == nil {
		return errors.New("图片档位必须明确填写计量单价；免费请填 0")
	}
	*price = ImagePriceRule{Size: fields.Size, Quality: fields.Quality, Credits: *fields.Credits}
	return nil
}

func (price *VideoPriceRule) UnmarshalJSON(data []byte) error {
	var fields struct {
		Size     string `json:"size"`
		Audio    string `json:"audio"`
		RefVideo string `json:"refVideo"`
		Credits  *int   `json:"credits"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields.Credits == nil {
		return errors.New("视频档位必须明确填写计量单价；免费请填 0")
	}
	*price = VideoPriceRule{Size: fields.Size, Audio: fields.Audio, RefVideo: fields.RefVideo, Credits: *fields.Credits}
	return nil
}
