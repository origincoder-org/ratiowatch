// Package httperr provides structured HTTP business errors and JSON error rendering.
// (提供结构化的 HTTP 业务错误类型与 JSON 错误响应渲染。)
package httperr

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"

	"github.com/bytedance/sonic"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	// DefaultJSONContentType is the content type written for JSON error bodies.
	// (错误响应 JSON 默认的 Content-Type。)
	DefaultJSONContentType = "application/json; charset=utf-8"

	// EInternal is the fallback error code when an error carries no explicit code.
	// (错误未携带显式 code 时的兜底错误码。)
	EInternal = "internal"
	// EInvalid is the default code for invalid-request errors.
	// (参数或请求无效时的默认错误码。)
	EInvalid = "invalid"
	// EUnauthorized indicates missing or invalid authentication.
	// (认证缺失或无效。)
	EUnauthorized = "unauthorized"
	// EForbidden indicates insufficient permission.
	// (权限不足。)
	EForbidden = "forbidden"
	// ENotFound indicates a missing resource.
	// (资源不存在。)
	ENotFound = "notfound"
	// EConflict indicates a state conflict.
	// (状态冲突。)
	EConflict = "conflict"
	// ETooManyRequests indicates rate limit exhaustion.
	// (触发速率限制。)
	ETooManyRequests = "too_many_requests"
	// ETooLarge indicates the request payload exceeds the allowed limit.
	// (请求体超出大小上限。)
	ETooLarge = "payload_too_large"
	// EBadGateway indicates an upstream dependency failure.
	// (上游依赖请求失败。)
	EBadGateway = "bad_gateway"
	// EUnavailable indicates temporary service unavailability.
	// (服务暂不可用。)
	EUnavailable = "unavailable"
	// ENotImplemented indicates an unimplemented endpoint.
	// (接口尚未实现。)
	ENotImplemented = "not_implemented"
	// EGone indicates an expired resource.
	// (资源已失效。)
	EGone = "gone"
)

// Localizer resolves a localized message for msgID using the language carried in ctx.
// (按 ctx 中的语言渲染 msgID 对应的本地化文案。)
type Localizer func(ctx context.Context, msgID string) string

// APIError is a minimal structured HTTP error payload without a numeric ref code.
// (不带数字 ref_code 的基础结构化 HTTP 错误体。)
type APIError struct {
	Code           string `json:"code"`
	Message        string `json:"message,omitempty"`
	Err            error  `json:"-"`
	HTTPStatusCode int    `json:"-"`
}

// Error implements the error interface.
// (实现 error 接口。)
func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" && e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	if e.HTTPStatusCode > 0 {
		return fmt.Sprintf("error status %d", e.HTTPStatusCode)
	}
	return fmt.Sprintf("<%s>", e.Code)
}

// Unwrap exposes the wrapped underlying error for errors.Is / errors.As.
// (暴露内部包装的错误供 errors.Is / errors.As 使用。)
func (e *APIError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// BizError represents a client-facing error with a stable numeric ref_code and localizable message ID.
// (面向客户端的业务错误，包含稳定的 6 位数字 ref_code 与可本地化的消息 ID。)
type BizError struct {
	*APIError
	RefCode    int64  `json:"ref_code,omitempty"`
	RefMsgId   string `json:"ref_msg_id,omitempty"`
	RetryAfter int64  `json:"retry_after_seconds,omitempty"`

	localizer Localizer
	ctx       context.Context
}

// Option configures a BizError constructed via NewBizError2.
// (构造 BizError 时的可选配置项。)
type Option func(e *BizError)

// WithECode sets the symbolic error class code returned in the JSON "code" field.
// (设置返回 JSON 中 code 字段的类别标识。)
func WithECode(eCode string) Option {
	return func(e *BizError) {
		e.Code = eCode
	}
}

// WithStatusCode sets the HTTP status code written for this error.
// (设置该业务错误对应的 HTTP 状态码。)
func WithStatusCode(statusCode int) Option {
	return func(e *BizError) {
		e.HTTPStatusCode = statusCode
	}
}

// WithRetryAfter attaches cooldown seconds emitted as both the HTTP Retry-After header
// and optional retry_after_seconds JSON field for rate-limited responses.
// (附带冷却秒数，在限流响应中同时输出 HTTP Retry-After 头与 JSON retry_after_seconds 字段。)
func WithRetryAfter(seconds int64) Option {
	return func(e *BizError) {
		if seconds > 0 {
			e.RetryAfter = seconds
		}
	}
}

// NewBizError2 constructs a BizError with a stable refCode, message ID, localizer and options.
// (构造带稳定 refCode、消息 ID、本地化函数及选项的 BizError。)
func NewBizError2(refCode int64, refMsgId string, localizer Localizer, opts ...Option) *BizError {
	e := &BizError{
		APIError:  &APIError{},
		RefCode:   refCode,
		RefMsgId:  refMsgId,
		localizer: localizer,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(e)
		}
	}
	return e
}

