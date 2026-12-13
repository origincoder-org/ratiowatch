package models

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ SettingsModel = (*customSettingsModel)(nil)

type (
	// SettingsModel is an interface to be customized, add more methods here,
	// and implement the added methods in customSettingsModel (SettingsModel 是可扩展的数据访问接口，新增方法需由 customSettingsModel 实现)
	SettingsModel interface {
		settingsModel
		All(ctx context.Context) ([]Settings, error)
		FindByIDs(ctx context.Context, ids []string) ([]Settings, error)
		Upsert(ctx context.Context, rows []*Settings) error
	}

	customSettingsModel struct {
		*defaultSettingsModel
	}
)

// NewSettingsModel returns a model for the database table (返回该表的数据访问模型)
func NewSettingsModel(conn *gorm.DB) SettingsModel {
	return &customSettingsModel{
		defaultSettingsModel: newSettingsModel(conn),
	}
}

// All returns every live setting row (返回全部未删除的设置行)
func (m *customSettingsModel) All(ctx context.Context) ([]Settings, error) {
	var rows []Settings
	err := m.conn.WithContext(ctx).Order("id").Find(&rows).Error
	return rows, err
}

// FindByIDs returns the live rows among ids (返回 ids 中未删除的行)
func (m *customSettingsModel) FindByIDs(ctx context.Context, ids []string) ([]Settings, error) {
	var rows []Settings
	if len(ids) == 0 {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).Where("id IN ?", ids).Order("id").Find(&rows).Error
	return rows, err
}

// Upsert writes value and secret by id. The id is the primary key, so a soft-deleted row
// would block a plain insert forever; the upsert revives it instead
// (按 id 写入 value 和 secret。id 是主键，软删除的行会永远挡住普通插入，所以改为 upsert 并复活该行)
func (m *customSettingsModel) Upsert(ctx context.Context, rows []*Settings) error {
	if len(rows) == 0 {
		return nil
	}
	return m.conn.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"value":      gorm.Expr("excluded.value"),
				"secret":     gorm.Expr("excluded.secret"),
				"updated_at": gorm.Expr("now()"),
				"deleted_at": nil,
			}),
		}).
		Create(rows).Error
}
