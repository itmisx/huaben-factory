package tts

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"huaben-factory/internal/model"
)

// ArkRealtime 是火山「边缘大模型网关」的 doubao-tts（接入形态 B）。
//
// 凭据独立：网关（ai-gateway.vei.volces.com）只认自己控制台签发的
// **网关访问密钥**，且该密钥必须绑定 Doubao-语音合成模型。方舟 API Key
// 在此网关一律返回 30070102 "The API Key is invalid"——形态 B 最初
// 「复用一份凭据」的设想不成立，已实测确认（见 docs/requirements.md R4）。
//
// 协议不是一次 HTTP POST，而是 WebSocket 事件流：
//
//	连接 → tts_session.update（一次）
//	     → input_text.append / input_text.done
//	     ← response.audio.delta（多次，base64 分片）
//	     ← response.audio.done
//	     → 下一句复用同一条连接
//
// 一条连接**同刻只能合成一句**（append→done→delta*→done 是串行的），
// 因此并发度 = 打开的连接数，而非单连接内并发。
type ArkRealtime struct {
	APIKey     string
	URL        string
	Model      string
	SampleRate int
	Format     string

	mu    sync.Mutex
	conns map[string]*arkSession // voice → 会话；音色是会话级配置，故按音色分池
}

const defaultArkURL = "wss://ai-gateway.vei.volces.com/v1/realtime"

// NewArkRealtime 的 gatewayKey 取「语音」组的 ark_gateway_key，不要传方舟 API Key。
func NewArkRealtime(gatewayKey, url, mdl string) *ArkRealtime {
	if url == "" {
		url = defaultArkURL
	}
	if mdl == "" {
		mdl = "doubao-tts"
	}
	return &ArkRealtime{
		APIKey: gatewayKey, URL: url, Model: mdl,
		SampleRate: 24000, Format: "mp3",
		conns: map[string]*arkSession{},
	}
}

func (a *ArkRealtime) ID() string { return "ark_realtime" }

// ListVoices 返回方舟的预置音色。
// 官方音色列表不提供查询接口，这里内置常用的几个；
// 用户也可在设置页直接填入声音复刻得到的自定义音色 ID。
func (a *ArkRealtime) ListVoices(context.Context) ([]Voice, error) {
	return []Voice{
		{ID: "zh_female_kailangjiejie_moon_bigtts", Name: "开朗姐姐", Desc: "明亮女声"},
		{ID: "zh_male_chunhou_moon_bigtts", Name: "醇厚男声", Desc: "沉稳，适合旁白"},
		{ID: "zh_female_wanwanxiaohe_moon_bigtts", Name: "湾湾小何", Desc: "清透女声"},
		{ID: "zh_male_yangguangqingnian_moon_bigtts", Name: "阳光青年", Desc: "轻快男声"},
	}, nil
}

// arkSession 是一条已完成 session.update 的连接。
type arkSession struct {
	mu    sync.Mutex // 串行化：一条连接同刻只能合成一句
	conn  *websocket.Conn
	voice string
}

type arkEvent struct {
	Type  string          `json:"type"`
	Delta string          `json:"delta,omitempty"`
	Error json.RawMessage `json:"error,omitempty"`
}

func (a *ArkRealtime) Synthesize(ctx context.Context, req Request) (*Result, error) {
	if a.APIKey == "" {
		return nil, model.Errf(model.CodeTTSAuthFailed, "未配置边缘大模型网关访问密钥")
	}
	voice := req.VoiceID
	if voice == "" {
		voice = "zh_male_chunhou_moon_bigtts"
	}

	// 单句超时；超时或断连则重建连接后重试一次
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		s, err := a.session(ctx, voice)
		if err != nil {
			lastErr = err
			continue
		}
		audio, err := s.synth(ctx, req.Text)
		if err == nil {
			return a.persist(req, audio)
		}
		lastErr = err
		a.drop(voice) // 连接已不可信，丢弃后重建
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func (a *ArkRealtime) session(ctx context.Context, voice string) (*arkSession, error) {
	a.mu.Lock()
	if s, ok := a.conns[voice]; ok {
		a.mu.Unlock()
		return s, nil
	}
	a.mu.Unlock()

	url := a.URL + "?model=" + a.Model
	conn, resp, err := websocket.Dial(ctx, url, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": []string{"Bearer " + a.APIKey}},
	})
	if err != nil {
		if resp != nil && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) {
			return nil, model.Errf(model.CodeTTSAuthFailed,
				"语音网关鉴权失败（%d）：需在边缘大模型网关控制台签发访问密钥并绑定 %s 模型；"+
					"方舟 API Key 在此网关无效", resp.StatusCode, a.Model)
		}
		return nil, model.Wrap(err, model.CodeNetworkUnreachable, "无法连接方舟语音网关")
	}
	conn.SetReadLimit(32 << 20) // 音频分片累计可达数 MB

	s := &arkSession{conn: conn, voice: voice}
	if err := s.send(ctx, map[string]any{
		"type": "tts_session.update",
		"session": map[string]any{
			"voice":                    voice,
			"output_audio_format":      a.Format,
			"output_audio_sample_rate": a.SampleRate,
			"text_to_speech":           map[string]any{"model": a.Model},
		},
	}); err != nil {
		conn.Close(websocket.StatusInternalError, "session update failed")
		return nil, err
	}

	a.mu.Lock()
	a.conns[voice] = s
	a.mu.Unlock()
	return s, nil
}

