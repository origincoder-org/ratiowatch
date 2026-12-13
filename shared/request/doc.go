// Package request is the only home for per-request ctx values: what the request is
// (Info), who is making it (Actor), its id and its idempotency key. No other package
// defines ctx keys for these
// (请求级 ctx 值的唯一归属：请求本身的信息 Info、发起人 Actor、请求 ID 和幂等键；其他包不再为这些定义 ctx key)
package request
