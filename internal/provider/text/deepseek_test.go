package text

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"huaben-factory/internal/model"
)

// 这批用例是本项目第一次给 Provider 的失败路径做自动化覆盖。
// 此前 internal/provider/text 只有 live 测试（需真实 Key、CI 不跑），
// 401/429/5xx/超时/截断这些分支一条都没被验证过。

// fastBackoff 把退避基数压到 1ms，否则光等退避就要几十秒。
func fastBackoff(t *testing.T) {
	t.Helper()
	old := backoffBase
	backoffBase = time.Millisecond
	t.Cleanup(func() { backoffBase = old })
}

func testInput() Input {
	return Input{Topic: "熊猫为什么有黑白颜色", DurationTargetS: 30,
		Style: model.StyleColor, Lang: model.PromptLangZH}
}

// validBody 造一份能通过校验的响应。
func validBody(t *testing.T, in Input) string {
	t.Helper()
	anchor, neg := StyleAnchor(in.Style, in.Lang), Negative(in.Lang)
	app := "圆滚滚的白色熊猫身体"
	sb := map[string]any{
		"title": "熊猫", "characters": []any{
			map[string]any{"id": "xiaomo", "name": "小墨", "appearance_cn": app, "appearance_en": app},
		},
		"panels": []any{map[string]any{
			"panel_id": "p01", "scene": "竹林",
			"visual_prompt_en": anchor + " 小墨蹲在竹林间，" + app + "。" + neg,
			"lines":            []any{map[string]any{"speaker": "narrator", "text": "竹林的清早。"}},
		}},
	}
	raw, err := json.Marshal(sb)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{
			"message": map[string]any{"content": string(raw)}, "finish_reason": "stop"}},
	})
	return string(out)
}

// srv 起一个假 DeepSeek，h 决定每次请求的响应；返回 provider 与请求计数器。
func srv(t *testing.T, h func(w http.ResponseWriter, r *http.Request, n int)) (*DeepSeek, *int) {
	t.Helper()
	n := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		h(w, r, n)
	}))
	t.Cleanup(s.Close)
	return NewDeepSeek("sk-test", s.URL, "test-model", 5, 8192), &n
}

func TestDeepSeek_429后重试成功(t *testing.T) {
	fastBackoff(t)
	in := testInput()
	d, calls := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		io.WriteString(w, validBody(t, in))
	})
	if _, err := d.GenerateStoryboard(context.Background(), in); err != nil {
		t.Fatalf("限流后应重试成功，实得：%v", err)
	}
	if *calls != 2 {
		t.Errorf("请求 %d 次，期望 2", *calls)
	}
}

func TestDeepSeek_凭据无效只请求一次(t *testing.T) {
	fastBackoff(t)
	d, calls := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	_, err := d.GenerateStoryboard(context.Background(), testInput())
	if model.CodeOf(err) != model.CodeDeepSeekKeyInvalid {
		t.Errorf("错误码 = %s，期望 %s", model.CodeOf(err), model.CodeDeepSeekKeyInvalid)
	}
	// 不可重试的错误必须立刻停：重试只会重复失败
	if *calls != 1 {
		t.Errorf("请求 %d 次，凭据无效必须只请求 1 次", *calls)
	}
}

func TestDeepSeek_服务端5xx会重试且有上限(t *testing.T) {
	fastBackoff(t)
	d, calls := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	_, err := d.GenerateStoryboard(context.Background(), testInput())
	if err == nil {
		t.Fatal("恒 503 应当最终失败")
	}
	// 5xx 此前被压成 CodeInternal（不可重试），一击致命
	if model.CodeOf(err) != model.CodeNetworkUnreachable {
		t.Errorf("错误码 = %s，期望可重试的 %s", model.CodeOf(err), model.CodeNetworkUnreachable)
	}
	if *calls != maxCalls {
		t.Errorf("请求 %d 次，期望用满 %d 次预算", *calls, maxCalls)
	}
}

