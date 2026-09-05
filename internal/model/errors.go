package model

import (
	"errors"
	"fmt"
)

// 错误码。前端按 Code 决定 UI 走向（如 ARK_KEY_INVALID 直接跳设置页），
// 因此这里是契约的一部分，新增需同步 docs/technical-design.md §5.11。
const (
	CodeDeepSeekKeyInvalid = "DEEPSEEK_KEY_INVALID"
	CodeArkKeyInvalid      = "ARK_KEY_INVALID"
	CodeTTSAuthFailed      = "TTS_AUTH_FAILED"
	CodeRateLimit          = "RATE_LIMIT"
	CodeAccountOverdue     = "ACCOUNT_OVERDUE"  // 账户欠费：凭据有效，充值即可恢复，不该引去改配置
	CodeContentRejected    = "CONTENT_REJECTED" // 内容审核未通过：原样重试必然再失败，须引导改写提示词
	CodeNetworkUnreachable = "NETWORK_UNREACHABLE"
	CodeFfmpegMissing      = "FFMPEG_MISSING"
	CodeFfmpegFailed       = "FFMPEG_FAILED"
	CodeSchemaInvalid      = "SCHEMA_INVALID"
	CodeCanceled           = "CANCELED"
	CodeNotFound           = "NOT_FOUND"
	CodeConflict           = "CONFLICT" // 如同一故事已有 run 在跑
	CodeInvalidInput       = "INVALID_INPUT"
	CodeInternal           = "INTERNAL"
)

// AppError 是跨越 Wails 绑定边界的错误。Wails 会把 error 转成 Promise reject，
// 前端解析 Code 分流，Message 直接展示，Detail 供错误面板与日志。
type AppError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Detail  map[string]any `json:"detail,omitempty"`
	cause   error
}

func (e *AppError) Error() string {
	if e.Message == "" {
		return e.Code
	}
	return e.Code + ": " + e.Message
}

func (e *AppError) Unwrap() error { return e.cause }

// Errf 构造一个 AppError。
func Errf(code, format string, args ...any) *AppError {
	return &AppError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Wrap 在保留底层错误的同时附加错误码。
//
// 底层错误同时写进 Detail["cause"]：cause 字段本身不导出，序列化给前端时会丢，
// 于是用户永远只看到「写入 story.json 失败」这类概括，真正的 Access is denied
// 从未到达界面——Windows 上那个偶发的保存失败因此一直说不清成因。
//
// 这样做的前提是错误串里不含凭据。四个 Provider 的密钥都只出现在 Authorization
// 请求头里，不进 URL，因此 *url.Error 的字符串是安全的。新增 Provider 时须守住这一条。
func Wrap(err error, code, format string, args ...any) *AppError {
	e := &AppError{Code: code, Message: fmt.Sprintf(format, args...), cause: err}
	if err != nil {
		e.With("cause", err.Error())
	}
	return e
}

// With 附加结构化细节，便于错误面板展示与排查。
func (e *AppError) With(k string, v any) *AppError {
	if e.Detail == nil {
		e.Detail = map[string]any{}
	}
	e.Detail[k] = v
	return e
}

// Retryable 表示该错误值得自动重试。
// 内容审核拒绝与凭据失效不可重试——重试只会重复失败并重复计费。
func (e *AppError) Retryable() bool {
	switch e.Code {
	case CodeRateLimit, CodeNetworkUnreachable:
		return true
	default:
		return false
	}
}

// CodeOf 取出错误码，非 AppError 一律归为 INTERNAL。
// 供服务层把错误摊平成结构化结果（如连通性自检）时使用。
func CodeOf(err error) string {
	if err == nil {
		return ""
	}
	var ae *AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return CodeInternal
}
