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
			map[string]any{"id": "xiaomo", "name": "小墨", "appearance": app},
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
	return NewDeepSeek("sk-test", s.URL, "test-model", 5, 0), &n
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

// truncatedBody 造一份「思考没结束就被截断」的响应：正文为空、带 usage。
// 这正是本项目踩过的形态——上限是「思考 + 正文」共用的，思考吃光了预算，
// 正文一个字都没出来，所谓「续写」根本没有前缀可续。
func truncatedBody(t *testing.T, content string) string {
	t.Helper()
	out, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{
			"message": map[string]any{"content": content}, "finish_reason": "length"}},
		"usage": map[string]any{
			"prompt_tokens": 900, "completion_tokens": 8192,
			"completion_tokens_details": map[string]any{"reasoning_tokens": 8100}},
	})
	return string(out)
}

// 不限上限仍截断：说明不是 max_tokens 的问题，不该再劝用户去调高上限。
func TestDeepSeek_不限上限仍截断时只报一次(t *testing.T) {
	fastBackoff(t)
	d, calls := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		io.WriteString(w, truncatedBody(t, ""))
	})
	// srv 默认已是不限上限（与生产默认一致）
	_, err := d.GenerateStoryboard(context.Background(), testInput())
	if err == nil {
		t.Fatal("截断应当报错")
	}
	if !strings.Contains(err.Error(), "截断") {
		t.Errorf("错误文案没点明截断：%v", err)
	}
	if strings.Contains(err.Error(), "调高") {
		t.Errorf("已经不限上限了，不该再叫用户调高：%v", err)
	}
	if *calls != 1 {
		t.Errorf("请求 %d 次，不限上限时截断不该重试", *calls)
	}
	// usage 必须带出来，否则下次又要靠猜才知道是思考吃掉了预算
	ae, ok := err.(*model.AppError)
	if !ok || ae.Detail["usage"] == nil {
		t.Errorf("错误细节里没有 usage：%+v", err)
	} else if u := ae.Detail["usage"].(string); !strings.Contains(u, "8100") {
		t.Errorf("usage 未含思考 token 数：%s", u)
	}
}

// 用户自己填了个小上限时，撤掉它重试一次即可自愈。
func TestDeepSeek_截断后撤掉上限重试成功(t *testing.T) {
	fastBackoff(t)
	in := testInput()
	var sawMaxTokens []any
	d, calls := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		var body map[string]any
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &body)
		sawMaxTokens = append(sawMaxTokens, body["max_tokens"])
		if n == 1 {
			io.WriteString(w, truncatedBody(t, ""))
			return
		}
		io.WriteString(w, validBody(t, in))
	})
	d.MaxTokens = 4096

	if _, err := d.GenerateStoryboard(context.Background(), in); err != nil {
		t.Fatalf("撤掉上限后应当成功：%v", err)
	}
	if *calls != 2 {
		t.Fatalf("请求 %d 次，期望 2（截断一次 + 撤上限重试一次）", *calls)
	}
	if sawMaxTokens[0] != float64(4096) {
		t.Errorf("首次请求的 max_tokens = %v，期望 4096", sawMaxTokens[0])
	}
	// 第二次必须整个不带该字段（omitempty），而不是带一个更大的值
	if sawMaxTokens[1] != nil {
		t.Errorf("重试请求仍带 max_tokens = %v，期望不发送", sawMaxTokens[1])
	}
}

// 撤过一次就不再撤，避免在截断上无限打转。
func TestDeepSeek_撤上限后仍截断不再重试(t *testing.T) {
	fastBackoff(t)
	d, calls := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		io.WriteString(w, truncatedBody(t, ""))
	})
	d.MaxTokens = 4096
	if _, err := d.GenerateStoryboard(context.Background(), testInput()); err == nil {
		t.Fatal("应当报错")
	}
	if *calls != 2 {
		t.Errorf("请求 %d 次，期望 2（原上限一次 + 撤上限一次）", *calls)
	}
}

func TestDeepSeek_请求体带上max_tokens(t *testing.T) {
	fastBackoff(t)
	in := testInput()
	// 生产默认是 0（不发送），这里显式设一个值来验证「填了就要发出去」
	var body map[string]any
	d, _ := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &body)
		io.WriteString(w, validBody(t, in))
	})
	d.MaxTokens = 4096
	if _, err := d.GenerateStoryboard(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if body["max_tokens"] != float64(4096) {
		t.Errorf("max_tokens = %v，期望 4096", body["max_tokens"])
	}
}

// 提示词由代码拼装是本次改动的核心：它取代了两条极脆的校验
// （否定串必须命中、appearance 必须逐字复用）。那两条一旦误判就整份重来，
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
				"id": "xiaomo", "name": "小墨", "appearance": app}},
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
				"id": "xiaomo", "name": "小墨", "appearance": app}},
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
			"characters": []any{map[string]any{"id": "xiaomo", "name": "小墨", "appearance": "白熊猫"}},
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