func TestDeepSeek_超时不再误报为无法连接(t *testing.T) {
	fastBackoff(t)
	// t.Cleanup 后进先出：srv 的 Close 会等未完成的请求，因此解除阻塞的
	// close(block) 必须注册在它之后，否则关服务时死锁。
	block := make(chan struct{})
	d, _ := srv(t, func(w http.ResponseWriter, r *http.Request, n int) { <-block })
	t.Cleanup(func() { close(block) })
	d.Timeout = 50 * time.Millisecond

	_, err := d.GenerateStoryboard(context.Background(), testInput())
	if err == nil {
		t.Fatal("应当超时")
	}
	// 此前 http.Client.Timeout 触发时 ctx.Err() 为 nil，一律报「无法连接」，
	// 把「等太久」误诊成「网络不通」
	if !strings.Contains(err.Error(), "超时") {
		t.Errorf("错误文案未点明超时：%v", err)
	}
}

func TestDeepSeek_请求体带上必要字段(t *testing.T) {
	fastBackoff(t)
	in := testInput()
	var body map[string]any
	d, _ := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &body)
		io.WriteString(w, validBody(t, in))
	})
	if _, err := d.GenerateStoryboard(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if body["response_format"] == nil {
		t.Error("缺少 response_format，模型可能不返回严格 JSON")
	}
}

func TestDeepSeek_取消立即返回(t *testing.T) {
	fastBackoff(t)
	block := make(chan struct{})
	d, _ := srv(t, func(w http.ResponseWriter, r *http.Request, n int) { <-block })
	t.Cleanup(func() { close(block) })

	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(30 * time.Millisecond); cancel() }()
	done := make(chan struct{})
	go func() { d.GenerateStoryboard(ctx, testInput()); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("取消后没有及时返回")
	}
}

func TestDeepSeek_截断要给出可执行的提示(t *testing.T) {
	fastBackoff(t)
	d, calls := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		// 半截 JSON + finish_reason=length，正是超出 max_tokens 时的样子
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{
			"message":       map[string]any{"content": `{"title":"熊猫","panels":[{"panel_id":"p0`},
			"finish_reason": "length"}}})
		w.Write(out)
	})
	_, err := d.GenerateStoryboard(context.Background(), testInput())
	if err == nil {
		t.Fatal("截断应当报错")
	}
	// 此前会掉进 parseAndValidate 报「JSON 解析失败」——与真实原因无关，
	// 还会白烧几轮重试让模型「修正格式」，而它再来一遍照样截断
	if !strings.Contains(err.Error(), "截断") {
		t.Errorf("错误文案没点明截断：%v", err)
	}
	if *calls != 1 {
		t.Errorf("请求 %d 次，截断不该重试", *calls)
	}
}

func TestDeepSeek_请求体带上max_tokens(t *testing.T) {
	fastBackoff(t)
	in := testInput()
	var body map[string]any
	d, _ := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &body)
		io.WriteString(w, validBody(t, in))
	})
	if _, err := d.GenerateStoryboard(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if body["max_tokens"] != float64(8192) {
		t.Errorf("max_tokens = %v，期望 8192", body["max_tokens"])
	}
}

// 提示词由代码拼装是本次改动的核心：它取代了两条极脆的校验
// （否定串必须命中、appearance_en 必须逐字复用）。那两条一旦误判就整份重来，
// 是「编剧特别慢」的主因。现在由代码保证，这条测试就是新的契约。
func TestDeepSeek_提示词由代码拼装(t *testing.T) {
	fastBackoff(t)
	in := testInput()
	app := "圆滚滚的白色熊猫身体"

	// 模型只给「本格独有的画面」和 cast，一个字的样板都不抄
	d, _ := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		sb, _ := json.Marshal(map[string]any{
			"title": "熊猫",
			"characters": []any{map[string]any{
				"id": "xiaomo", "name": "小墨", "appearance_cn": app, "appearance_en": app}},
			"panels": []any{map[string]any{
				"panel_id": "p01", "scene": "竹林",
				"visual_prompt_en": "小墨蹲在水洼边低头看倒影",
				"cast":             []any{"xiaomo"},
				"lines":            []any{map[string]any{"speaker": "narrator", "text": "竹林的清早。"}},
			}},
		})
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{
			"message": map[string]any{"content": string(sb)}, "finish_reason": "stop"}}})
		w.Write(out)
	})

	got, err := d.GenerateStoryboard(context.Background(), in)
	if err != nil {
		t.Fatalf("不该失败：%v", err)
	}
	vp := got.Panels[0].VisualPromptEN
	if !strings.HasPrefix(vp, StyleAnchor(in.Style, in.Lang)) {
		t.Errorf("提示词未以风格锚点开头：%s", vp)
	}
	if !strings.Contains(vp, app) {
		t.Errorf("提示词未逐字含角色形象：%s", vp)
	}
	if !strings.HasSuffix(vp, Negative(in.Lang)) {
		t.Errorf("提示词未以否定串结尾：%s", vp)
	}
	if !strings.Contains(vp, "小墨蹲在水洼边低头看倒影") {
		t.Errorf("模型给的画面描述丢了：%s", vp)
	}
}

