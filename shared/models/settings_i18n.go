package models

import (
	"errors"
	"fmt"

	"github.com/origincoder-org/ratiowatch/shared/domain"
)

// settingReason is a validation reason carrying both Chinese and English messages;
// Error stays Chinese so logs and callers read the same text
// (设置校验原因，带中英两种文案；Error 仍返回中文，日志和调用方看到的文字不变)
type settingReason struct {
	zh string
	en string
}

// Error returns the Chinese reason (返回中文原因)
func (r settingReason) Error() string { return r.zh }

// FormatSettingReason renders a setting validation error in the caller's language
// (按调用方语言渲染设置校验失败原因)
func FormatSettingReason(err error, lang domain.ResponseLanguage) string {
	if err == nil {
		return ""
	}
	var sr settingReason
	if errors.As(err, &sr) {
		return lang.Pick(sr.zh, sr.en)
	}
	return err.Error()
}

// reasonf formats the same arguments into both languages (用同一组参数格式化中英文)
func reasonf(zh, en string, args ...any) error {
	return settingReason{
		zh: fmt.Sprintf(zh, args...),
		en: fmt.Sprintf(en, args...),
	}
}
