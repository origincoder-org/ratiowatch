package models

import (
	"context"

	"github.com/bytedance/sonic"
	"gorm.io/gorm"
)

var _ SettingsLogsModel = (*customSettingsLogsModel)(nil)

type (
	// SettingsLogsModel defines append-only persistence for settings_logs
	// (settings_logs 永久只追加设置变更日志数据访问接口)
	SettingsLogsModel interface {
		settingsLogsModel
		RecordChange(ctx context.Context, requestID, operatorID, groupName string, changedKeys []string) error
	}

	customSettingsLogsModel struct {
		*defaultSettingsLogsModel
	}
)

// NewSettingsLogsModel returns a model for settings_logs (返回 settings_logs 数据访问模型)
func NewSettingsLogsModel(conn *gorm.DB) SettingsLogsModel {
	return &customSettingsLogsModel{
		defaultSettingsLogsModel: newSettingsLogsModel(conn),
	}
}

// RecordChange appends a settings change audit row storing only key names (never secret values)
// (记录系统设置热变更日志，只存变更键名，严禁写入任何密钥或明文值)
func (m *customSettingsLogsModel) RecordChange(ctx context.Context, requestID, operatorID, groupName string, changedKeys []string) error {
	if changedKeys == nil {
		changedKeys = []string{}
	}
	raw, err := sonic.ConfigStd.MarshalToString(changedKeys)
	if err != nil {
		return err
	}
	return m.InsertOne(ctx, &SettingsLogs{
		RequestId:   requestID,
		OperatorId:  operatorID,
		GroupName:   groupName,
		ChangedKeys: raw,
	})
}