// 默认配置下必须完全不发送 max_tokens。
//
// 这个上限是「思考 + 正文」共用的，而思考消耗不可预测——任何固定值都是在赌，
// 曾经的 8192 就是这么把一个 384K 输出上限的模型掐到 2% 的。
// 这条守住「默认不限制」，防止日后又有人来加一个「合理的默认值」。
func TestDeepSeek_默认不发送max_tokens(t *testing.T) {
	fastBackoff(t)
	in := testInput()
	var body map[string]any
	d, _ := srv(t, func(w http.ResponseWriter, r *http.Request, n int) {
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &body)
		io.WriteString(w, validBody(t, in))
	})
	// srv 用的就是生产默认（0）
	if d.MaxTokens != 0 {
		t.Fatalf("测试前提不成立：MaxTokens = %d，期望 0", d.MaxTokens)
	}
	if _, err := d.GenerateStoryboard(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["max_tokens"]; ok {
		t.Errorf("请求体里出现了 max_tokens = %v，默认应当整个不发送", body["max_tokens"])
	}
}

// 「HTTP 200 但正文不是 JSON」必须把正文带进错误里。
//
// 原先只报一句「响应解析失败」，而唯一能定位原因的东西就是那段正文——
// 是被代理拦了、还是服务端返回了别的东西，光看那句话分不出来，
// 用户报上来也没法查。
func TestDeepSeek_返回非JSON时要带上正文(t *testing.T) {
	fastBackoff(t)
	const page = `<html><head><title>403 Forbidden</title></head><body>blocked by proxy</body></html>`
	d, calls := srv(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(page))
	})

	_, err := d.GenerateStoryboard(context.Background(),
		Input{Topic: "光合作用", DurationTargetS: 60})
	if err == nil {
		t.Fatal("期望报错")
	}
	ae, ok := err.(*model.AppError)
	if !ok {
		t.Fatalf("期望 *AppError，实得 %T：%v", err, err)
	}
	// 返回网页几乎都是中间有东西拦了，文案要把这条线索直接给出来
	if !strings.Contains(ae.Message, "网页") {
		t.Errorf("文案应点明返回的是网页：%s", ae.Message)
	}
	body, _ := ae.Detail["body"].(string)
	if !strings.Contains(body, "403 Forbidden") {
		t.Errorf("Detail 里应带上正文，实得 %q", body)
	}
	if ct, _ := ae.Detail["content_type"].(string); !strings.Contains(ct, "text/html") {
		t.Errorf("Detail 里应带上 Content-Type，实得 %q", ct)
	}
	// 这类错误不该重试：拦截是持续状态，重试只是把失败推迟几十秒
	if *calls != 1 {
		t.Errorf("不该重试，实际调用 %d 次", *calls)
	}
}

// 模型返回的正文不是 JSON 时，错误里要带上它实际输出了什么。
// 只说「解析失败」的话，分不清是模型加了解释性文字还是输出被拦腰截断。
func TestDeepSeek_模型输出非JSON时要带上实际输出(t *testing.T) {
	fastBackoff(t)
	d, _ := srv(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"好的，我来为你编写分镜脚本。"},` +
			`"finish_reason":"stop"}]}`))
	})

	_, err := d.GenerateStoryboard(context.Background(),
		Input{Topic: "光合作用", DurationTargetS: 60})
	if err == nil {
		t.Fatal("期望报错")
	}
	// 断言 Detail["cause"] 而不是 Error()：界面读的正是前者
	// （store.ts 的 errText 会把它拼成「概括（原因）」），
	// AppError.Error() 只给出「码 + 概括」。
	ae, ok := err.(*model.AppError)
	if !ok {
		t.Fatalf("期望 *AppError，实得 %T：%v", err, err)
	}
	cause, _ := ae.Detail["cause"].(string)
	if !strings.Contains(cause, "实际输出开头") {
		t.Errorf("cause 里应带上模型实际输出，实得 %q", cause)
	}
	if !strings.Contains(cause, "我来为你编写分镜脚本") {
		t.Errorf("cause 里应能看到模型到底吐了什么，实得 %q", cause)
	}
}

// 总预算必须容得下不止一次尝试。
//
// 预算是 3×单次超时，再被 maxStoryboardBudget 封顶。两者一旦相等，第一次请求
// 耗满时间就把预算用光——限流退避、5xx 重试、校验修正统统跑不成，全被外层
// context 当场掐断，报出来的还是「编剧超时」，看不出重试根本没发生。
//
// 这条不是理论担忧：把单次超时从 180 秒调到 600 秒时，旧的 10 分钟上限
// 正好等于一次请求的超时。
func TestDeepSeek_总预算要容得下重试(t *testing.T) {
	def := NewDeepSeek("sk-test", "https://x", "m", 0, 0) // 0 表示取默认超时
	budget := 3 * def.Timeout
	if budget > maxStoryboardBudget {
		budget = maxStoryboardBudget
	}
	if budget <= def.Timeout {
		t.Fatalf("总预算 %s 不大于单次超时 %s，一次都重试不了", budget, def.Timeout)
	}
	if n := budget / def.Timeout; n < 2 {
		t.Errorf("总预算只够 %d 次跑满的尝试，至少要能跑两次", n)
	}
}

// 设置页允许的最大值必须够得着默认值，否则默认配置在界面上是非法的。
func TestDeepSeek_默认超时在设置页可调范围内(t *testing.T) {
	def := NewDeepSeek("sk-test", "https://x", "m", 0, 0)
	// 与 config.Fields() 里 KeyDeepSeekTimeoutS 的 Min/Max 保持一致
	const uiMin, uiMax = 30, 1200
	s := int(def.Timeout / time.Second)
	if s < uiMin || s > uiMax {
		t.Errorf("默认超时 %d 秒不在设置页的 [%d, %d] 内", s, uiMin, uiMax)
	}
}
