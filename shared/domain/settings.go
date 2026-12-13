package domain

// SettingType is how a system setting value is parsed and rendered. Not stored (the
// catalog lives in code), but its String is the "type" the settings page renders by
// (系统设置值的解析和渲染方式。不入库（字段清单在代码里），但 String 是设置页据以渲染的 type)
type SettingType int16

// SettingString and its siblings are the setting value types; String is what the settings page renders by, so names never change (系统设置值类型；String 是设置页渲染依据，名称不改)
const (
	SettingString SettingType = 10 // Free text (文本)
	SettingInt    SettingType = 20 // Non-negative integer (非负整数)
	SettingBool   SettingType = 30 // "true" or "false" (布尔)
	SettingJSON   SettingType = 40 // A JSON document (JSON 文本)
)

// Valid reports whether the type is recognized (判断类型是否有效)
func (t SettingType) Valid() bool { return t.String() != "unknown" }

// String returns the stable API name (返回对外稳定名称)
func (t SettingType) String() string {
	switch t {
	case SettingString:
		return "string"
	case SettingInt:
		return "int"
	case SettingBool:
		return "bool"
	case SettingJSON:
		return "json"
	default:
		return "unknown"
	}
}
