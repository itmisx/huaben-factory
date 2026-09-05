package tts

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"huaben-factory/internal/model"
)

// OpenSpeech 是豆包语音的「单向流式语音合成 HTTP」。
//
// 相比方舟边缘网关（ark.go）的 WebSocket 事件协议，这条路简单得多：
// 一次 POST，响应是按行分隔的 JSON，逐行累加 base64 音频到结束码为止。
// 凭据也只要一把 X-Api-Key（豆包语音控制台 > API Key 管理），
// 不需要边缘网关那套单独签发并绑定模型的访问密钥。
//
// 协议见 docs.volcengine.com/docs/6561/2528925：
//
//	POST /api/v3/tts/unidirectional
//	X-Api-Key / X-Api-Resource-Id / X-Api-Request-Id
//	← {"code":0,"data":"<base64>"}   多行
//	← {"code":20000000}              结束
type OpenSpeech struct {
	APIKey     string
	ResourceID string // seed-tts-2.0（预置音色）| seed-icl-2.0（复刻音色）
	BaseURL    string
	Format     string
	SampleRate int

	client *http.Client
}

const (
	defaultOpenSpeechURL = "https://openspeech.bytedance.com/api/v3/tts/unidirectional"
	// 流结束的状态码。0 是数据帧，>0 且非此值是错误。
	codeStreamDone = 20000000
	// 密钥有效但未被授权使用该 resource id（≠ 密钥错误）
	codeResourceNotGranted = 45000030
	// 文本为空被参数校验拒绝。它落在 45 段内，但属于参数类而非鉴权类——
	// 探针正是靠它确认「鉴权已通过」，误判成鉴权失败会让通道一直显示不可用。
	codeNoReadableText = 45002001
)

func NewOpenSpeech(apiKey, baseURL, resourceID string) *OpenSpeech {
	if baseURL == "" {
		baseURL = defaultOpenSpeechURL
	}
	if resourceID == "" {
		resourceID = "seed-tts-2.0"
	}
	return &OpenSpeech{
		APIKey: apiKey, BaseURL: baseURL, ResourceID: resourceID,
		Format: "mp3", SampleRate: 24000,
		// 单句合成，超时给足；整体节奏由上层的并发闸控制
		client: &http.Client{Timeout: 90 * time.Second},
	}
}

func (o *OpenSpeech) ID() string { return "openspeech" }

// ListVoices 返回几个 2.0 音色作为选择起点。
//
// 权威列表在「控制台 > 音色库」，这里只是免去每次都去查 ID 的麻烦：
// 第一个取自官方文档的请求示例，其余为公开资料常见项。音色字段是自由输入，
// 填错会由服务端明确报错，不会静默出错音。
func (o *OpenSpeech) ListVoices(context.Context) ([]Voice, error) {
	return []Voice{
		{ID: "zh_female_vv_uranus_bigtts", Name: "Vivi", Desc: "官方示例音色，通用女声"},
		{ID: "zh_male_liufei_uranus_bigtts", Name: "刘飞", Desc: "沉稳男声，适合旁白"},
		{ID: "zh_female_cancan_uranus_bigtts", Name: "灿灿", Desc: "明亮女声"},
		{ID: "zh_male_m191_uranus_bigtts", Name: "云舟", Desc: "轻快男声"},
	}, nil
}

type osAudioParams struct {
	Format     string `json:"format,omitempty"`
	SampleRate int    `json:"sample_rate,omitempty"`
	SpeechRate int    `json:"speech_rate,omitempty"`
}

type osReqParams struct {
	Text        string        `json:"text"`
	Speaker     string        `json:"speaker"`
	AudioParams osAudioParams `json:"audio_params"`
}

type osRequest struct {
	ReqParams osReqParams `json:"req_params"`
}

// osChunk 兼容两种响应形状：正常音频帧是顶层 {code,data}，
// 而错误帧包在 header 里 {"header":{"code","message","reqid"}}。
// 只认一种会把最需要看清的那类响应读成空白。
type osChunk struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    string `json:"data"`
	Header  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		ReqID   string `json:"reqid"`
	} `json:"header"`
}

// norm 把两种形状归一：header 里的码值优先。
func (c osChunk) norm() (code int, msg string) {
	if c.Header != nil {
		return c.Header.Code, c.Header.Message
	}
	return c.Code, c.Message
}

// speechRate 把上层的倍速换算成协议的 [-50,100]：100 = 2.0 倍速，-50 = 0.5 倍速。
func speechRate(speed float64) int {
	if speed <= 0 {
		return 0
	}
	r := int((speed - 1) * 100)
	if r < -50 {
		r = -50
	}
	if r > 100 {
		r = 100
	}
	return r
}

func (o *OpenSpeech) Synthesize(ctx context.Context, req Request) (*Result, error) {
	if o.APIKey == "" {
		return nil, model.Errf(model.CodeTTSAuthFailed, "未配置豆包语音 API Key")
	}
	voice := req.VoiceID
	if voice == "" {
		voice = "zh_female_vv_uranus_bigtts"
	}

	audio, err := o.stream(ctx, req.Text, voice, speechRate(req.Speed))
	if err != nil {
		return nil, err
	}
	out := strings.TrimSuffix(req.OutPath, filepath.Ext(req.OutPath)) + "." + o.Format
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(out, audio, 0o644); err != nil {
		return nil, err
	}
	// 时长交由调用方用 ffprobe 实测，Provider 不猜
	return &Result{Path: out, DurationS: 0, Engine: o.ID()}, nil
}

