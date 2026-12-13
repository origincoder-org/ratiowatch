// Package turnstile verifies Cloudflare Turnstile human-verification tokens with fail-closed semantics,
// bounded timeouts, optional global proxy reuse, and strict secret/token scrubbing.
// (实现 Cloudflare Turnstile 服务端验签：走拒绝侧、独立超时、可选复用全局代理连接池，严防密钥与令牌泄漏。)
package turnstile