func (a *ArkRealtime) drop(voice string) {
	a.mu.Lock()
	s, ok := a.conns[voice]
	delete(a.conns, voice)
	a.mu.Unlock()
	if ok && s.conn != nil {
		s.conn.Close(websocket.StatusNormalClosure, "")
	}
}

// Close 关闭全部连接，供 run 结束或应用退出时调用。
func (a *ArkRealtime) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, s := range a.conns {
		if s.conn != nil {
			s.conn.Close(websocket.StatusNormalClosure, "")
		}
	}
	a.conns = map[string]*arkSession{}
}

func (s *arkSession) send(ctx context.Context, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.conn.Write(ctx, websocket.MessageText, b)
}

// synth 合成一句。整段串行：append → done → 收 delta 直到 audio.done。
func (s *arkSession) synth(ctx context.Context, text string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	if err := s.send(ctx, map[string]any{"type": "input_text.append", "delta": text}); err != nil {
		return nil, model.Wrap(err, model.CodeNetworkUnreachable, "发送文本失败")
	}
	if err := s.send(ctx, map[string]any{"type": "input_text.done"}); err != nil {
		return nil, model.Wrap(err, model.CodeNetworkUnreachable, "发送结束标记失败")
	}

	var buf []byte
	for {
		_, data, err := s.conn.Read(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil, model.Errf(model.CodeNetworkUnreachable, "语音合成超时")
			}
			return nil, model.Wrap(err, model.CodeNetworkUnreachable, "读取语音流失败")
		}
		var ev arkEvent
		if err := json.Unmarshal(data, &ev); err != nil {
			continue // 非 JSON 帧忽略
		}
		switch {
		case ev.Type == "response.audio.delta":
			chunk, err := base64.StdEncoding.DecodeString(ev.Delta)
			if err != nil {
				return nil, model.Wrap(err, model.CodeInternal, "音频分片解码失败")
			}
			buf = append(buf, chunk...)
		case ev.Type == "response.audio.done" || ev.Type == "response.done":
			if len(buf) == 0 {
				return nil, model.Errf(model.CodeInternal, "合成结束但未收到任何音频")
			}
			return buf, nil
		case strings.Contains(ev.Type, "error"):
			return nil, model.Errf(model.CodeInternal, "方舟语音返回错误：%s", truncate(string(data), 240))
		}
	}
}

func (a *ArkRealtime) persist(req Request, audio []byte) (*Result, error) {
	out := strings.TrimSuffix(req.OutPath, filepath.Ext(req.OutPath)) + "." + a.Format
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(out, audio, 0o644); err != nil {
		return nil, err
	}
	// 时长交由调用方用 ffprobe 实测；这里给一个粗略参考值
	return &Result{Path: out, DurationS: 0, Engine: "ark_realtime"}, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// Probe 建连并完成一次 session.update 即断开：不发文本就不会产生合成计费。
func (a *ArkRealtime) Probe(ctx context.Context) error {
	if a.APIKey == "" {
		return model.Errf(model.CodeTTSAuthFailed, "未配置边缘大模型网关访问密钥")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	voice := "zh_male_chunhou_moon_bigtts"
	if _, err := a.session(ctx, voice); err != nil {
		return err
	}
	a.drop(voice) // 探针连接不进池：设置页可能连续点多次
	return nil
}