// stream 发一次请求并把分片音频拼起来。
func (o *OpenSpeech) stream(ctx context.Context, text, voice string, rate int) ([]byte, error) {
	body, err := json.Marshal(osRequest{ReqParams: osReqParams{
		Text: text, Speaker: voice,
		AudioParams: osAudioParams{Format: o.Format, SampleRate: o.SampleRate, SpeechRate: rate},
	}})
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.BaseURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("X-Api-Key", o.APIKey)
	httpReq.Header.Set("X-Api-Resource-Id", o.ResourceID)
	httpReq.Header.Set("X-Api-Request-Id", uuid.NewString())
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(httpReq)
	if err != nil {
		return nil, model.Wrap(err, model.CodeNetworkUnreachable, "无法连接豆包语音")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		// 非 2xx 也带业务码，优先按业务码给出可照做的提示
		var c osChunk
		if json.Unmarshal(raw, &c) == nil {
			if code, msg := c.norm(); code != 0 {
				return nil, o.classifyCode(code, msg)
			}
		}
		return nil, o.classify(resp.StatusCode, string(raw))
	}

	var out []byte
	sc := bufio.NewScanner(resp.Body)
	// 单个分片的 base64 可达数百 KB，默认 64KB 的行缓冲会截断
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var c osChunk
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			continue // 非 JSON 行忽略，不因一行噪音丢掉整次合成
		}
		// 先取音频再判码：结束帧也可能携带最后一段音频，先 break 会丢尾音
		if c.Data != "" {
			chunk, err := base64.StdEncoding.DecodeString(c.Data)
			if err != nil {
				return nil, model.Wrap(err, model.CodeInternal, "音频分片解码失败")
			}
			out = append(out, chunk...)
		}
		code, msg := c.norm()
		if code == codeStreamDone {
			break
		}
		if code != 0 {
			return nil, o.classifyCode(code, msg)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, model.Wrap(err, model.CodeNetworkUnreachable, "读取语音流失败")
	}
	if len(out) == 0 {
		return nil, model.Errf(model.CodeInternal, "合成结束但未收到任何音频")
	}
	return out, nil
}

func (o *OpenSpeech) classify(status int, body string) error {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return model.Errf(model.CodeTTSAuthFailed,
			"豆包语音鉴权失败（%d）：请在语音控制台的「API Key 管理」核对密钥", status)
	case status == http.StatusTooManyRequests:
		return model.Errf(model.CodeRateLimit, "豆包语音限流（429）")
	case status >= 500:
		return model.Errf(model.CodeNetworkUnreachable,
			"豆包语音返回 %d：%s", status, truncate(body, 160))
	default:
		return model.Errf(model.CodeInvalidInput,
			"豆包语音拒绝请求（%d）：%s", status, truncate(body, 160))
	}
}

// classifyCode 把服务端业务码映射成应用错误码。
//
// 45 段**不是**清一色的鉴权错误：4500 00xx 是密钥与授权，4500 20xx 是参数。
// 按整段归类会把「文本为空」误报成「鉴权失败」，把人引向错误的排查方向。
func (o *OpenSpeech) classifyCode(code int, msg string) error {
	switch {
	case code == codeNoReadableText, code/10000 == 4500_2:
		return model.Errf(model.CodeInvalidInput, "豆包语音拒绝请求（%d）：%s", code, msg)
	case code/1000000 == 55:
		// 55xxxxxx：参数之间不自洽，如 resource id 与音色不匹配
		return model.Errf(model.CodeInvalidInput, "豆包语音参数不匹配（%d）：%s", code, msg)
	case code == codeResourceNotGranted:
		// 最容易被误读成「密钥错了」的一类：密钥有效，只是没被授权用这个模型。
		// 报错必须点明该去开通授权，而不是让人反复核对密钥。
		return model.Errf(model.CodeTTSAuthFailed,
			"该 API Key 未获授权使用 %s（%d）：请在豆包语音控制台开通对应服务，"+
				"并在「API Key 管理」里为这把 Key 勾选该资源。原始信息：%s",
			o.ResourceID, code, msg)
	case code/1000000 == 45:
		// 45xxxxxx 段为鉴权与配额类，具体码值随服务端演进，按段归类比逐个枚举稳
		return model.Errf(model.CodeTTSAuthFailed, "豆包语音鉴权或配额异常（%d）：%s", code, msg)
	}
	return model.Errf(model.CodeInternal, "豆包语音返回错误 %d：%s", code, msg)
}

// Probe 用空文本探活：参数校验在合成之前，因此不产生计费。
// 与 Seedream 探针同一思路——通过与否都能把「凭据无效」和「参数被拒」分开。
func (o *OpenSpeech) Probe(ctx context.Context) error {
	if o.APIKey == "" {
		return model.Errf(model.CodeTTSAuthFailed, "未配置豆包语音 API Key")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	_, err := o.stream(ctx, "", "zh_female_vv_uranus_bigtts", 0)
	if err == nil {
		return nil // 空文本竟被接受，那连通性自然没问题
	}
	if model.CodeOf(err) == model.CodeInvalidInput || model.CodeOf(err) == model.CodeInternal {
		// 参数被拒 / 服务端业务错误 = 鉴权已通过
		return nil
	}
	return err
}
