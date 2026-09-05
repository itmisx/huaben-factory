package text

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"huaben-factory/internal/model"
)

// DeepSeek 走 OpenAI 兼容的 /chat/completions，用 response_format=json_object
// 约束模型输出结构化故事板。
type DeepSeek struct {
	APIKey    string
	BaseURL   string
	Model     string
	Timeout   time.Duration
	MaxTokens int
	client    *http.Client
}

func NewDeepSeek(apiKey, baseURL, mdl string, timeoutS, maxTokens int) *DeepSeek {
	if timeoutS <= 0 {
		timeoutS = 180
	}
	return &DeepSeek{
		APIKey: apiKey, BaseURL: strings.TrimRight(baseURL, "/"), Model: mdl,
		MaxTokens: maxTokens,
		Timeout:   time.Duration(timeoutS) * time.Second,
		// 不设 http.Client.Timeout：它是「每请求」的，加上重试后总时长会成倍放大，
		// 而且触发时 ctx.Err() 为 nil，会被误判成「无法连接」。
		// 改由每次尝试自己套 context 超时，超时天然带 ctx.Err()，分类更干净。
		client: &http.Client{},
	}
}

func (d *DeepSeek) ID() string { return "deepseek" }

const (
	// maxCalls 是一次编剧允许的总调用次数，传输重试与校验修正共用这一个预算。
	maxCalls = 6
	// maxFixRounds 是把错误清单拼回对话让模型自我修正的轮数（PRD FR-2.7）。
	maxFixRounds = 2
	// maxStoryboardBudget 是总时长硬上限，防止「重试 × 单次超时」把等待拖到十几分钟。
	maxStoryboardBudget = 10 * time.Minute
)

// backoffBase 做成变量而非常量，同包测试可直接调小；不做成配置项——
// 单人桌面工具不值得为退避基数暴露一个用户看不懂的旋钮。
var backoffBase = time.Second

func backoff(attempt int) time.Duration {
	d := backoffBase << attempt
	if max := 30 * time.Second; d > max {
		d = max
	}
	return d
}

// buildSystemPrompt 按风格档拼系统提示词。
//
// 锚点必须随风格变化：先前只有一份写死 "no color" 的锚点，而它被要求逐格
// 一字不改地复用——于是选了淡彩档也照样出黑白，用户提示词里那句「可加少量
// 淡彩点缀」被锚点直接压过去了。
func buildSystemPrompt(style, lang string) string {
	// 字段名里的 _en 是历史包袱：持久化格式沿用旧项目（决策 D5），
	// 内容语言由 lang 决定，已不必然是英文。提示词里必须把这件事讲清楚，
	// 否则模型会被字段名带着走，仍旧输出英文。
	langRule := "visual_prompt_en 与 appearance_en 一律用**中文**书写（字段名带 _en 是历史遗留，不代表语言）"
	if lang == model.PromptLangEN {
		langRule = "visual_prompt_en 与 appearance_en 一律用**英文**书写"
	}
	return `你是白板手绘漫画的分镜编剧。输出严格符合给定 JSON schema 的 storyboard。

规则：
1. 中文叙事，总字数按目标时长：约 4–5 字/秒（含句间停顿）。
2. ` + langRule + `
3. 每格 visual_prompt_en 必须以下面的风格锚点开头，一字不改：
   ` + StyleAnchor(style, lang) + `
4. 画面内禁止出现文字：每格 visual_prompt_en 末尾必须附加 "` + Negative(lang) + `"。
   白板漫画的文字全部由字幕层呈现。
5. 角色由你根据命题自行设定并写入 characters[]，每个角色给出 appearance_cn 与 appearance_en，
   并给出择音线索：gender（男/女）、age（儿童/少年/青年/中年/老年）、
   persona（气质关键词，2–4 个词，如"活泼 好奇 稚嫩"）。拟人化的物件也要给，
   按它在片中的性格定，不要留空——留空则只能退回默认音色，一片里的角色会同声。
   凡出场角色，其 appearance_en 必须在该格 visual_prompt_en 中逐字复用，不得改写——
   这是保证跨格形象一致的唯一手段。
6. 每格 lines ≤ 3 句，单句 ≤ 40 字；数字用中文读法（"2025年"→"二零二五年"）。
7. 总格数 = ceil(目标时长 / 6)，每格 5–7 秒。
8. 最后一句落在总结或金句上。

只输出 JSON，不要任何解释文字。JSON 结构：
{
  "title": "标题",
  "characters": [{"id":"英文小写id","name":"中文名","appearance_cn":"中文形象描述","appearance_en":"形象锚点",
                  "gender":"男|女","age":"儿童|少年|青年|中年|老年","persona":"气质关键词"}],
  "panels": [{
    "panel_id": "p01",
    "scene": "场景名",
    "scene_desc_cn": "中文画面描述",
    "visual_prompt_en": "英文绘图提示词",
    "lines": [{"speaker":"narrator 或角色id","text":"台词"}]
  }]
}`
}

