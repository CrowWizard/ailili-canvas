package model

// VideoCapability 描述模型已验证的视频请求边界，与价格规格独立。
type VideoCapability struct {
	Version      int                        `json:"version"`
	Template     string                     `json:"template"`
	Output       VideoOutputLimits          `json:"output"`
	Inputs       map[string]VideoInputLimit `json:"inputs"`
	Combinations VideoCombinationLimits     `json:"combinations"`
}

type VideoOutputLimits struct {
	Resolutions       []string  `json:"resolutions"`
	Ratios            []string  `json:"ratios"`
	MinSeconds        float64   `json:"minSeconds"`
	MaxSeconds        float64   `json:"maxSeconds"`
	SecondsOptions    []float64 `json:"secondsOptions,omitempty"`
	OmitResolution    bool      `json:"omitResolution,omitempty"`
	OmitRatio         bool      `json:"omitRatio,omitempty"`
	SmartDuration     bool      `json:"smartDuration"`
	GenerateAudio     bool      `json:"generateAudio"`
	RequireSeconds    bool      `json:"requireSeconds"`
	RequireResolution bool      `json:"requireResolution"`
	RequireRatio      bool      `json:"requireRatio"`
}

type VideoInputLimit struct {
	MaxCount        int      `json:"maxCount"`
	MaxBytes        int64    `json:"maxBytes"`
	Formats         []string `json:"formats"`
	MinSeconds      float64  `json:"minSeconds"`
	MaxSeconds      float64  `json:"maxSeconds"`
	MaxTotalSeconds float64  `json:"maxTotalSeconds"`
	MinEdge         int      `json:"minEdge"`
	MaxEdge         int      `json:"maxEdge"`
	MinPixels       int64    `json:"minPixels"`
	MaxPixels       int64    `json:"maxPixels"`
	MinRatio        float64  `json:"minRatio"`
	MaxRatio        float64  `json:"maxRatio"`
	MinFPS          float64  `json:"minFps"`
	MaxFPS          float64  `json:"maxFps"`
}

type VideoCombinationLimits struct {
	FramesExclusiveWithReferences bool    `json:"framesExclusiveWithReferences"`
	LastFrameRequiresFirst        bool    `json:"lastFrameRequiresFirst"`
	AllowAudioOnlyReference       bool    `json:"allowAudioOnlyReference"`
	MaxReferenceCount             int     `json:"maxReferenceCount"`
	MaxInputVideoAndOutputSeconds float64 `json:"maxInputVideoAndOutputSeconds"`
}
