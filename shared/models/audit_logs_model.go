package models

import (
	"context"

	"github.com/bytedance/sonic"
	"gorm.io/gorm"
)

var _ AuditLogsModel = (*customAuditLogsModel)(nil)

type (
	// AuditLogsModel defines append-only persistence for audit_logs
	// (audit_logs 永久只追加审计日志数据访问接口)
	AuditLogsModel interface {
		auditLogsModel
		RecordTx(ctx context.Context, entry AuditLogEntry) error
	}

	customAuditLogsModel struct {
		*defaultAuditLogsModel
	}

	// AuditLogEntry holds sanitized metadata for a single transactional audit record
	// (单条事务审计记录的脱敏元数据)
	AuditLogEntry struct {
		RequestID  string
		ActorID    string
		Action     string
		TargetType string
		TargetID   string
		Reason     string
		Detail     any
	}
)

// NewAuditLogsModel returns a model for audit_logs (返回 audit_logs 数据访问模型)
func NewAuditLogsModel(conn *gorm.DB) AuditLogsModel {
	return &customAuditLogsModel{
		defaultAuditLogsModel: newAuditLogsModel(conn),
	}
}

// RecordTx appends a single audit entry on the model's DB/tx handle; detail must never contain secrets
// (在当前事务连接上追加一条审计记录；detail 严禁包含密钥或明文凭据)
func (m *customAuditLogsModel) RecordTx(ctx context.Context, entry AuditLogEntry) error {
	detailJSON := "{}"
	if entry.Detail != nil {
		raw, err := sonic.ConfigStd.MarshalToString(entry.Detail)
		if err != nil {
			return err
		}
		detailJSON = raw
	}
	return m.InsertOne(ctx, &AuditLogs{
		RequestId:  entry.RequestID,
		ActorId:    entry.ActorID,
		Action:     entry.Action,
		TargetType: entry.TargetType,
		TargetId:   entry.TargetID,
		Reason:     entry.Reason,
		DetailJson: detailJSON,
	})
}
