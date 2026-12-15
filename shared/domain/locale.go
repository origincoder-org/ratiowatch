package domain

import "strings"

// ResponseLanguage selects the language of human-readable text in API responses, from the
// request's Accept-Language (接口返回的人读文案语言，按请求的 Accept-Language 取)
type ResponseLanguage string

const (
	// ResponseChinese is the default response language (默认返回中文)
	ResponseChinese ResponseLanguage = "zh" // Chinese (中文)
	ResponseEnglish ResponseLanguage = "en" // English (英文)
)

// Valid rejects unknown response languages (拒绝未知响应语言)
func (l ResponseLanguage) Valid() bool { return l == ResponseChinese || l == ResponseEnglish }

// ParseResponseLanguage strictly parses a language code ("zh" or "en") and rejects unknown inputs
// (严格解析语言代码，仅接受 zh 或 en，其余一律拒绝)
func ParseResponseLanguage(raw string) (ResponseLanguage, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(ResponseChinese):
		return ResponseChinese, true
	case string(ResponseEnglish):
		return ResponseEnglish, true
	default:
		return "", false
	}
}

// NormalizeResponseLanguage normalizes a persisted or user-supplied language code, safely falling back
// to Chinese for empty or unknown values (规范化通知或展示语言代码，空值或未知值一律安全回退中文)
func NormalizeResponseLanguage(raw string) ResponseLanguage {
	if lang, ok := ParseResponseLanguage(raw); ok {
		return lang
	}
	return ResponseChinese
}

// Pick returns en for English and zh for everything else, so unknown or empty
// languages fall back to Chinese (英文返回 en，其余一律返回 zh：未知或空语言回退中文)
func (l ResponseLanguage) Pick(zh, en string) string {
	if l == ResponseEnglish {
		return en
	}
	return zh
}
