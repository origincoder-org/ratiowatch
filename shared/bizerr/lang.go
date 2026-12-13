package bizerr

import (
	"context"
	"strings"

	"github.com/origincoder-org/ratiowatch/shared/domain"
)

// Lang is a response language (响应语言)
type Lang = domain.ResponseLanguage

// Response languages; anything not English falls back to Chinese (响应语言；非英文一律回退中文)
const (
	LangZh Lang = domain.ResponseChinese // Default (默认)
	// LangEn is chosen only for an en* Accept-Language (只有 Accept-Language 以 en 开头时才用英文)
	LangEn Lang = domain.ResponseEnglish
)

type langKey struct{}

// SetLang stores the response language in ctx (把响应语言写进 ctx)
func SetLang(ctx context.Context, l Lang) context.Context {
	return context.WithValue(ctx, langKey{}, l)
}

// LangFrom returns the ctx language, Chinese when unset; services, logic and dto use it to pick
// human-readable text (取 ctx 的语言，没设为中文；service、logic、dto 用它选人读文案)
func LangFrom(ctx context.Context) Lang {
	if ctx == nil {
		return LangZh
	}
	if l, ok := ctx.Value(langKey{}).(Lang); ok && l != "" {
		return l
	}
	return LangZh
}

// LangFromAcceptLanguage maps an Accept-Language header: en* is English, everything
// else Chinese (解析 Accept-Language：en 开头为英文，其余一律中文)
func LangFromAcceptLanguage(h string) Lang {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(h)), "en") {
		return LangEn
	}
	return LangZh
}
