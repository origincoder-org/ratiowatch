// Package probe fetches public group-ratio endpoints for sub2api and newapi relays under
// strict SSRF guards, redirect restrictions, body size limits, and single-boundary micro-ratio parsing.
// (负责在严格 SSRF 防护、重定向限制、响应体上限与单次微倍率解析边界下，拉取 sub2api 与 newapi 中转站公开倍率接口。)
package probe
