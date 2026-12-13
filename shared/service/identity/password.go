package identity

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/origincoder-org/ratiowatch/shared/authx"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"golang.org/x/crypto/argon2"
)

const (
	// MinPasswordBytes and MaxPasswordBytes bound password length in bytes to prevent weak passwords and hashing DoS
	// (密码字节长度上下限：至少 8 字节保证基本强度，上限 72 字节防超长输入 DoS)
	MinPasswordBytes = 8
	MaxPasswordBytes = 72

	argonTime    uint32 = 1
	argonMemory  uint32 = 64 * 1024 // 64 MiB (64 MiB 内存成本)
	argonThreads uint8  = 4
	argonKeyLen  uint32 = 32
	argonSaltLen        = 16

	// Safety bounds when parsing stored PHC parameters so corrupted rows cannot trigger OOM or CPU hang
	// (解析落库 PHC 参数的安全边界，防止损坏行引发内存耗尽或长时间阻塞)
	minParsedMemory uint32 = 8 * 1024
	maxParsedMemory uint32 = 512 * 1024
	minParsedTime   uint32 = 1
	maxParsedTime   uint32 = 16
	minParsedThread uint8  = 1
	maxParsedThread uint8  = 16
	minParsedSalt          = 8
	minParsedHash          = 16
	maxParsedHash          = 128

	// purposePassword domain-separates password pre-hashing from session tokens under the same server pepper
	// (使用独立 purpose 将密码预哈希与会话令牌、验证码哈希彻底隔离)
	purposePassword authx.Purpose = "password"
)

// dummySalt is a fixed 16-byte salt used only to burn equivalent Argon2id work when a login email does not exist
// (固定 16 字节哑盐，仅在登录邮箱不存在时执行等量 Argon2id 运算以防时间侧信道枚举)
var dummySalt = [argonSaltLen]byte{
	0x64, 0x75, 0x6d, 0x6d, 0x79, 0x2d, 0x73, 0x61,
	0x6c, 0x74, 0x2d, 0x72, 0x61, 0x74, 0x69, 0x6f,
}

// ValidatePassword checks that password is valid UTF-8 and 8..72 bytes without trimming whitespace
// (校验密码为合法 UTF-8 且长度在 8..72 字节之间；绝不裁剪用户密码首尾空格)
func ValidatePassword(password string) error {
	if len(password) < MinPasswordBytes || len(password) > MaxPasswordBytes || !utf8.ValidString(password) {
		return fmt.Errorf("%w: password length must be %d..%d bytes", bizerr.InvalidField("password"), MinPasswordBytes, MaxPasswordBytes)
	}
	return nil
}

// HashPassword derives a peppered Argon2id PHC hash string using a fresh 16-byte random salt
// (混入服务端 auth.pepper 并生成独立 16 字节随机盐，输出标准 Argon2id PHC 字符串)
func HashPassword(password, pepper string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	hasher, err := authx.NewHasher(pepper)
	if err != nil {
		return "", fmt.Errorf("identity: init password hasher: %w", err)
	}
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("identity: generate password salt: %w", err)
	}
	peppered := hasher.Hash(purposePassword, password)
	sum := argon2.IDKey(peppered, salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return encodeArgon2PHC(argonMemory, argonTime, argonThreads, salt, sum), nil
}

// VerifyPassword verifies a plaintext password against a stored Argon2id PHC string in constant time
// (用同款 pepper 与常量时间比较校验明文密码是否匹配已存 Argon2id PHC 字符串)
func VerifyPassword(password, encodedHash, pepper string) (bool, error) {
	hasher, err := authx.NewHasher(pepper)
	if err != nil {
		return false, fmt.Errorf("identity: init password hasher: %w", err)
	}
	if len(password) < MinPasswordBytes || len(password) > MaxPasswordBytes || !utf8.ValidString(password) {
		runDummyArgon2(hasher)
		return false, nil
	}
	params, salt, expected, err := parseArgon2PHC(encodedHash)
	if err != nil {
		runDummyArgon2(hasher)
		return false, nil
	}
	peppered := hasher.Hash(purposePassword, password)
	actual := argon2.IDKey(peppered, salt, params.time, params.memory, params.threads, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

// runDummyArgon2 executes one full Argon2id derivation so non-existent emails have the same latency profile as wrong passwords
// (执行一次等成本哑 Argon2id 运算，使「邮箱不存在」与「密码错误」耗时接近，防止时间侧信道枚举)
func runDummyArgon2(hasher *authx.Hasher) {
	peppered := hasher.Hash(purposePassword, "dummy-timing-equalizer")
	_ = argon2.IDKey(peppered, dummySalt[:], argonTime, argonMemory, argonThreads, argonKeyLen)
}

type argon2Params struct {
	memory  uint32
	time    uint32
	threads uint8
}

func encodeArgon2PHC(memory, iterations uint32, threads uint8, salt, hash []byte) string {
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		memory,
		iterations,
		threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	)
}

func parseArgon2PHC(encoded string) (argon2Params, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return argon2Params{}, nil, nil, errors.New("invalid argon2id phc format")
	}
	if parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return argon2Params{}, nil, nil, errors.New("unsupported argon2id version")
	}

	var params argon2Params
	var seenM, seenT, seenP bool
	for _, kv := range strings.Split(parts[3], ",") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return argon2Params{}, nil, nil, errors.New("invalid argon2id param pair")
		}
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return argon2Params{}, nil, nil, errors.New("invalid argon2id param value")
		}
		switch k {
		case "m":
			params.memory = uint32(n)
			seenM = true
		case "t":
			params.time = uint32(n)
			seenT = true
		case "p":
			if n > 255 {
				return argon2Params{}, nil, nil, errors.New("invalid argon2id threads")
			}
			params.threads = uint8(n)
			seenP = true
		default:
			return argon2Params{}, nil, nil, errors.New("unknown argon2id param")
		}
	}
	if !seenM || !seenT || !seenP {
		return argon2Params{}, nil, nil, errors.New("missing argon2id params")
	}
	if params.memory < minParsedMemory || params.memory > maxParsedMemory ||
		params.time < minParsedTime || params.time > maxParsedTime ||
		params.threads < minParsedThread || params.threads > maxParsedThread {
		return argon2Params{}, nil, nil, errors.New("argon2id params out of bounds")
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < minParsedSalt {
		return argon2Params{}, nil, nil, errors.New("invalid argon2id salt")
	}
	hash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(hash) < minParsedHash || len(hash) > maxParsedHash {
		return argon2Params{}, nil, nil, errors.New("invalid argon2id hash")
	}
	return params, salt, hash, nil
}
