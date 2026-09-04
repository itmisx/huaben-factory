package ffbin

import (
	"context"
	"runtime"
	"strings"
	"testing"
)

// 本机装了 ffmpeg 才跑；CI 上没有则跳过。
func TestDetect_本机真实二进制(t *testing.T) {
	info := Detect(context.Background(), "")
	if !info.Found {
		t.Skip("本机未安装 ffmpeg，跳过")
	}
	if info.FfmpegPath == "" || info.FfprobePath == "" {
		t.Fatalf("Found 为真但路径为空：%+v", info)
	}
	// Version 是版本号本身（如 "8.1.1"），不是 -version 的整行输出——
	// 侧栏只有一行的位置，整行会折成四行
	if info.Version == "" {
		t.Error("未取到版本号")
	} else if strings.Contains(strings.ToLower(info.Version), "copyright") {
		t.Errorf("版本串未截断，仍是整行输出：%q", info.Version)
	}
	if len(info.Encoders) == 0 {
		t.Error("未解析出任何编码器")
	}
	if enc := info.PickVideoEncoder(); enc == "" {
		t.Error("未能挑出可用的视频编码器")
	} else {
		t.Logf("source=%s encoder=%s encoders=%d", info.Source, enc, len(info.Encoders))
	}
}

func TestParseEncoders(t *testing.T) {
	// 取自 ffmpeg -encoders 的真实片段
	out := ` Encoders:
 V..... = Video
 ------
 V....D libx264              libx264 H.264 / AVC
 V....D h264_videotoolbox    VideoToolbox H.264 Encoder
 A....D aac                  AAC (Advanced Audio Coding)
`
	got := parseEncoders(out)
	want := map[string]bool{"libx264": true, "h264_videotoolbox": true, "aac": true}
	for _, g := range got {
		delete(want, g)
	}
	if len(want) > 0 {
		t.Errorf("漏掉了编码器 %v，实际解析出 %v", want, got)
	}
}

func TestPickVideoEncoder_按优先级降级(t *testing.T) {
	cases := []struct {
		have []string
		want string
	}{
		{[]string{"libx264", "mpeg4"}, "libx264"},
		{[]string{"h264_videotoolbox", "mpeg4"}, "h264_videotoolbox"}, // 无 libx264 时用硬编
		{[]string{"mpeg4"}, "mpeg4"},                                  // 最后兜底
		{[]string{"vp9"}, ""},                                         // 一个都没有
	}
	for _, c := range cases {
		if got := (Info{Encoders: c.have}).PickVideoEncoder(); got != c.want {
			t.Errorf("have=%v PickVideoEncoder=%q，期望 %q", c.have, got, c.want)
		}
	}
}

func TestWellKnownDirs_覆盖GUI进程找不到的位置(t *testing.T) {
	dirs := wellKnownDirs()
	if len(dirs) == 0 {
		t.Fatal("常见目录列表不应为空")
	}
	if runtime.GOOS == "darwin" {
		// macOS GUI 进程不继承 shell PATH，Homebrew 路径必须显式覆盖
		found := false
		for _, d := range dirs {
			if d == "/opt/homebrew/bin" {
				found = true
			}
		}
		if !found {
			t.Error("macOS 必须覆盖 /opt/homebrew/bin，否则 Finder 启动时找不到 brew 装的 ffmpeg")
		}
	}
}

func TestParseVersion_只取版本号(t *testing.T) {
	cases := []struct{ in, want string }{
		{"ffmpeg version 8.1.1 Copyright (c) 2000-2026 the FFmpeg developers\nbuilt with…", "8.1.1"},
		{"ffmpeg version n7.1-Ubuntu Copyright (c) 2000-2024", "n7.1-Ubuntu"},
		{"ffmpeg version 7.1.1_1 Copyright (c)", "7.1.1_1"},
		// 认不出格式时宁可原样返回首行，也不返回空——空会让侧栏看起来像没装
		{"something unexpected", "something unexpected"},
	}
	for _, c := range cases {
		if got := parseVersion(c.in); got != c.want {
			t.Errorf("parseVersion(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}
