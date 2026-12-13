// Package publicscheduler runs low-frequency background probing exclusively for active
// public observation pool sites (public_sites.status = 10). It is strictly decoupled from
// the 5-minute private monitor scheduler, uses independent Redis lock keys (rw:public:probe:<id>),
// and never triggers personal user alert channels.
// (公开观察池独立低频巡检调度器：默认每 6 小时仅扫 public_sites.status=10，使用独立锁键 rw:public:probe:<id>，绝不触碰私域告警渠道。)
package publicscheduler
