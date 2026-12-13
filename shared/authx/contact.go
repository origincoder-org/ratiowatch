package authx

import (
	"net/mail"
	"strings"
)

// NormalizeEmail returns the lowercase address; display-name forms and anything longer than
// 128 bytes are refused (返回小写邮箱；带显示名的写法和超过 128 字节的一律拒绝)
func NormalizeEmail(s string) (string, bool) {
	s = strings.TrimSpace(s)
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 128 {
		return "", false
	}
	return strings.ToLower(s), true
}

// MaskEmail keeps the first character and the domain for display and logs (展示和日志里只留首字符和域名)
func MaskEmail(e string) string {
	at := strings.LastIndexByte(e, '@')
	if at < 1 {
		return "****"
	}
	return e[:1] + "***" + e[at:]
}
