package models

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// ErrConflict reports a conditional update that matched no row: someone else changed the
// row first, or the precondition no longer holds (条件更新没有命中任何行：被别人抢先改了，或前提已不成立)
var ErrConflict = errors.New("models: conditional update matched no row")

// ErrAlreadyExists reports that a live (non-deleted) row already holds the unique business key
// (存在未软删的活跃行已占用同一业务唯一键)
var ErrAlreadyExists = errors.New("models: active row already exists")

// first runs q and returns its only row, or (nil, nil) when there is none, so every
// FindXxx follows the "not found is (nil, nil)" rule
// (执行查询取一行，没有就返回 nil, nil，让所有 FindXxx 都遵守「找不到返回 nil, nil」)
func first[T any](q *gorm.DB) (*T, error) {
	var v T
	err := q.Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// affected turns a conditional update that matched no row into ErrConflict
// (条件更新没有命中任何行时返回 ErrConflict)
func affected(res *gorm.DB) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrConflict
	}
	return nil
}

// IsDuplicate reports a unique-constraint violation, i.e. another writer already holds the
// key (判断是否违反唯一约束，即别的写入者已经占了这个键)
func IsDuplicate(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}
