package probe

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	xproxy "golang.org/x/net/proxy"
)

// ProxySettings aliases models.ProxySettings so probe, notifier, and turnstile share one runtime settings type
// (复用 models.ProxySettings，确保探测、告警与人机验签共享同一出站代理运行参数类型)
type ProxySettings = models.ProxySettings

// ValidateProxyURL delegates outbound proxy URL validation to models.ValidateProxyURL
// (委托 models.ValidateProxyURL 校验出站代理地址，保持单一规则来源)
func ValidateProxyURL(raw string) error {
	return models.ValidateProxyURL(raw)
}

// MaskProxyURL delegates outbound proxy URL redaction to models.MaskProxyURL
// (委托 models.MaskProxyURL 对代理地址做统一脱敏)
func MaskProxyURL(raw string) string {
	return models.MaskProxyURL(raw)
}

// ProxySettingsProvider supplies global outbound proxy settings (提供全局出站代理配置的回调)
type ProxySettingsProvider func() ProxySettings

// ResolveProxy decides whether an upstream probe must route through the global outbound proxy.
// Unknown enum values fail closed with bizerr.ProxyModeInvalid; ProxyModeProxy without an active
// global proxy fails closed with bizerr.ProxyNotConfigured.
// (按单站代理模式与全局代理设置决定探测是否走代理；未知枚举或未配置全局代理时强制走拒绝侧。)
func ResolveProxy(mode domain.ProxyMode, cfg ProxySettings) (bool, error) {
	switch mode {
	case domain.ProxyModeDirect:
		return false, nil
	case domain.ProxyModeProxy:
		if !cfg.Configured() {
			return false, fmt.Errorf("%w: global outbound proxy is not configured", bizerr.ProxyNotConfigured)
		}
		return true, nil
	case domain.ProxyModeAuto:
		return cfg.Configured() && cfg.ForProbe, nil
	default:
		return false, fmt.Errorf("%w: unsupported proxy mode %d", bizerr.ProxyModeInvalid, mode)
	}
}

// ProxyTransportPool caches and reuses one *http.Transport per sha256(proxyURL),
// rebuilding and closing idle connections of the previous transport whenever the URL changes.
// Shared by probe and notifier services so proxy connection pooling and scrubbing stay consistent.
// (按 sha256(proxyURL) 缓存复用代理 http.Transport；代理地址变更时热重建并关闭旧连接池空闲连接。)
type ProxyTransportPool struct {
	mu       sync.Mutex
	dialer   *net.Dialer
	curHash  [sha256.Size]byte
	curTrans *http.Transport
}

// NewProxyTransportPool constructs a pool backed by dialer (or sensible defaults when nil)
// (构造代理传输连接池；dialer 为空时采用默认超时与保活参数)
func NewProxyTransportPool(dialer *net.Dialer) *ProxyTransportPool {
	if dialer == nil {
		dialer = &net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}
	}
	return &ProxyTransportPool{dialer: dialer}
}

// Transport returns a reusable *http.Transport configured for proxyURL (http, https, socks5, socks5h).
// Proxy URLs are validated strictly and never echoed in errors.
// (按代理地址返回可复用的 http.Transport，支持 http/https/socks5/socks5h；错误信息绝不回显代理地址。)
func (p *ProxyTransportPool) Transport(proxyURL string) (*http.Transport, error) {
	raw := strings.TrimSpace(proxyURL)
	if err := ValidateProxyURL(raw); err != nil {
		return nil, fmt.Errorf("invalid outbound proxy configuration")
	}
	hash := sha256.Sum256([]byte(raw))

	p.mu.Lock()
	if p.curTrans != nil && p.curHash == hash {
		tr := p.curTrans
		p.mu.Unlock()
		return tr, nil
	}
	p.mu.Unlock()

	built, err := p.buildTransport(raw)
	if err != nil {
		return nil, err
	}

	var prev *http.Transport
	p.mu.Lock()
	if p.curTrans != nil && p.curHash == hash {
		// Another goroutine raced and built the same transport first (并发构建去重)
		tr := p.curTrans
		p.mu.Unlock()
		built.CloseIdleConnections()
		return tr, nil
	}
	prev = p.curTrans
	p.curHash = hash
	p.curTrans = built
	p.mu.Unlock()

	if prev != nil {
		prev.CloseIdleConnections()
	}
	return built, nil
}

// Close closes idle connections on the cached proxy transport, if any (关闭当前缓存代理传输层的空闲连接)
func (p *ProxyTransportPool) Close() {
	p.mu.Lock()
	prev := p.curTrans
	p.curTrans = nil
	p.curHash = [sha256.Size]byte{}
	p.mu.Unlock()
	if prev != nil {
		prev.CloseIdleConnections()
	}
}

