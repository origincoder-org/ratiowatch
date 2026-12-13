// Package models contains GORM data models and custom queries (<table>_model_gen.go, <table>_model.go);
// doc.go, vars.go, and schema.go are hand-written. Structs in _gen.go define the schema CreateTable
// builds: GORM tags (type where Go's default differs from the column, not null, default, index, comment),
// domain types on enum columns, and pointers for nullable columns.
// Custom queries live in <table>_model.go. Models make no business decisions and never open their own
// transaction.
// (本包包含 GORM 数据模型与自定义查询方法，doc.go、vars.go 与 schema.go 为手写。_gen.go 中的结构体
// 定义了 CreateTable 建出的表结构：GORM 标签（Go 默认类型和列不同时写类型、非空、默认值、索引、中文说明）、
// 状态列用 domain 类型、可空列用指针。自定义查询写在 <table>_model.go，model 不做业务判断，不自己开事务)
package models