// Error formats the error with refCode and localized message for logging and diagnostics.
// (格式化输出带 refCode 与本地化文案的错误字符串。)
func (e *BizError) Error() string {
	if e == nil {
		return ""
	}
	if e.localizer != nil && e.RefMsgId != "" {
		return fmt.Sprintf("[%d] %s", e.RefCode, e.localizer(e.ctx, e.RefMsgId))
	}
	return fmt.Sprintf("[%d] %s", e.RefCode, e.RefMsgId)
}

// StatusCode returns the HTTP status code, defaulting to 400 when unset.
// (返回 HTTP 状态码，未配置时默认 400。)
func (e *BizError) StatusCode() int {
	if e != nil && e.APIError != nil && e.HTTPStatusCode > 0 {
		return e.HTTPStatusCode
	}
	return http.StatusBadRequest
}

// Localize renders the client-facing message using the bound context.
// (按当前上下文语言渲染面向客户端的错误文案。)
func (e *BizError) Localize() string {
	if e == nil {
		return ""
	}
	if e.localizer != nil && e.RefMsgId != "" {
		return e.localizer(e.ctx, e.RefMsgId)
	}
	if e.APIError != nil {
		return e.Message
	}
	return ""
}

// Clone copies the BizError header so per-request context binding never mutates package singletons.
// (浅拷贝 BizError，避免绑定请求上下文时并发修改包级错误单例。)
func (e *BizError) Clone() *BizError {
	if e == nil {
		return nil
	}
	return &BizError{
		APIError:   e.APIError,
		RefCode:    e.RefCode,
		RefMsgId:   e.RefMsgId,
		RetryAfter: e.RetryAfter,
		localizer:  e.localizer,
	}
}

// WithContext returns a cloned BizError bound to ctx for request-scoped localization.
// (返回绑定到请求 ctx 的克隆副本，用于按请求语言本地化。)
func (e *BizError) WithContext(ctx context.Context) *BizError {
	cloned := e.Clone()
	if cloned == nil {
		return nil
	}
	cloned.ctx = ctx
	return cloned
}

// Is allows errors.Is to match BizErrors by refCode and refMsgId even after cloning.
// (支持 errors.Is 在克隆后仍按 refCode 与 refMsgId 匹配同一业务错误。)
func (e *BizError) Is(target error) bool {
	if e == nil || target == nil {
		return e == target
	}
	if e == target {
		return true
	}
	var other *BizError
	if errors.As(target, &other) {
		return e.RefCode == other.RefCode && e.RefMsgId == other.RefMsgId
	}
	return false
}

// Json returns the wire map representation {code, message, ref_code}.
// (返回对外响应的 map 结构 {code, message, ref_code}。)
func (e *BizError) Json() map[string]any {
	code := EInvalid
	if e != nil && e.APIError != nil && e.Code != "" {
		code = e.Code
	}
	m := map[string]any{
		"code":     code,
		"message":  e.Localize(),
		"ref_code": e.RefCode,
	}
	if e != nil && e.RetryAfter > 0 {
		m["retry_after_seconds"] = e.RetryAfter
	}
	return m
}

// Wrapper transforms arbitrary errors before they are serialized to HTTP responses.
// (在错误序列化输出到 HTTP 响应前进行统一转换与收敛。)
type Wrapper interface {
	Wrap(err error) error
}

