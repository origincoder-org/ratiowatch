package authx

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

// SessionTokenPrefix marks console session tokens so a leaked one is recognizable in
// logs and secret scanners (控制台会话令牌前缀，泄露时日志和密钥扫描能认出来)
const SessionTokenPrefix = "scs_"

// Hasher hashes secrets with HMAC-SHA256 under a server pepper. Session tokens and login
// codes are stored only as these hashes, so a database dump alone
// cannot be replayed or brute-forced offline
// (用服务端 pepper 做 HMAC-SHA256。会话令牌、验证码只存这个哈希，光拿到数据库
// 既不能重放，也不能离线暴力破解)
type Hasher struct {
	pepper []byte
}

// NewHasher builds a hasher; the pepper must be at least 32 bytes
// (构造哈希器；pepper 至少 32 字节)
func NewHasher(pepper string) (*Hasher, error) {
	if len(pepper) < 32 {
		return nil, fmt.Errorf("authx: pepper must be at least 32 bytes")
	}
	return &Hasher{pepper: []byte(pepper)}, nil
}

// Hash returns the keyed hash of purpose and value. The purpose keeps hashes of
// different secret kinds apart, so a code hash can never match a token hash
// (返回 purpose + value 的带密钥哈希。purpose 让不同种类的秘密互不相同，验证码的哈希
// 永远不会等于令牌的哈希)
func (h *Hasher) Hash(purpose Purpose, value string) []byte {
	m := hmac.New(sha256.New, h.pepper)
	m.Write([]byte(purpose))
	m.Write([]byte{0})
	m.Write([]byte(value))
	return m.Sum(nil)
}

// NewSessionToken returns a random console session token (返回随机的控制台会话令牌)
func NewSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("authx: session token: %w", err)
	}
	return SessionTokenPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}
