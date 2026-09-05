package image

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"huaben-factory/internal/model"
)

// Seedream 是火山方舟的文生图。请求体为 OpenAI images/generations 语义。
type Seedream struct {
	APIKey    string
	BaseURL   string
	Model     string
	ImagePath string
	client    *http.Client
}

func NewSeedream(apiKey, baseURL, mdl, imagePath string) *Seedream {
	if imagePath == "" {
		imagePath = "/images/generations"
	}
	return &Seedream{
		APIKey: apiKey, BaseURL: strings.TrimRight(baseURL, "/"),
		Model: mdl, ImagePath: imagePath,
		client: &http.Client{Timeout: 120 * time.Second},
	}
}

func (s *Seedream) ID() string { return "seedream" }

type imgReq struct {
	Model          string `json:"model"`
	Prompt         string `json:"prompt"`
	Size           string `json:"size,omitempty"`
	ResponseFormat string `json:"response_format,omitempty"`
	Seed           int64  `json:"seed,omitempty"`
	Watermark      bool   `json:"watermark"`
	N              int    `json:"n,omitempty"`
}

type imgResp struct {
	Data []struct {
		URL     string `json:"url"`
		B64JSON string `json:"b64_json"`
	} `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (s *Seedream) GeneratePanel(ctx context.Context, req Request) (*Result, error) {
	if s.APIKey == "" {
		return nil, model.Errf(model.CodeArkKeyInvalid, "未配置火山方舟 API Key")
	}
	seed := req.Seed
	if seed == 0 {
		seed = rand.Int63n(1 << 31)
	}

	// 重试矩阵：429 退避排队；5xx 退避重试；凭据失效与内容审核拒绝不重试
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			// 同参数重试仍失败则换 seed，避免反复撞同一个不可用结果
			if attempt >= 2 {
				seed = rand.Int63n(1 << 31)
			}
			if req.OnRetry != nil {
				reason := ""
				if lastErr != nil {
					reason = lastErr.Error()
				}
				req.OnRetry(attempt, reason)
			}
			select {
			case <-time.After(time.Duration(1<<attempt) * time.Second):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		res, err := s.once(ctx, req, seed)
		if err == nil {
			return res, nil
		}
		lastErr = err
		ae, ok := err.(*model.AppError)
		if !ok || !ae.Retryable() {
			return nil, err
		}
	}
	return nil, lastErr
}

func (s *Seedream) once(ctx context.Context, req Request, seed int64) (*Result, error) {
	prompt := req.PromptEN
	if req.Negative != "" && !strings.Contains(strings.ToLower(prompt), "no text") {
		prompt += ", " + req.Negative
	}
	body, _ := json.Marshal(imgReq{
		Model: s.Model, Prompt: prompt,
		Size:           fmt.Sprintf("%dx%d", req.Width, req.Height),
		ResponseFormat: "b64_json", // 直接拿字节，省一次下载；URL 型约 24h 过期
		Seed:           seed,
		Watermark:      false,
		N:              1,
	})
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL+s.ImagePath, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	hreq.Header.Set("Authorization", "Bearer "+s.APIKey)

	resp, err := s.client.Do(hreq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, model.Wrap(err, model.CodeNetworkUnreachable, "无法连接火山方舟")
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)

	// 403 不都是凭据问题：账户欠费同样返回 403，若一律报「凭据无效」，
	// 用户会去反复核对一把完全正确的密钥。先看服务端给的 error.code。
	var ev imgResp
	_ = json.Unmarshal(data, &ev)
	if ev.Error != nil && ev.Error.Code == "AccountOverdueError" {
		return nil, model.Errf(model.CodeAccountOverdue,
			"火山方舟账户欠费，生图被拒。凭据本身有效，充值后即可恢复")
	}

	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, model.Errf(model.CodeArkKeyInvalid,
			"火山方舟凭据无效或无权访问该模型：%s", truncateBody(errMessage(data), 160))
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, model.Errf(model.CodeRateLimit, "生图触发限流")
	case resp.StatusCode >= 500:
		return nil, model.Errf(model.CodeRateLimit, "方舟服务端错误 %d", resp.StatusCode)
	case resp.StatusCode >= 400:
		// 内容审核拒绝：原样重试必然再失败，必须引导用户改写提示词
		msg := truncate(string(data), 300)
		if isContentRejection(msg) {
			return nil, model.Errf(model.CodeContentRejected, "内容审核未通过：%s", msg)
		}
		return nil, model.Errf(model.CodeInternal, "生图失败 %d：%s", resp.StatusCode, msg)
	}

	var ir imgResp
	if err := json.Unmarshal(data, &ir); err != nil {
		return nil, model.Wrap(err, model.CodeInternal, "生图响应解析失败")
	}
	if ir.Error != nil {
		if isContentRejection(ir.Error.Message + ir.Error.Code) {
			return nil, model.Errf(model.CodeContentRejected, "内容审核未通过：%s", ir.Error.Message)
		}
		return nil, model.Errf(model.CodeInternal, "生图错误：%s", ir.Error.Message)
	}
	if len(ir.Data) == 0 {
		return nil, model.Errf(model.CodeInternal, "生图未返回任何图像")
	}

	var raw []byte
	if b := ir.Data[0].B64JSON; b != "" {
		raw, err = base64.StdEncoding.DecodeString(b)
		if err != nil {
			return nil, model.Wrap(err, model.CodeInternal, "图像 base64 解码失败")
		}
	} else if u := ir.Data[0].URL; u != "" {
		// URL 型结果官方约 24h 过期，必须立即下载落盘
		raw, err = s.download(ctx, u)
		if err != nil {
			return nil, err
		}
	} else {
		return nil, model.Errf(model.CodeInternal, "生图响应既无 b64_json 也无 url")
	}

	// Seedream 实际返回 JPEG。按内容嗅探决定扩展名，别让 .png 里装着 JPEG——
	// ffmpeg 不在意，但用户打开文件时会困惑。
	out := withExt(req.OutPath, sniffExt(raw))
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(out, raw, 0o644); err != nil {
		return nil, err
	}
	return &Result{Path: out, SeedUsed: seed, Backend: "seedream"}, nil
}

func (s *Seedream) download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, model.Wrap(err, model.CodeNetworkUnreachable, "下载生图结果失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, model.Errf(model.CodeInternal, "下载生图结果返回 %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// sniffExt 按魔数判断图像格式。
func sniffExt(b []byte) string {
	switch {
	case len(b) > 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return ".jpg"
	case len(b) > 8 && string(b[1:4]) == "PNG":
		return ".png"
	case len(b) > 12 && string(b[8:12]) == "WEBP":
		return ".webp"
	default:
		return ".png"
	}
}

func withExt(path, ext string) string {
	return strings.TrimSuffix(path, filepath.Ext(path)) + ext
}

func isContentRejection(s string) bool {
	s = strings.ToLower(s)
	for _, kw := range []string{"sensitive", "risk", "audit", "policy", "content", "违规", "审核", "敏感"} {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// Probe 用一个必定被参数校验拒绝的请求探活，因此不出图、不计费。
// 三种响应可区分三类故障：401/403 = 凭据无效；404 = 模型名不存在或无权限；
// 400 = 鉴权与模型都对（校验器已经开始看参数了）。
func (s *Seedream) Probe(ctx context.Context) error {
	if s.APIKey == "" {
		return model.Errf(model.CodeArkKeyInvalid, "未配置火山方舟 API Key")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	body, _ := json.Marshal(imgReq{Model: s.Model, Prompt: "connectivity", Size: "0x0"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		s.BaseURL+s.ImagePath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return model.Wrap(err, model.CodeNetworkUnreachable, "无法连接火山方舟")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))

	if ev := errMessage(raw); strings.Contains(ev, "overdue") {
		return model.Errf(model.CodeAccountOverdue,
			"火山方舟账户欠费。凭据本身有效，充值后即可恢复")
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return model.Errf(model.CodeArkKeyInvalid, "火山方舟凭据无效（%d）", resp.StatusCode)
	case http.StatusNotFound:
		return model.Errf(model.CodeArkKeyInvalid,
			"模型 %s 不存在或该账号无权访问", s.Model)
	case http.StatusBadRequest:
		return nil // 参数被拒 = 鉴权与模型均已通过
	}
	if resp.StatusCode >= 500 {
		return model.Errf(model.CodeNetworkUnreachable,
			"火山方舟返回 %d：%s", resp.StatusCode, truncateBody(string(raw), 160))
	}
	// 2xx：不该发生（0x0 应当被拒），但既然通了就算连通
	return nil
}

func truncateBody(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// errMessage 取出服务端的 error.message，取不到就原样返回。
// 报错里带上它，排查时不必再自己复现一次请求。
func errMessage(data []byte) string {
	var r imgResp
	if json.Unmarshal(data, &r) == nil && r.Error != nil && r.Error.Message != "" {
		return r.Error.Message
	}
	return string(data)
}
