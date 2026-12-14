// Package bizerr holds every error the service returns to clients. Each error has a
// stable 6-digit refCode whose first 3 digits are the HTTP status, and a msgID
// "<class>.<name>" whose class becomes the response code and whose text comes from
// locale.<lang>.toml in the request's language
// (对客户端返回的全部错误。每个错误有稳定的 6 位 refCode，前 3 位是 HTTP 状态码；msgID 形如
// 「类别.名称」，类别就是响应里的 code，文案按请求语言取自 locale.<lang>.toml)
package bizerr

import (
	"context"
	"embed"
	stderrors "errors"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/text/language"
)

// BizError is the error type every client-facing error has (所有对外错误的类型)
type BizError = httperr.BizError

// Embed locales so error responses remain available without external files. (内嵌语言文件，避免部署时依赖外部文件。)
//
//go:embed locale.*.toml
var localeFS embed.FS

var bundle = i18n.NewBundle(language.Chinese)

func init() {
	bundle.RegisterUnmarshalFunc("toml", toml.Unmarshal)
	for _, f := range []string{"locale.zh.toml", "locale.en.toml"} {
		if _, err := bundle.LoadMessageFileFS(localeFS, f); err != nil {
			panic(err)
		}
	}
	httperr.SetWrapper(wrapper{})
}

func newErr(code int64, msgID string) *BizError { return newErrData(code, msgID, nil) }

// newErrData builds an error whose text is a template filled with data, e.g. "最多 {{.Max}} 个"
// (文案是模板、用 data 填充的错误，如「最多 {{.Max}} 个」)
func newErrData(code int64, msgID string, data any, extraOpts ...httperr.Option) *BizError {
	opts := make([]httperr.Option, 0, 2+len(extraOpts))
	opts = append(
		opts,
		httperr.WithECode(messageClass(msgID)),
		httperr.WithStatusCode(httpStatus(code)),
	)
	opts = append(opts, extraOpts...)
	return httperr.NewBizError2(
		code,
		msgID,
		func(ctx context.Context, id string) string { return localize(ctx, id, data) },
		opts...,
	)
}

// InvalidField returns a 400 naming the request field (its JSON / form / path name) that
// failed, so the caller can fix it without reading server logs
// (返回指明出错请求字段的 400，字段用 JSON / 表单 / 路径里的名字，调用方不看服务端日志也能改)
func InvalidField(field string) *BizError {
	return newErrData(RCFieldInvalid, "invalid.field_invalid", map[string]string{"Field": field})
}

// InvalidFieldTooLong returns a 400 naming the text field and its limit, so a caller that went over a max length
// sees how many characters are allowed instead of a bare "invalid parameter"
// (返回指明文字字段和长度上限的 400，调用方超长时能看到允许多少字符，而不是笼统的「请求参数错误」)
func InvalidFieldTooLong(field, max string) *BizError {
	return newErrData(RCFieldTooLong, "invalid.field_too_long", map[string]string{"Field": field, "Max": max})
}

// PublicRecheckCooldownAfter returns a 429001 error localized with the remaining cooldown seconds.
// errors.Is(err, bizerr.PublicRecheckCooldown) remains true because RefCode and RefMsgId match.
// (返回携带剩余冷却秒数的 429001 复测冷却错误；因 RefCode 与 RefMsgId 一致，errors.Is 仍匹配 PublicRecheckCooldown。)
func PublicRecheckCooldownAfter(retryAfterSeconds int64) *BizError {
	if retryAfterSeconds <= 0 {
		return PublicRecheckCooldown
	}
	return newErrData(
		RCPublicRecheckCooldown,
		"too_many_requests.public_recheck_cooldown",
		map[string]int64{"RetryAfter": retryAfterSeconds},
		httperr.WithRetryAfter(retryAfterSeconds),
	)
}

// SiteProbeCooldownAfter returns a 429002 error localized with the remaining per-site manual probe cooldown seconds.
// (返回携带剩余冷却秒数的 429002 手动探测冷却错误。)
func SiteProbeCooldownAfter(retryAfterSeconds int64) *BizError {
	if retryAfterSeconds <= 0 {
		return SiteProbeCooldown
	}
	return newErrData(
		RCSiteProbeCooldown,
		"too_many_requests.site_probe_cooldown",
		map[string]int64{"RetryAfter": retryAfterSeconds},
		httperr.WithRetryAfter(retryAfterSeconds),
	)
}