type chatReq struct {
	Model          string         `json:"model"`
	Messages       []chatMsg      `json:"messages"`
	ResponseFormat map[string]any `json:"response_format"`
	Temperature    float64        `json:"temperature"`
	// MaxTokens 为 0 时不发送：各家 OpenAI 兼容端点的上限不同，
	// 写死一个值会在换模型时被 400 拒。
	MaxTokens int `json:"max_tokens,omitempty"`
}

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResp struct {
	Choices []struct {
		Message chatMsg `json:"message"`
		// FinishReason == "length" 表示输出被 max_tokens 截断。
		// 不识别它的话，残缺 JSON 会掉进 parseAndValidate 报「解析失败」，
		// 白烧一轮重试，还报了个与真实原因无关的错。
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

func (d *DeepSeek) GenerateStoryboard(ctx context.Context, in Input) (*model.Storyboard, error) {
	if d.APIKey == "" {
		return nil, model.Errf(model.CodeDeepSeekKeyInvalid, "未配置 DeepSeek API Key")
	}
	user := buildUserPrompt(in)

	// 总预算。加了传输层重试就必须同时封顶，否则最坏是 maxCalls × 单次超时，
	// 期间界面没有任何反馈——那比失败更难受。
	budget := 3 * d.Timeout
	if budget > maxStoryboardBudget {
		budget = maxStoryboardBudget
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	msgs := []chatMsg{
		{Role: "system", Content: buildSystemPrompt(in.Style, in.Lang)},
		{Role: "user", Content: user},
	}

	// 两种重试共用一个调用预算，避免「传输 4 次 × 校验 3 轮 = 12 次」的乘法爆炸。
	// 传输重试不消耗校验轮次：网络抖动不是模型的错，不该占用它修正格式的机会。
	var lastErr error
	fixes := 0
	for call := 0; call < maxCalls; call++ {
		raw, err := d.chat(ctx, msgs)
		if err != nil {
			lastErr = err
			ae, ok := err.(*model.AppError)
			if !ok || !ae.Retryable() || ctx.Err() != nil {
				return nil, err // 凭据无效、内容被拒、总预算耗尽：重试只会重复失败
			}
			if in.OnRetry != nil {
				in.OnRetry(call+1, err.Error())
			}
			select {
			case <-time.After(backoff(call)):
			case <-ctx.Done():
				return nil, model.Wrap(lastErr, model.CodeNetworkUnreachable, "编剧超时")
			}
			continue
		}

		sb, verr := parseAndValidate(raw, in)
		if verr == nil {
			return sb, nil
		}
		lastErr = verr
		if fixes >= maxFixRounds {
			break
		}
		fixes++
		msgs = append(msgs,
			chatMsg{Role: "assistant", Content: raw},
			chatMsg{Role: "user", Content: "上次输出不符合要求，请修正后重新输出完整 JSON：\n" + verr.Error()})
	}
	if ae, ok := lastErr.(*model.AppError); ok {
		return nil, ae
	}
	return nil, model.Wrap(lastErr, model.CodeSchemaInvalid,
		"编剧输出经 %d 次修正仍不合规", maxFixRounds)
}

func buildUserPrompt(in Input) string {
	var b strings.Builder
	dur := in.DurationTargetS
	if dur <= 0 {
		dur = 60
	}
	fmt.Fprintf(&b, "目标时长：%d 秒（约 %d 格）\n", dur, (dur+5)/6)
	if in.AspectRatio != "" {
		fmt.Fprintf(&b, "画幅：%s\n", in.AspectRatio)
	}
	// 与锚点同义复述一遍：锚点是给绘图模型看的英文，这里是给编剧模型看的中文，
	// 两处措辞必须一致，否则编剧会按中文那句去写、锚点又把它压回去
	if in.Style == model.StyleColor {
		b.WriteString("画风：黑白线稿 + 少量平涂淡彩（只给关键物体上色，不要渐变与阴影）\n")
	} else {
		b.WriteString("画风：纯黑白线稿\n")
	}
	if in.Script != "" {
		b.WriteString("\n以下是已有脚本，只做分镜化，不要改写原文语义：\n" + in.Script)
	} else {
		b.WriteString("\n命题：" + in.Topic)
	}
	return b.String()
}

func (d *DeepSeek) chat(ctx context.Context, msgs []chatMsg) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, d.Timeout)
	defer cancel()

	body, _ := json.Marshal(chatReq{
		Model: d.Model, Messages: msgs,
		ResponseFormat: map[string]any{"type": "json_object"},
		Temperature:    0.7,
		MaxTokens:      d.MaxTokens,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		d.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+d.APIKey)

	resp, err := d.client.Do(req)
	if err != nil {
		// 超时与断网要分开说。此前二者都报「无法连接 DeepSeek」，
		// 把「等了 180 秒没等到」误诊成「网络不通」，排查方向直接跑偏。
		var ne net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
			return "", model.Wrap(err, model.CodeNetworkUnreachable,
				"DeepSeek 响应超时（超过 %s）", d.Timeout)
		}
		if errors.Is(err, context.Canceled) {
			return "", ctx.Err()
		}
		return "", model.Wrap(err, model.CodeNetworkUnreachable, "无法连接 DeepSeek")
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)

	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return "", model.Errf(model.CodeDeepSeekKeyInvalid, "DeepSeek 凭据无效或已过期")
	case resp.StatusCode == http.StatusTooManyRequests:
		return "", model.Errf(model.CodeRateLimit, "DeepSeek 触发限流")
	case resp.StatusCode >= 500:
		// 服务端错误值得重试。此前压成 CodeInternal（Retryable 为 false），
		// 于是 DeepSeek 高峰期的 503 会让整步一击毙命。
		return "", model.Errf(model.CodeNetworkUnreachable, "DeepSeek 服务端错误 %d：%s",
			resp.StatusCode, truncate(string(data), 200))
	case resp.StatusCode >= 400:
		return "", model.Errf(model.CodeInternal, "DeepSeek 返回 %d：%s",
			resp.StatusCode, truncate(string(data), 200))
	}

	var cr chatResp
	if err := json.Unmarshal(data, &cr); err != nil {
		return "", model.Wrap(err, model.CodeInternal, "DeepSeek 响应解析失败")
	}
	if cr.Error != nil {
		return "", model.Errf(model.CodeInternal, "DeepSeek 错误：%s", cr.Error.Message)
	}
	if len(cr.Choices) == 0 {
		return "", model.Errf(model.CodeInternal, "DeepSeek 未返回任何结果")
	}
	if cr.Choices[0].FinishReason == "length" {
		// 截断不是「格式没写对」，让模型再来一遍同样会截断。直接给可执行的建议。
		return "", model.Errf(model.CodeInvalidInput,
			"编剧输出被截断（超出 max_tokens）。请调低目标时长，或在设置页「文本」组调高输出上限")
	}
	return cr.Choices[0].Message.Content, nil
}