func (p *ProxyTransportPool) buildTransport(raw string) (*http.Transport, error) {
	u, err := url.Parse(raw)
	if err != nil || u == nil {
		return nil, errors.New("parse outbound proxy configuration failed")
	}
	scheme := strings.ToLower(u.Scheme)
	u.Scheme = scheme

	switch scheme {
	case "http", "https":
		return &http.Transport{
			Proxy:                 http.ProxyURL(u),
			DialContext:           p.dialer.DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          32,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: time.Second,
		}, nil
	case "socks5", "socks5h":
		d, err := xproxy.FromURL(u, p.dialer)
		if err != nil {
			return nil, fmt.Errorf("build socks5 proxy dialer (%s): %s", MaskProxyURL(raw), ScrubProxyURL(err.Error(), raw))
		}
		cd, ok := d.(xproxy.ContextDialer)
		if !ok {
			return nil, errors.New("socks5 proxy dialer does not support context")
		}
		return &http.Transport{
			Proxy:                 nil, // Never mix ambient proxy env with explicit SOCKS5 dialer (避免混用环境代理)
			DialContext:           cd.DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          32,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: time.Second,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported outbound proxy scheme %q", scheme)
	}
}

// ScrubProxyURL removes the raw proxy URL, credentials, host:port, and hostname from msg,
// replacing full proxy URLs with MaskProxyURL(proxyURL) and raw endpoint fragments with "***"
// so proxy secrets and addresses never leak into logs, database summaries, or client errors.
// (使用 MaskProxyURL 与凭据/主机端口脱敏规则彻底清除错误信息中的代理地址与账号密码。)
func ScrubProxyURL(msg, proxyURL string) string {
	if msg == "" || strings.TrimSpace(proxyURL) == "" {
		return msg
	}
	raw := strings.TrimSpace(proxyURL)
	masked := MaskProxyURL(raw)
	out := strings.ReplaceAll(msg, raw, masked)

	u, err := url.Parse(raw)
	if err != nil || u == nil {
		return out
	}
	if redacted := u.Redacted(); redacted != "" {
		out = strings.ReplaceAll(out, redacted, masked)
	}
	if u.User != nil {
		if userInfo := u.User.String(); userInfo != "" {
			out = strings.ReplaceAll(out, userInfo+"@"+u.Host, "***")
			out = strings.ReplaceAll(out, userInfo+"@", "***@")
			out = strings.ReplaceAll(out, userInfo, "***")
		}
		if pass, ok := u.User.Password(); ok && pass != "" {
			if escaped := url.QueryEscape(pass); escaped != "" && escaped != pass {
				out = strings.ReplaceAll(out, escaped, "***")
			}
			out = strings.ReplaceAll(out, pass, "***")
		}
		if user := u.User.Username(); user != "" {
			out = strings.ReplaceAll(out, user+":", "***:")
			out = strings.ReplaceAll(out, user+"@", "***@")
			if len(user) >= 3 {
				out = strings.ReplaceAll(out, user, "***")
			}
		}
	}
	if u.Host != "" {
		out = strings.ReplaceAll(out, u.Host, "***")
	}
	if host := u.Hostname(); len(host) >= 3 {
		out = strings.ReplaceAll(out, host, "***")
	}
	return out
}

// ClassifyProxyTransportError maps proxied transport/proxy-layer failures to a coarse-grained
// user-safe summary so resolved internal proxy IPs/ports (e.g. 192.168.x.x:7890, 172.18.x.x:7890)
// and credentials never leak into user-visible errors or persisted summaries.
// (将经代理发起的传输层/代理层错误统一映射为粗粒度安全分类摘要，彻底杜绝解析后的内网 IP、端口或凭据外泄。)
func ClassifyProxyTransportError(err error) string {
	if err == nil {
		return ""
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		err = ue.Err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "outbound proxy timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "outbound request canceled"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "outbound proxy timeout"
	}

	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "timeout") ||
		strings.Contains(lower, "timed out") ||
		strings.Contains(lower, "deadline exceeded") {
		return "outbound proxy timeout"
	}
	if strings.Contains(lower, "proxy authentication") ||
		strings.Contains(lower, "authentication failed") ||
		strings.Contains(lower, "407") {
		return "outbound proxy authentication failed"
	}

	var (
		tlsRecErr tls.RecordHeaderError
		x509Auth  x509.UnknownAuthorityError
		x509Host  x509.HostnameError
		x509Inv   x509.CertificateInvalidError
	)
	if errors.As(err, &tlsRecErr) ||
		errors.As(err, &x509Auth) ||
		errors.As(err, &x509Host) ||
		errors.As(err, &x509Inv) ||
		strings.Contains(lower, "tls:") ||
		strings.Contains(lower, "x509:") ||
		strings.Contains(lower, "certificate") {
		return "outbound proxy tls handshake failed"
	}

	var (
		opErr  *net.OpError
		dnsErr *net.DNSError
	)
	if errors.As(err, &opErr) ||
		errors.As(err, &dnsErr) ||
		strings.Contains(lower, "proxyconnect") ||
		strings.Contains(lower, "socks") ||
		strings.Contains(lower, "connection refused") ||
		strings.Contains(lower, "connection reset") ||
		strings.Contains(lower, "no route to host") ||
		strings.Contains(lower, "network is unreachable") ||
		strings.Contains(lower, "broken pipe") ||
		strings.Contains(lower, "dial ") ||
		strings.Contains(lower, "eof") {
		return "outbound proxy connection failed"
	}

	return "outbound request via proxy failed"
}