// SiteQuotaExceededWithLimit returns a 403008 error localized with the configured per-user followed site quota.
// (返回携带单账号最大关注站点数上限的 403008 配额超限错误。)
func SiteQuotaExceededWithLimit(max int) *BizError {
	if max <= 0 {
		return SiteQuotaExceeded
	}
	return newErrData(RCSiteQuotaExceeded, "forbidden.site_quota_exceeded", map[string]int{"Max": max})
}

// ChannelQuotaExceededWithLimit returns a 403009 error localized with the configured per-user alert channel quota.
// (返回携带单账号最大报警渠道数上限的 403009 配额超限错误。)
func ChannelQuotaExceededWithLimit(max int) *BizError {
	if max <= 0 {
		return ChannelQuotaExceeded
	}
	return newErrData(RCChannelQuotaExceeded, "forbidden.channel_quota_exceeded", map[string]int{"Max": max})
}

// parseField pulls the field name out of go-zero's request mapping errors. mapping
// returns untyped fmt errors ("field \"x\" is not set", "type mismatch for field \"x\"",
// "\"x\" is not set"), so the message text is the only source; the character class keeps
// anything but a plain field path out of the client message
// (从 go-zero 请求映射错误里取字段名。mapping 只返回无类型的 fmt 错误，只能读消息文本；
// 字符集限制保证只有普通字段路径会进入返回给客户端的文案)
var parseField = regexp.MustCompile(`(?:^|field )"([A-Za-z0-9_.\[\]-]{1,64})"`)

// ParseError maps a request parse / validation error to what the client sees: a business
// error (the request validator already names the field) passes through, a go-zero mapping
// error becomes InvalidField when it names a field, anything else the plain Invalid
// (把请求解析 / 校验错误转成客户端看到的错误：业务错误（请求校验器已带字段名）原样返回，
// go-zero 映射错误里有字段名时变成 InvalidField，其余返回普通的 Invalid)
func ParseError(err error) *BizError {
	// errors.As also walks the validator's errors.Join of the field error and the raw one,
	// so the handler log keeps the failed rule (errors.As 也会遍历请求校验器 errors.Join 出来的字段错误和原始错误，handler 日志里仍有具体规则)
	var be *BizError
	if stderrors.As(err, &be) {
		return be
	}
	if err != nil {
		if m := parseField.FindStringSubmatch(err.Error()); m != nil {
			return InvalidField(m[1])
		}
	}
	return Invalid
}

func messageClass(msgID string) string {
	class, _, _ := strings.Cut(msgID, ".")
	return class
}

func httpStatus(code int64) int { return int(code / 1000) }

// localize renders msgID in the ctx language; a missing message falls back to the id
// itself and is logged, since the client would otherwise see an empty message
// (按 ctx 的语言渲染文案；缺文案时退回 msgID 本身并记日志，否则客户端看到的是空消息)
func localize(ctx context.Context, msgID string, data any) string {
	if ctx == nil {
		ctx = context.Background()
	}
	msg, err := i18n.NewLocalizer(bundle, string(LangFrom(ctx))).Localize(&i18n.LocalizeConfig{
		MessageID:    msgID,
		TemplateData: data,
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("localize %s: %v", msgID, err)
		return msgID
	}
	return msg
}

// wrapper lets BizError and APIError through and turns anything else into Internal, so
// a driver or upstream error never reaches the client
// (BizError、APIError 原样放行，其他一律变成 Internal，驱动和上游错误不会到客户端)
type wrapper struct{}

// Wrap unwraps to the business error a service wrapped with %w: matching only the
// concrete type turned every "...: %w"-wrapped rejection into a silent 500. Anything else
// still becomes Internal, and is logged here as a last resort because the boundary that
// should have logged it did not
// (Wrap 解包出 service 用 %w 包过的业务错误：只按具体类型匹配时，所有包过一层的业务拒绝都变成无日志的 500。
// 其他错误仍变成 Internal，并在这里兜底记一条日志，因为本该记日志的边界层漏记了)
func (wrapper) Wrap(err error) error {
	var be *httperr.BizError
	if stderrors.As(err, &be) {
		return be
	}
	var ae *httperr.APIError
	if stderrors.As(err, &ae) {
		return ae
	}
	// No request context reaches the wrapper, so this line cannot carry the trace id
	// (wrapper 拿不到请求 ctx，这一行带不上 trace id)
	logx.Errorf("unhandled error reached response: %v", err)
	return Internal
}
