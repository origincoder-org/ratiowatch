package domain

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

// Pick returns en for English and zh for everything else, so unknown or empty
// languages fall back to Chinese (英文返回 en，其余一律返回 zh：未知或空语言回退中文)
func (l ResponseLanguage) Pick(zh, en string) string {
	if l == ResponseEnglish {
		return en
	}
	return zh
}
