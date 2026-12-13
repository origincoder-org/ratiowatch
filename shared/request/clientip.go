package request

import (
	"net"
	"net/http"
	"net/netip"
)

// ClientIP returns the client address parsed strictly from req.RemoteAddr; an invalid Addr means unknown.
// Forwarding headers (X-Forwarded-For, X-Real-IP) are client-writable and never trusted, keeping access
// control and rate limiting fail-closed against spoofed headers.
// (仅从 req.RemoteAddr 解析用于访问控制与限频的客户端地址，无效值表示未知；绝不采信可伪造的转发头，安全走拒绝侧)
func ClientIP(req *http.Request) netip.Addr {
	if req == nil {
		return netip.Addr{}
	}
	return peerAddr(req.RemoteAddr)
}

func peerAddr(remote string) netip.Addr {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	return a.WithZone("").Unmap()
}