var (
	wrapperMu sync.RWMutex
	wrapper   Wrapper
)

// SetWrapper registers the process-wide error wrapper (typically called by shared/bizerr.init).
// (注册全局错误包装器，通常由 shared/bizerr.init 调用。)
func SetWrapper(w Wrapper) {
	wrapperMu.Lock()
	wrapper = w
	wrapperMu.Unlock()
}

// Wrap passes err through the registered wrapper if present.
// (如已注册全局包装器则执行错误收敛。)
func Wrap(err error) error {
	if err == nil {
		return nil
	}
	wrapperMu.RLock()
	w := wrapper
	wrapperMu.RUnlock()
	if w == nil {
		return err
	}
	return w.Wrap(err)
}

type bizErrorPayload struct {
	Code              string `json:"code"`
	Message           string `json:"message"`
	RefCode           int64  `json:"ref_code"`
	RetryAfterSeconds int64  `json:"retry_after_seconds,omitempty"`
}

type apiErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

var codeToStatus = map[string]int{
	EInvalid:         http.StatusBadRequest,
	EUnauthorized:    http.StatusUnauthorized,
	EForbidden:       http.StatusForbidden,
	ENotFound:        http.StatusNotFound,
	EConflict:        http.StatusConflict,
	EGone:            http.StatusGone,
	ETooLarge:        http.StatusRequestEntityTooLarge,
	ETooManyRequests: http.StatusTooManyRequests,
	EInternal:        http.StatusInternalServerError,
	ENotImplemented:  http.StatusNotImplemented,
	EBadGateway:      http.StatusBadGateway,
	EUnavailable:     http.StatusServiceUnavailable,
}

func apiErrorStatus(ae *APIError) int {
	if ae.HTTPStatusCode > 0 {
		return ae.HTTPStatusCode
	}
	if status, ok := codeToStatus[ae.Code]; ok {
		return status
	}
	return http.StatusInternalServerError
}

// Err writes err as a JSON HTTP error response using sonic.ConfigStd.
// (使用 sonic.ConfigStd 将错误渲染为标准 JSON HTTP 响应。)
func Err(w http.ResponseWriter, r *http.Request, err error) {
	if err == nil || w == nil {
		return
	}
	ctx := context.Background()
	if r != nil {
		ctx = r.Context()
	}

	wrapped := Wrap(err)
	var be *BizError
	if errors.As(wrapped, &be) {
		localized := be.WithContext(ctx)
		code := EInvalid
		if localized.APIError != nil && localized.Code != "" {
			code = localized.Code
		}
		if localized.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.FormatInt(localized.RetryAfter, 10))
		}
		writeJSON(ctx, w, localized.StatusCode(), bizErrorPayload{
			Code:              code,
			Message:           localized.Localize(),
			RefCode:           localized.RefCode,
			RetryAfterSeconds: localized.RetryAfter,
		})
		return
	}

	var ae *APIError
	if errors.As(wrapped, &ae) {
		code := ae.Code
		if code == "" {
			code = EInternal
		}
		msg := ae.Message
		if msg == "" {
			msg = "internal error"
		}
		writeJSON(ctx, w, apiErrorStatus(ae), apiErrorPayload{
			Code:    code,
			Message: msg,
		})
		return
	}

	writeJSON(ctx, w, http.StatusInternalServerError, apiErrorPayload{
		Code:    EInternal,
		Message: "internal error",
	})
}

func writeJSON(ctx context.Context, w http.ResponseWriter, statusCode int, body any) {
	raw, err := sonic.ConfigStd.Marshal(body)
	if err != nil {
		logx.WithContext(ctx).Errorf("marshal error response: %v", err)
		raw = []byte(`{"code":"internal","message":"internal error"}`)
		statusCode = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", DefaultJSONContentType)
	w.WriteHeader(statusCode)
	if _, writeErr := w.Write(raw); writeErr != nil && !errors.Is(writeErr, http.ErrHandlerTimeout) {
		logx.WithContext(ctx).Errorf("write error response: %v", writeErr)
	}
}
