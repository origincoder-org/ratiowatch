package probe

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
)

// blockedPrefixes holds additional non-public CIDRs beyond netip.Addr helper methods.
// Note: 198.18.0.0/15 (RFC 2544) and 2001:2::/48 (RFC 5180) are intentionally NOT blocked here because
// macOS/Linux TUN Fake-IP proxies (Clash/mihomo/Surge) transparently map public domains into these ranges;
// bare IP literals are already rejected by domain.NormalizeHost, and HTTPS TLS still verifies the target hostname.
// (补充 netip.Addr 标准方法之外的非公网/保留网段；刻意放行 198.18.0.0/15 与 2001:2::/48，因为 macOS/Linux
// 的 Clash/mihomo/Surge TUN Fake-IP 会将公网域名透明映射到这两段，裸 IP 入口已由 domain.NormalizeHost 拦截，
// 且 HTTPS TLS 证书校验仍验证目标公网域名。)
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // RFC 1122 "this" network (本网络)
	netip.MustParsePrefix("100.64.0.0/10"),   // RFC 6598 CGNAT & cloud metadata e.g. 100.100.100.200 (运营商级 NAT 及阿里云元数据)
	netip.MustParsePrefix("192.0.0.0/24"),    // RFC 6890 IETF protocol assignments (IETF 协议保留)
	netip.MustParsePrefix("192.0.2.0/24"),    // RFC 5737 TEST-NET-1 (文档测试网段 1)
	netip.MustParsePrefix("198.51.100.0/24"), // RFC 5737 TEST-NET-2 (文档测试网段 2)
	netip.MustParsePrefix("203.0.113.0/24"),  // RFC 5737 TEST-NET-3 (文档测试网段 3)
	netip.MustParsePrefix("240.0.0.0/4"),     // RFC 1112 reserved & broadcast (保留及广播网段)
	netip.MustParsePrefix("::/96"),           // RFC 4291 deprecated IPv4-compatible IPv6 e.g. ::127.0.0.1 (废弃 IPv4 兼容 IPv6 前缀)
	netip.MustParsePrefix("64:ff9b::/96"),    // RFC 6052 IPv4/IPv6 translation (NAT64 转换前缀)
	netip.MustParsePrefix("64:ff9b:1::/48"),  // RFC 8215 local-use IPv4/IPv6 translation (本地 NAT64 前缀)
	netip.MustParsePrefix("100::/64"),        // RFC 6666 discard-only (丢弃前缀)
	netip.MustParsePrefix("2001::/32"),       // RFC 4380 Teredo tunneling (Teredo 隧道前缀)
	netip.MustParsePrefix("2001:10::/28"),    // RFC 4843 ORCHID (保留实验前缀)
	netip.MustParsePrefix("2001:db8::/32"),   // RFC 3849 documentation (文档示例前缀)
	netip.MustParsePrefix("2002::/16"),       // RFC 3056 6to4 tunneling (6to4 隧道前缀，可嵌入内网 IPv4)
	netip.MustParsePrefix("fec0::/10"),       // RFC 3879 deprecated site-local (废弃站点本地前缀)
}

// IsBlockedIP reports whether ip points to loopback, private, link-local, unspecified,
// multicast, or reserved address space that outbound HTTP requests must never reach
// (判断 IP 是否属于回环、私有内网、链路本地、未指定、多播或保留地址，命中一律拒绝以防 SSRF)
func IsBlockedIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return true
	}
	ip = ip.Unmap()
	if ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() {
		return true
	}
	for _, prefix := range blockedPrefixes {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

type ipLookupFunc func(ctx context.Context, host string) ([]net.IPAddr, error)

// SafeDialContext returns an SSRF-hardened DialContext shared by outbound probe and webhook HTTP clients.
// It resolves every target IP, checks all Unmap()'d addresses with IsBlockedIP (rejecting on any hit),
// and dials verified IP literals sequentially until one succeeds to support dual-stack fallback.
// (返回供探测与 Webhook 共用的 SSRF 安全拨号器：解析全部目标 IP 并逐一 Unmap 后校验，任一命中非公网段即拒，
// 全部通过后按顺序尝试拨号以支持双栈回退。)
func SafeDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return safeDialContext(net.DefaultResolver.LookupIPAddr, dialer)
}

func safeDialContext(lookup ipLookupFunc, dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if lookup == nil {
		lookup = net.DefaultResolver.LookupIPAddr
	}
	if dialer == nil {
		dialer = &net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("%w: split host port: %v", bizerr.SiteHostBlocked, err)
		}

		// Bare IP literals are checked directly without DNS (裸 IP 字面量直接校验)
		if literal, parseErr := netip.ParseAddr(host); parseErr == nil {
			unmapped := literal.Unmap()
			if IsBlockedIP(unmapped) {
				return nil, fmt.Errorf("%w: address %s blocked", bizerr.SiteHostBlocked, unmapped)
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(unmapped.String(), port))
		}

		ips, err := lookup(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("resolve host %s: %w", host, err)
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("resolve host %s: no addresses", host)
		}

		allowed := make([]netip.Addr, 0, len(ips))
		for _, ipAddr := range ips {
			parsed, ok := netip.AddrFromSlice(ipAddr.IP)
			if !ok {
				return nil, fmt.Errorf("%w: invalid resolved address", bizerr.SiteHostBlocked)
			}
			parsed = parsed.Unmap()
			if IsBlockedIP(parsed) {
				return nil, fmt.Errorf("%w: resolved address %s blocked", bizerr.SiteHostBlocked, parsed)
			}
			allowed = append(allowed, parsed)
		}

		var lastErr error
		for _, ip := range allowed {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}
