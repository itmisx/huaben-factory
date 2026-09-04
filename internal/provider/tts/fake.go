package tts

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"unicode/utf8"
)

// Fake 生成真实可解码的 WAV。
// 时长按中文 4.5 字/秒估算，写成合法的 PCM WAV——
// 这样下游用 ffprobe 实测时长的那条路径能被真正走到，而不是被绕过。
type Fake struct{}

func NewFake() *Fake { return &Fake{} }

func (f *Fake) ID() string { return "fake" }

func (f *Fake) ListVoices(context.Context) ([]Voice, error) {
	return []Voice{
		{ID: "fake_narrator", Name: "旁白", Desc: "占位音色 · 沉稳"},
		{ID: "fake_female", Name: "女声", Desc: "占位音色 · 明亮"},
	}, nil
}

const sampleRate = 24000

func (f *Fake) Synthesize(ctx context.Context, req Request) (*Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	chars := utf8.RuneCountInString(req.Text)
	dur := float64(chars) / 4.5
	if req.Speed > 0 {
		dur /= req.Speed
	}
	if dur < 0.4 {
		dur = 0.4
	}

	n := int(dur * sampleRate)
	pcm := make([]byte, n*2)
	// 低幅正弦，避免纯静音被某些工具当成空文件
	for i := 0; i < n; i++ {
		v := int16(math.Sin(float64(i)*2*math.Pi*220/sampleRate) * 1200)
		binary.LittleEndian.PutUint16(pcm[i*2:], uint16(v))
	}

	if err := os.MkdirAll(filepath.Dir(req.OutPath), 0o755); err != nil {
		return nil, err
	}
	fh, err := os.Create(req.OutPath)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	if err := writeWAV(fh, pcm, sampleRate); err != nil {
		return nil, err
	}
	return &Result{Path: req.OutPath, DurationS: dur, Engine: "fake"}, nil
}

// writeWAV 写 44 字节标准头 + PCM 数据（单声道 16bit）。
func writeWAV(f *os.File, pcm []byte, rate int) error {
	var hdr [44]byte
	copy(hdr[0:], "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:], uint32(36+len(pcm)))
	copy(hdr[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(hdr[16:], 16) // fmt chunk 大小
	binary.LittleEndian.PutUint16(hdr[20:], 1)  // PCM
	binary.LittleEndian.PutUint16(hdr[22:], 1)  // 单声道
	binary.LittleEndian.PutUint32(hdr[24:], uint32(rate))
	binary.LittleEndian.PutUint32(hdr[28:], uint32(rate*2)) // 字节率
	binary.LittleEndian.PutUint16(hdr[32:], 2)              // 块对齐
	binary.LittleEndian.PutUint16(hdr[34:], 16)             // 位深
	copy(hdr[36:], "data")
	binary.LittleEndian.PutUint32(hdr[40:], uint32(len(pcm)))
	if _, err := f.Write(hdr[:]); err != nil {
		return err
	}
	_, err := f.Write(pcm)
	return err
}
