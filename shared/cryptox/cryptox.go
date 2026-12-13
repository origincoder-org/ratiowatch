// Package cryptox seals small secrets at rest (secret settings) with AES-256-GCM under a keyring, so the master key can be rotated
// without re-encrypting everything at once
// (用 AES-256-GCM 和密钥环加密静态存储的小秘密（密文设置）；主密钥轮换时
// 不必一次重加密全部数据)
package cryptox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

const (
	version = "v1"
	keySize = 32 // AES-256 key length in bytes (AES-256 密钥字节数)
)

var (
	// ErrKey reports a master key that is not 32 bytes of base64 (主密钥不是 base64 编码的 32 字节)
	ErrKey = errors.New("cryptox: master key must be base64 of 32 bytes")
	// ErrUnknownKey reports a sealed value naming a key the keyring does not hold
	// (密文指向的主密钥不在密钥环里)
	ErrUnknownKey = errors.New("cryptox: sealed with a key that is not in the keyring")
	// ErrCorrupt reports a malformed or tampered value, or the wrong AAD
	// (密文格式错误、被篡改，或绑定的 AAD 不对)
	ErrCorrupt = errors.New("cryptox: sealed value is corrupt or bound to another context")
)

// Keyring seals with the current key and opens with any key it holds. Values are
// "v1.<key id>.<base64 nonce|ciphertext>", so each value names the key that sealed it
// (用当前主密钥加密，用环里任一主密钥解密。密文格式为「v1.<密钥 ID>.<base64(nonce|密文)>」，
// 每条密文自带加密它的密钥 ID)
type Keyring struct {
	current string
	keys    map[string]cipher.AEAD
}

// NewKeyring builds a keyring from key id → base64 key; current must be one of them.
// Keep retired keys here until every value sealed with them has been re-sealed
// (用「密钥 ID → base64 密钥」构造密钥环，current 必须在其中。旧密钥要一直保留，直到用它加密的
// 数据都已重新加密)
func NewKeyring(current string, keys map[string]string) (*Keyring, error) {
	if _, ok := keys[current]; !ok {
		return nil, fmt.Errorf("cryptox: current key %q not in keyring", current)
	}
	k := &Keyring{
		current: current,
		keys:    make(map[string]cipher.AEAD, len(keys)),
	}
	for id, b64 := range keys {
		if id == "" || strings.Contains(id, ".") {
			return nil, fmt.Errorf("cryptox: key id %q must be non-empty and contain no dot", id)
		}
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
		if err != nil || len(raw) != keySize {
			return nil, fmt.Errorf("key %q: %w", id, ErrKey)
		}
		block, err := aes.NewCipher(raw)
		if err != nil {
			return nil, fmt.Errorf("cryptox: key %q: %w", id, err)
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return nil, fmt.Errorf("cryptox: key %q: %w", id, err)
		}
		k.keys[id] = gcm
	}
	return k, nil
}

// Seal encrypts plaintext bound to aad. The aad names what the value belongs to (for
// example "setting:<setting key>"); opening with a different aad fails, so a ciphertext copied
// into another row cannot be used there
// (加密并绑定 aad。aad 表示这条密文属于谁（例如 "setting:<设置键>"），换一个 aad 就解不开，
// 所以把密文复制到别的行也用不了)
func (k *Keyring) Seal(plaintext []byte, aad string) (string, error) {
	gcm := k.keys[k.current]
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("cryptox: nonce: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, plaintext, []byte(aad))
	return version + "." + k.current + "." + base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Open decrypts a value sealed by any key in the keyring with the same aad
// (解密环里任一密钥、相同 aad 加密的值)
func (k *Keyring) Open(value, aad string) ([]byte, error) {
	parts := strings.SplitN(value, ".", 3)
	if len(parts) != 3 || parts[0] != version {
		return nil, ErrCorrupt
	}
	gcm, ok := k.keys[parts[1]]
	if !ok {
		return nil, ErrUnknownKey
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(raw) < gcm.NonceSize()+gcm.Overhead() {
		return nil, ErrCorrupt
	}
	n := gcm.NonceSize()
	out, err := gcm.Open(nil, raw[:n], raw[n:], []byte(aad))
	if err != nil {
		return nil, ErrCorrupt
	}
	return out, nil
}