// 有台词就必须入画：cast 与 speaker 取并集，把这件事从模型自觉变成代码保证。
func TestDeepSeek_有台词的角色即使不在cast里也算出场(t *testing.T) {
	fastBackoff(t)
	in := testInput()
	app := "圆滚滚的白色熊猫身体"
	d, _ := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		sb, _ := json.Marshal(map[string]any{
			"title": "熊猫",
			"characters": []any{map[string]any{
				"id": "xiaomo", "name": "小墨", "appearance_cn": app, "appearance_en": app}},
			"panels": []any{map[string]any{
				"panel_id": "p01", "scene": "竹林", "visual_prompt_en": "水洼边",
				"cast":  []any{}, // 模型漏了
				"lines": []any{map[string]any{"speaker": "xiaomo", "text": "我为什么只有黑白两色呀？"}},
			}},
		})
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{
			"message": map[string]any{"content": string(sb)}, "finish_reason": "stop"}}})
		w.Write(out)
	})
	got, err := d.GenerateStoryboard(context.Background(), in)
	if err != nil {
		t.Fatalf("不该失败：%v", err)
	}
	if !strings.Contains(got.Panels[0].VisualPromptEN, app) {
		t.Errorf("有台词的角色未被补进提示词：%s", got.Panels[0].VisualPromptEN)
	}
}

// 能本地修的问题不该烧一轮 API：此前一句超字数就让整份分镜重新生成。
func TestDeepSeek_可本地修复的问题不触发重试(t *testing.T) {
	fastBackoff(t)
	in := testInput()
	d, calls := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		sb, _ := json.Marshal(map[string]any{
			"title":      "熊猫",
			"characters": []any{map[string]any{"id": "xiaomo", "name": "小墨", "appearance_en": "白熊猫"}},
			"panels": []any{map[string]any{
				"panel_id": "", // 缺 id → 按序号重编
				"scene":    "竹林", "visual_prompt_en": "水洼边",
				"lines": []any{
					// 超字数 → 保留，不阻断
					map[string]any{"speaker": "narrator", "text": strings.Repeat("很长的一句", 20)},
					// speaker 不存在 → 降级为旁白，而不是被静默吞掉
					map[string]any{"speaker": "nobody", "text": "这句以前会被丢掉"},
				},
			}},
		})
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{
			"message": map[string]any{"content": string(sb)}, "finish_reason": "stop"}}})
		w.Write(out)
	})
	got, err := d.GenerateStoryboard(context.Background(), in)
	if err != nil {
		t.Fatalf("这些问题都能本地修，不该失败：%v", err)
	}
	if *calls != 1 {
		t.Errorf("请求 %d 次，可本地修复的问题不该重试", *calls)
	}
	if got.Panels[0].PanelID != "p01" {
		t.Errorf("panel_id 未重编：%s", got.Panels[0].PanelID)
	}
	if len(got.Panels[0].Lines) != 2 {
		t.Errorf("台词数 = %d，期望 2（speaker 非法的那句应降级为旁白而非丢弃）", len(got.Panels[0].Lines))
	}
	if got.Panels[0].Lines[1].Speaker != model.SpeakerNarrator {
		t.Errorf("非法 speaker 未降级：%s", got.Panels[0].Lines[1].Speaker)
	}
}