// rawStoryboard 是模型输出的中间结构，字段比 model.Storyboard 少——
// 版本号、时长、画幅等由我们填充，不交给模型。
type rawStoryboard struct {
	Title      string `json:"title"`
	Characters []struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		AppearanceCN string `json:"appearance_cn"`
		AppearanceEN string `json:"appearance_en"`
		Gender       string `json:"gender"`
		Age          string `json:"age"`
		Persona      string `json:"persona"`
	} `json:"characters"`
	Panels []struct {
		PanelID        string `json:"panel_id"`
		Scene          string `json:"scene"`
		SceneDescCN    string `json:"scene_desc_cn"`
		VisualPromptEN string `json:"visual_prompt_en"`
		Lines          []struct {
			Speaker string `json:"speaker"`
			Text    string `json:"text"`
		} `json:"lines"`
	} `json:"panels"`
}

// parseAndValidate 做三层校验：JSON 结构、业务规则、一致性。
// 规则校验必须在这里做而不是靠提示词——模型不保证遵守。
func parseAndValidate(raw string, in Input) (*model.Storyboard, error) {
	raw = strings.TrimSpace(raw)
	// 有些模型会用 ```json 包裹
	if i := strings.Index(raw, "{"); i > 0 {
		raw = raw[i:]
	}
	if j := strings.LastIndex(raw, "}"); j >= 0 && j < len(raw)-1 {
		raw = raw[:j+1]
	}

	var r rawStoryboard
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return nil, fmt.Errorf("JSON 解析失败：%v", err)
	}
	if len(r.Panels) == 0 {
		return nil, fmt.Errorf("panels 为空")
	}

	sb := &model.Storyboard{
		Version: 1, Title: r.Title,
		DurationTargetS: orInt(in.DurationTargetS, 60),
		AspectRatio:     orDefault(in.AspectRatio, model.AspectLandscape),
		Style:           orDefault(in.Style, model.DefaultStyle),
	}
	charIDs := map[string]string{} // id → appearance_en
	for _, c := range r.Characters {
		if c.ID == "" || c.Name == "" {
			return nil, fmt.Errorf("角色缺少 id 或 name")
		}
		charIDs[c.ID] = c.AppearanceEN
		sb.Characters = append(sb.Characters, model.Character{
			ID: c.ID, Name: c.Name, AppearanceCN: c.AppearanceCN, AppearanceEN: c.AppearanceEN,
			Gender: c.Gender, Age: c.Age, Persona: c.Persona,
		})
	}

	seen := map[string]bool{}
	var problems []string
	for i, p := range r.Panels {
		id := p.PanelID
		if id == "" {
			id = fmt.Sprintf("p%02d", i+1)
		}
		if seen[id] {
			problems = append(problems, fmt.Sprintf("panel_id 重复：%s", id))
		}
		seen[id] = true

		// 否定串按语言校验：中文档检「文字」，英文档检 "no text"。
		// 用统一的英文串去检中文提示词，会把每一格都误判成缺失。
		marker, hay := "no text", strings.ToLower(p.VisualPromptEN)
		if in.Lang == model.PromptLangZH {
			marker, hay = "文字", p.VisualPromptEN
		}
		if !strings.Contains(hay, marker) {
			problems = append(problems,
				fmt.Sprintf("%s 的 visual_prompt_en 缺少禁止文字的否定串（应含 %q）", id, marker))
		}
		panel := model.Panel{
			PanelID: id, Scene: p.Scene, SceneDescCN: p.SceneDescCN,
			VisualPromptEN: p.VisualPromptEN, NegativePrompt: Negative(in.Lang),
		}
		for j, l := range p.Lines {
			if l.Text == "" {
				continue
			}
			sp := l.Speaker
			if sp == "" {
				sp = model.SpeakerNarrator
			}
			if sp != model.SpeakerNarrator {
				if _, ok := charIDs[sp]; !ok {
					problems = append(problems,
						fmt.Sprintf("%s 第 %d 句的 speaker %q 不在 characters 中", id, j+1, sp))
					continue
				}
				// 出场角色的形象必须在该格提示词中逐字复用，否则跨格形象会漂移
				if app := charIDs[sp]; app != "" && !strings.Contains(p.VisualPromptEN, app) {
					problems = append(problems,
						fmt.Sprintf("%s 出场了角色 %s，但 visual_prompt_en 未逐字复用其 appearance_en", id, sp))
				}
			}
			if utf8.RuneCountInString(l.Text) > 60 {
				problems = append(problems, fmt.Sprintf("%s 第 %d 句超过 60 字", id, j+1))
			}
			panel.Lines = append(panel.Lines, model.Line{Speaker: sp, Text: l.Text})
		}
		if len(panel.Lines) == 0 {
			problems = append(problems, fmt.Sprintf("%s 没有任何台词", id))
		}
		sb.Panels = append(sb.Panels, panel)
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(problems, "；"))
	}
	return sb, nil
}

func orInt(v, d int) int {
	if v == 0 {
		return d
	}
	return v
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// Probe 只验凭据与网络，不产生 token 消耗：GET /models 是免费只读端点。
func (d *DeepSeek) Probe(ctx context.Context) error {
	if d.APIKey == "" {
		return model.Errf(model.CodeDeepSeekKeyInvalid, "未配置 DeepSeek API Key")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	url := strings.TrimRight(d.BaseURL, "/") + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+d.APIKey)
	resp, err := d.client.Do(req)
	if err != nil {
		return model.Wrap(err, model.CodeNetworkUnreachable, "无法连接 DeepSeek")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))

	switch {
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		return model.Errf(model.CodeDeepSeekKeyInvalid, "DeepSeek 凭据无效（%d）", resp.StatusCode)
	case resp.StatusCode >= 400:
		return model.Errf(model.CodeNetworkUnreachable,
			"DeepSeek 返回 %d：%s", resp.StatusCode, truncate(string(body), 160))
	}
	// 模型名是否存在这里不判：/models 只列出账号可见模型，
	// 而实际可用性还受地域与灰度影响，误报比漏报更烦人。
	return nil
}
