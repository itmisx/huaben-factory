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
		timeoutS = 600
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
	// maxStoryboardBudget 是总时长硬上限，防止「重试 × 单次超时」无限拖长。
	//
	// 它必须留得下不止一次尝试。单次超时默认 600 秒，而预算是 3×超时；
	// 上限若仍是 10 分钟，预算就恰好等于一次请求的超时——第一次请求耗满时间
	// 就把预算用光，限流退避、5xx 重试、校验修正一次都跑不成，全被外层
	// context 当场掐断，而且报的是「编剧超时」，看不出重试根本没发生。
	// 20 分钟能容下两次跑满的尝试；超时设得比默认小的用户不受影响
	// （3×180=540 秒远在上限之内）。
	maxStoryboardBudget = 20 * time.Minute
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
	// visual_prompt_en 的字段名里仍带 _en，是持久化格式沿用旧项目的历史包袱（决策 D5）；
	// 内容语言由 lang 决定，已不必然是英文。必须在提示词里点破，
	// 否则模型会被字段名带着走，仍旧输出英文。
	// （appearance 已在本轮合并为单字段，不再有这个歧义。）
	langRule := "visual_prompt_en 与 appearance 一律用**中文**书写（visual_prompt_en 的 _en 是历史遗留，不代表语言）"
	if lang == model.PromptLangEN {
		langRule = "visual_prompt_en 与 appearance 一律用**英文**书写"
	}
	return `你是白板手绘漫画的分镜编剧。输出严格符合给定 JSON schema 的 storyboard。

规则：
1. 中文叙事，总字数按目标时长：约 4–5 字/秒（含句间停顿）。
2. ` + langRule + `
3. visual_prompt_en 只写**这一格独有的画面内容**：谁在做什么、什么场景、什么构图。
   不要写画风、不要复述角色外观、不要写"不要出现文字"——这些由系统自动补齐。
4. 每格给出 cast：本格**真正入画**的角色 id 列表（含只入画不说话的）。只列真正入画的。
5. 角色由你根据命题自行设定并写入 characters[]，每个角色给出 appearance（固定长相描述，
   会被逐字注入每一格的绘图提示词以保证跨格形象一致），并给出择音线索：gender（男/女）、age（儿童/少年/青年/中年/老年）、
   persona（气质关键词，2–4 个词，如"活泼 好奇 稚嫩"）。拟人化的物件也要给，
   按它在片中的性格定，不要留空——留空则只能退回默认音色，一片里的角色会同声。
6. 每格 lines ≤ 3 句，单句 ≤ 40 字；数字用中文读法（"2025年"→"二零二五年"）。
7. 总格数 = ceil(目标时长 / 6)，每格 5–7 秒。
8. 最后一句落在总结或金句上。

只输出 JSON，不要任何解释文字。JSON 结构：
{
  "title": "标题",
  "characters": [{"id":"英文小写id","name":"中文名","appearance":"固定长相描述",
                  "gender":"男|女","age":"儿童|少年|青年|中年|老年","persona":"气质关键词"}],
  "panels": [{
    "panel_id": "p01",
    "scene": "场景名",
    "scene_desc_cn": "中文画面描述",
    "visual_prompt_en": "仅本格独有的画面描述",
    "cast": ["出场角色id"],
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
	// Usage 用于诊断截断。reasoning_tokens 挂在 completion_tokens_details 之下，
	// 说明思考消耗是 completion 的明细项——也就同样计入 max_tokens。
	// 曾经为定位一次截断花了两轮实测加估算，把这三个数带出来以后就是白送的。
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		Details          struct {
			ReasoningTokens int `json:"reasoning_tokens"`
		} `json:"completion_tokens_details"`
	} `json:"usage"`
}

func (d *DeepSeek) GenerateStoryboard(ctx context.Context, in Input) (*model.Storyboard, error) {
	if d.APIKey == "" {
		return nil, model.Errf(model.CodeDeepSeekKeyInvalid, "未配置 DeepSeek API Key")
	}
	// 画风与语言在这里归一化一次，之后一路用同一个值。
	//
	// 先前只有 Storyboard.Style 走了 orDefault，提示词却直接读原始的 in.Style：
	// 未指定画风时，故事板记的是默认档，每一格的锚点却是黑白档——两者说的不是
	// 同一件事，而界面只显示前者，对不上的地方要等出图才看得见。
	in.Style = orDefault(in.Style, model.DefaultStyle)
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
	// effMax 是本次实际发送的上限。截断时撤成 0（不发送）再试一次——
	// 这个上限是「思考 + 正文」共用的，而思考消耗不可预测，任何固定值都是在赌。
	// 撤掉不危险：模型自身的输出上限远高于分镜所需。
	effMax, widened := d.MaxTokens, false
	for call := 0; call < maxCalls; call++ {
		out, err := d.chat(ctx, msgs, effMax)
		if out.Truncated {
			if effMax > 0 && !widened {
				effMax, widened = 0, true
				if in.OnRetry != nil {
					in.OnRetry(call+1, "输出被截断，撤掉输出上限重试")
				}
				continue // 消耗一次调用预算，但不占用校验轮次，也不必退避
			}
			// 已经不限上限还截断：不是 max_tokens 的问题，重试没有意义
			e := model.Errf(model.CodeInvalidInput,
				"编剧输出被截断，且已在不限输出上限的情况下重试过。请调低目标时长")
			if out.Usage.CompletionTokens > 0 {
				e = e.With("usage", fmt.Sprintf("正文+思考 %d tokens（其中思考 %d）",
					out.Usage.CompletionTokens, out.Usage.ReasoningTokens))
			}
			return nil, e
		}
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

		sb, verr := parseAndValidate(out.Raw, in)
		if verr == nil {
			return sb, nil
		}
		lastErr = verr
		if fixes >= maxFixRounds {
			break
		}
		fixes++
		msgs = append(msgs,
			chatMsg{Role: "assistant", Content: out.Raw},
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
	switch in.Style {
	case model.StyleFull:
		b.WriteString("画风：全彩插画，背景整幅铺满颜色，不留白底\n")
	case model.StyleColor:
		b.WriteString("画风：黑白线稿 + 少量平涂淡彩（只给关键物体上色，不要渐变与阴影）\n")
	default:
		b.WriteString("画风：纯黑白线稿\n")
	}
	if in.Script != "" {
		b.WriteString("\n以下是已有脚本，只做分镜化，不要改写原文语义：\n" + in.Script)
	} else {
		b.WriteString("\n命题：" + in.Topic)
	}
	return b.String()
}

// chatOut 是一次请求的结果。用结构体而不是多返回值：
// 已经有 raw / truncated / usage 三样，再加就没人记得住顺序了。
// usage 也不能存在 DeepSeek 结构体上——同一个实例会被多个 goroutine 用（编剧走并发闸，容量 2）。
type chatOut struct {
	Raw       string
	Truncated bool
	Usage     usageInfo
}

type usageInfo struct {
	PromptTokens     int
	CompletionTokens int
	ReasoningTokens  int
}

// chat 发一次请求。
//
// 截断不作为 error 返回，而是 truncated=true——调用方需要据此撤掉上限重试，
// 这个决策 chat 自己做不了（它不知道这是第几次尝试）。
// raw 在截断时可能是空串：截断有可能发生在思考阶段还没结束时。
func (d *DeepSeek) chat(ctx context.Context, msgs []chatMsg, maxTok int) (chatOut, error) {
	ctx, cancel := context.WithTimeout(ctx, d.Timeout)
	defer cancel()

	body, _ := json.Marshal(chatReq{
		Model: d.Model, Messages: msgs,
		ResponseFormat: map[string]any{"type": "json_object"},
		Temperature:    0.7,
		MaxTokens:      maxTok,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		d.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return chatOut{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+d.APIKey)

	resp, err := d.client.Do(req)
	if err != nil {
		// 超时与断网要分开说。此前二者都报「无法连接 DeepSeek」，
		// 把「等满了超时没等到」误诊成「网络不通」，排查方向直接跑偏。
		var ne net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
			return chatOut{}, model.Wrap(err, model.CodeNetworkUnreachable,
				"DeepSeek 响应超时（超过 %s）", d.Timeout)
		}
		if errors.Is(err, context.Canceled) {
			return chatOut{}, ctx.Err()
		}
		return chatOut{}, model.Wrap(err, model.CodeNetworkUnreachable, "无法连接 DeepSeek")
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)

	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return chatOut{}, model.Errf(model.CodeDeepSeekKeyInvalid, "DeepSeek 凭据无效或已过期")
	case resp.StatusCode == http.StatusTooManyRequests:
		return chatOut{}, model.Errf(model.CodeRateLimit, "DeepSeek 触发限流")
	case resp.StatusCode >= 500:
		// 服务端错误值得重试。此前压成 CodeInternal（Retryable 为 false），
		// 于是 DeepSeek 高峰期的 503 会让整步一击毙命。
		return chatOut{}, model.Errf(model.CodeNetworkUnreachable, "DeepSeek 服务端错误 %d：%s",
			resp.StatusCode, truncate(string(data), 200))
	case resp.StatusCode >= 400:
		return chatOut{}, model.Errf(model.CodeInternal, "DeepSeek 返回 %d：%s",
			resp.StatusCode, truncate(string(data), 200))
	}

	var cr chatResp
	if err := json.Unmarshal(data, &cr); err != nil {
		// 走到这里意味着「HTTP 200，但正文不是 JSON」。原先只报一句
		// 「响应解析失败」，把唯一能定位原因的东西——正文本身——丢掉了，
		// 于是这条错误除了「失败了」什么也没说。
		msg := "DeepSeek 返回的内容不是 JSON"
		if bytes.HasPrefix(bytes.TrimSpace(data), []byte("<")) {
			// 返回网页而非 JSON，几乎都是中间有东西拦了：企业代理、
			// 安全软件的 TLS 检查、或者要登录的公共网络。
			msg = "DeepSeek 返回的是网页而不是 JSON，通常是代理或安全软件拦截了请求"
		}
		return chatOut{}, model.Wrap(err, model.CodeInternal, "%s", msg).
			With("status", resp.StatusCode).
			With("content_type", resp.Header.Get("Content-Type")).
			With("body", truncate(string(data), 300))
	}
	if cr.Error != nil {
		return chatOut{}, model.Errf(model.CodeInternal, "DeepSeek 错误：%s", cr.Error.Message)
	}
	u := usageInfo{
		PromptTokens:     cr.Usage.PromptTokens,
		CompletionTokens: cr.Usage.CompletionTokens,
		ReasoningTokens:  cr.Usage.Details.ReasoningTokens,
	}
	if len(cr.Choices) == 0 {
		return chatOut{}, model.Errf(model.CodeInternal, "DeepSeek 未返回任何结果")
	}
	if cr.Choices[0].FinishReason == "length" {
		// 交给调用方决定怎么办：撤掉上限重试一次，还是就此放弃。
		// content 此时可能是空串——截断有可能发生在思考阶段还没结束时，
		// 那种情况下连半截正文都没有，「续写」这条路从根上走不通。
		return chatOut{Raw: cr.Choices[0].Message.Content, Truncated: true, Usage: u}, nil
	}
	return chatOut{Raw: cr.Choices[0].Message.Content, Usage: u}, nil
}

// rawStoryboard 是模型输出的中间结构，字段比 model.Storyboard 少——
// 版本号、时长、画幅等由我们填充，不交给模型。
type rawStoryboard struct {
	Title      string `json:"title"`
	Characters []struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Appearance string `json:"appearance"`
		Gender     string `json:"gender"`
		Age        string `json:"age"`
		Persona    string `json:"persona"`
	} `json:"characters"`
	Panels []struct {
		PanelID        string   `json:"panel_id"`
		Scene          string   `json:"scene"`
		SceneDescCN    string   `json:"scene_desc_cn"`
		VisualPromptEN string   `json:"visual_prompt_en"`
		Cast           []string `json:"cast"`
		Lines          []struct {
			Speaker string `json:"speaker"`
			Text    string `json:"text"`
		} `json:"lines"`
	} `json:"panels"`
}

// parseAndValidate 做三层校验：JSON 结构、业务规则、一致性。
// 规则校验必须在这里做而不是靠提示词——模型不保证遵守。
func parseAndValidate(raw string, in Input) (*model.Storyboard, error) {
	raw = trimToJSON(raw)

	var r rawStoryboard
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		// 带上模型实际吐出来的开头。这段会原样进下一轮的修正提示，
		// 也会落进最终错误——只说「解析失败」的话，无从判断是模型加了
		// 解释性文字、还是输出被拦腰截断。
		return nil, fmt.Errorf("JSON 解析失败：%v；实际输出开头：%s",
			err, truncate(raw, 200))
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
	for _, c := range r.Characters {
		if c.ID == "" || c.Name == "" {
			return nil, fmt.Errorf("角色缺少 id 或 name")
		}
		sb.Characters = append(sb.Characters, model.Character{
			ID: c.ID, Name: c.Name, Appearance: c.Appearance,
			Gender: c.Gender, Age: c.Age, Persona: c.Persona,
		})
	}

	byID := map[string]model.Character{}
	for _, c := range sb.Characters {
		byID[c.ID] = c
	}

	// problems 只收「本地修不了」的硬失败。能就地修的一律修掉不上报——
	// 为一句超字数就让模型重新生成整份分镜（30 秒起步）是不划算的买卖。
	var problems []string
	for i, p := range r.Panels {
		// panel_id 缺失或重复直接按序号重编，没必要为此烧一轮 API
		id := fmt.Sprintf("p%02d", i+1)

		panel := model.Panel{
			PanelID: id, Scene: p.Scene, SceneDescCN: p.SceneDescCN,
			NegativePrompt: Negative(in.Lang),
		}

		// 出场角色 = 模型给的 cast ∪ 本格有台词的非旁白角色。
		// 取并集是关键：它把「有台词就必须入画」从模型的自觉变成代码的保证。
		castIDs := map[string]bool{}
		for _, cid := range p.Cast {
			if _, ok := byID[cid]; ok {
				castIDs[cid] = true
			}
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
				if _, ok := byID[sp]; !ok {
					// 降级为旁白而不是丢弃。此前这里是 continue，
					// 整句台词被静默吞掉——比降级更糟，用户根本不知道少了一句。
					sp = model.SpeakerNarrator
				} else {
					castIDs[sp] = true
				}
			}
			// 超字数保留原句，只是软性问题：配音照样能合成，
			// 为它整份重来得不偿失。真正读起来别扭时用户可以在界面上改。
			_ = j
			panel.Lines = append(panel.Lines, model.Line{Speaker: sp, Text: l.Text})
		}
		if len(panel.Lines) == 0 {
			// 没台词的格无法配音，也就排不进时间轴，这是硬失败
			problems = append(problems, fmt.Sprintf("%s 没有任何台词", id))
		}

		// 提示词由代码拼装：锚点、角色形象、否定串都不再依赖模型抄写
		var cast []model.Character
		for _, c := range sb.Characters {
			if castIDs[c.ID] {
				cast = append(cast, c)
			}
		}
		panel.VisualPromptEN = ComposePrompt(in.Style, in.Lang, cast, strings.TrimSpace(p.VisualPromptEN))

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

// trimToJSON 剥掉模型在 JSON 前后加的杂物。
// 有些模型会用 ```json 包裹，或在前面写一句「好的，以下是……」。
func trimToJSON(raw string) string {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, "{"); i > 0 {
		raw = raw[i:]
	}
	if j := strings.LastIndex(raw, "}"); j >= 0 && j < len(raw)-1 {
		raw = raw[:j+1]
	}
	return raw
}

// truncate 按字符数截断，不按字节。
// 按字节截会把中文切成半个字符，错误信息里出现一串乱码——本来是拿来排查的东西，
// 反而先要排查它自己。
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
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
