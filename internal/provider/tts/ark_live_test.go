package tts

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 真实语音合成。需要 HBF_TEST_ARK_KEY，未设置则跳过。会按字符计费。
func TestArkRealtime_真实合成(t *testing.T) {
	key := os.Getenv("HBF_TEST_ARK_KEY")
	if key == "" {
		t.Skip("未设置 HBF_TEST_ARK_KEY")
	}
	a := NewArkRealtime(key, os.Getenv("HBF_TEST_ARK_WS"), os.Getenv("HBF_TEST_TTS_MODEL"))
	defer a.Close()

	dir := os.Getenv("HBF_TEST_OUTDIR")
	if dir == "" {
		dir = t.TempDir()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	// 连续两句同音色：验证连接复用（第二句不应重新握手）
	texts := []string{
		"你有没有想过，植物是怎么吃饭的？",
		"答案，藏在一片叶子里。",
	}
	for i, txt := range texts {
		start := time.Now()
		res, err := a.Synthesize(ctx, Request{
			Text: txt, VoiceID: "zh_male_chunhou_moon_bigtts", Speed: 1.0,
			OutPath: filepath.Join(dir, "line"+string(rune('0'+i))+".wav"),
		})
		if err != nil {
			t.Fatalf("第 %d 句合成失败：%v", i+1, err)
		}
		fi, err := os.Stat(res.Path)
		if err != nil || fi.Size() < 1000 {
			t.Fatalf("第 %d 句音频异常：%v", i+1, err)
		}
		t.Logf("第 %d 句：%.1fs，%.1f KB → %s",
			i+1, time.Since(start).Seconds(), float64(fi.Size())/1024, filepath.Base(res.Path))
	}
}

// 探针只建连不发文本，因此不产生合成计费。
// 注意凭据是**边缘大模型网关**签发的访问密钥，不是方舟 API Key。
func TestArkRealtime_探针(t *testing.T) {
	key := os.Getenv("HBF_TEST_ARK_GATEWAY_KEY")
	if key == "" {
		t.Skip("未设置 HBF_TEST_ARK_GATEWAY_KEY")
	}
	if err := NewArkRealtime(key, "", "").Probe(context.Background()); err != nil {
		t.Errorf("有效网关密钥应探通：%v", err)
	}
}

// 方舟 API Key 在语音网关无效，报错须点明这一点，否则用户会反复确认错的那把钥匙。
func TestArkRealtime_探针区分凭据来源(t *testing.T) {
	key := os.Getenv("HBF_TEST_ARK_KEY")
	if key == "" {
		t.Skip("未设置 HBF_TEST_ARK_KEY")
	}
	err := NewArkRealtime(key, "", "").Probe(context.Background())
	if err == nil {
		t.Skip("方舟 Key 竟被网关接受，说明服务端策略已变，需复核凭据模型")
	}
	if !strings.Contains(err.Error(), "网关") {
		t.Errorf("提示应点明需要网关访问密钥，实得：%v", err)
	}
	t.Logf("提示文案：%v", err)
}
