// Package scheduler periodically probes active monitored sites based on probe configuration,
// coordinating multi-instance execution with per-site Redis distributed locks and graceful shutdown.
// (按探测配置周期性轮询活跃监控站点，使用单站 Redis 分布式锁防多实例重入，并支持优雅退出。)
package scheduler
