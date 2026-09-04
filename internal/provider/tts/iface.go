// Package tts 是语音合成 Provider（M4）。
package tts

import "context"

type Request struct {
	Text    string
	VoiceID string
	Speed   float64
	OutPath string
}

// Result 的 DurationS 由调用方用 ffprobe 实测覆盖，Provider 给的只是参考值。
type Result struct {
	Path      string
	DurationS float64
	Engine    string
}

type Voice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Desc string `json:"desc"`
}

type Provider interface {
	ID() string
	ListVoices(ctx context.Context) ([]Voice, error)
	Synthesize(ctx context.Context, req Request) (*Result, error)
}
