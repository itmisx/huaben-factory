package tts

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// 真实合成。需要 HBF_TEST_OPENSPEECH_KEY，未设置则跳过。会产生按字计费。
func TestOpenSpeech_真实合成(t *testing.T) {
	key := os.Getenv("HBF_TEST_OPENSPEECH_KEY")
	if key == "" {
		t.Skip("未设置 HBF_TEST_OPENSPEECH_KEY")
	}
	p := NewOpenSpeech(key, "", os.Getenv("HBF_TEST_OPENSPEECH_RESOURCE"))
	out := filepath.Join(t.TempDir(), "line.wav") // 扩展名会按实际格式改写

	res, err := p.Synthesize(context.Background(), Request{
		Text: "光合作用是植物把光变成能量的过程。", Speed: 1.0, OutPath: out,
	})
	if err != nil {
		t.Fatalf("合成失败：%v", err)
	}
	fi, err := os.Stat(res.Path)
	if err != nil {
		t.Fatalf("产物不存在：%v", err)
	}
	if fi.Size() < 2048 {
		t.Errorf("音频过小（%d 字节），疑似没有真正合成", fi.Size())
	}
	t.Logf("产物 %s（%.1f KB）", res.Path, float64(fi.Size())/1024)
}

// 探针必须不计费，且能把「凭据无效」与「参数被拒」分开。
func TestOpenSpeech_探针(t *testing.T) {
	key := os.Getenv("HBF_TEST_OPENSPEECH_KEY")
	if key == "" {
		t.Skip("未设置 HBF_TEST_OPENSPEECH_KEY")
	}
	ctx := context.Background()
	if err := NewOpenSpeech(key, "", "").Probe(ctx); err != nil {
		t.Errorf("有效凭据应探通：%v", err)
	}
	if err := NewOpenSpeech("obviously-wrong-key", "", "").Probe(ctx); err == nil {
		t.Error("无效凭据应探测失败")
	}
}
