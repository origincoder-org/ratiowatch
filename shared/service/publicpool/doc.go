// Package publicpool manages the isolated public relay observation pool, shareable no-key ratio
// snapshots, daily objective change tracking, monthly observation reports, appeals, and admin
// pool operations. Private user tables (monitored_sites, followed_groups, daily_group_ratios,
// alert_events) are never read or exposed by this package.
// (公开观察池领域服务：负责免 Key 公开快照、单站客观倍率档案、日级留痕与 30 天指标聚合、月度报告、申诉处理与管理员后台操作；严禁读写任何私域监控表。)
package publicpool
