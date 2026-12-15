package notifier

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/cryptox"
	"github.com/origincoder-org/ratiowatch/shared/domain"
)

const (
	// aadAlertChannel binds channel ciphertexts to alert_channels so ciphertexts cannot be transplanted
	// (将渠道凭据密文绑定至 alert_channel 域，防止跨行或跨类型移植密文)
	aadAlertChannel cryptox.AADKind = "alert_channel"

	maxWebhookURLLen    = 2048
	maxChannelSecretLen = 512
)

// Config holds the plaintext credentials of one alert channel; it is sealed with cryptox before persistence
// (单个报警渠道的明文凭据结构，落库前经 cryptox 加密)
type Config struct {
	WebhookURL string `json:"webhook_url,omitempty"` // Webhook endpoint for WeCom / DingTalk / Feishu / Generic Webhook (企微 / 钉钉 / 飞书 / 通用 Webhook 地址)
	Secret     string `json:"secret,omitempty"`      // Optional signing secret for DingTalk / Feishu / Generic Webhook (钉钉 / 飞书 / 通用 Webhook 可选加签密钥)
	BotToken   string `json:"bot_token,omitempty"`   // Telegram bot API token (Telegram 机器人令牌)
	ChatID     string `json:"chat_id,omitempty"`     // Telegram target chat ID (Telegram 目标会话 ID)
}

// ChannelAAD constructs the AAD binding a ciphertext to its channel row ID and kind
// (构造绑定渠道 ID 与类型的 AAD)
func ChannelAAD(channelID string, kind domain.ChannelKind) string {
	return cryptox.AAD(aadAlertChannel, channelID+":"+kind.String())
}

// ValidateAndMask validates channel credentials according to kind and returns a safe display mask
// and whether a signing secret is set. Plaintext credentials never appear in maskedTarget
// (按渠道类型校验凭据合法性并返回脱敏展示摘要与是否配置加签密钥，绝不在摘要中暴露完整密钥)
func (s *Service) ValidateAndMask(kind domain.ChannelKind, raw Config) (clean Config, maskedTarget string, hasSecret bool, err error) {
	if !kind.Valid() {
		return Config{}, "", false, fmt.Errorf("%w: unsupported channel kind %d", bizerr.ChannelConfigInvalid, kind)
	}

	switch kind {
	case domain.ChannelKindWecom:
		webhook := strings.TrimSpace(raw.WebhookURL)
		parsed, vErr := s.validateWebhookURL(webhook)
		if vErr != nil {
			return Config{}, "", false, fmt.Errorf("%w: %v", bizerr.ChannelConfigInvalid, vErr)
		}
		clean = Config{WebhookURL: webhook}
		return clean, maskWebhookURL(parsed, "key"), false, nil

	case domain.ChannelKindDingTalk:
		webhook := strings.TrimSpace(raw.WebhookURL)
		parsed, vErr := s.validateWebhookURL(webhook)
		if vErr != nil {
			return Config{}, "", false, fmt.Errorf("%w: %v", bizerr.ChannelConfigInvalid, vErr)
		}
		secret := strings.TrimSpace(raw.Secret)
		if containsControlOrSpace(secret) {
			return Config{}, "", false, fmt.Errorf("%w: dingtalk secret contains whitespace or control chars", bizerr.ChannelConfigInvalid)
		}
		clean = Config{
			WebhookURL: webhook,
			Secret:     secret,
		}
		return clean, maskWebhookURL(parsed, "access_token"), secret != "", nil

	case domain.ChannelKindTelegram:
		token := strings.TrimSpace(raw.BotToken)
		chatID := strings.TrimSpace(raw.ChatID)
		if token == "" || chatID == "" || containsControlOrSpace(token) || containsControlOrSpace(chatID) {
			return Config{}, "", false, fmt.Errorf("%w: telegram bot_token and chat_id are required", bizerr.ChannelConfigInvalid)
		}
		if strings.ContainsAny(token, `/\?#`) {
			return Config{}, "", false, fmt.Errorf("%w: telegram bot_token contains illegal characters", bizerr.ChannelConfigInvalid)
		}
		clean = Config{
			BotToken: token,
			ChatID:   chatID,
		}
		return clean, maskTelegramChatID(chatID), false, nil

	case domain.ChannelKindFeishu:
		if containsControl(raw.WebhookURL) {
			return Config{}, "", false, fmt.Errorf("%w: webhook_url contains control chars", bizerr.ChannelConfigInvalid)
		}
		webhook := strings.TrimSpace(raw.WebhookURL)
		parsed, vErr := s.validateWebhookURL(webhook)
		if vErr != nil {
			return Config{}, "", false, fmt.Errorf("%w: %v", bizerr.ChannelConfigInvalid, vErr)
		}
		if containsControl(raw.Secret) {
			return Config{}, "", false, fmt.Errorf("%w: feishu secret contains control chars", bizerr.ChannelConfigInvalid)
		}
		secret := strings.TrimSpace(raw.Secret)
		if len(secret) > maxChannelSecretLen || containsControlOrSpace(secret) {
			return Config{}, "", false, fmt.Errorf("%w: feishu secret contains whitespace, control chars, or exceeds limit", bizerr.ChannelConfigInvalid)
		}
		clean = Config{
			WebhookURL: webhook,
			Secret:     secret,
		}
		return clean, maskWebhookURL(parsed, ""), secret != "", nil

	case domain.ChannelKindWebhook:
		if containsControl(raw.WebhookURL) {
			return Config{}, "", false, fmt.Errorf("%w: webhook_url contains control chars", bizerr.ChannelConfigInvalid)
		}
		webhook := strings.TrimSpace(raw.WebhookURL)
		parsed, vErr := s.validateWebhookURL(webhook)
		if vErr != nil {
			return Config{}, "", false, fmt.Errorf("%w: %v", bizerr.ChannelConfigInvalid, vErr)
		}
		if containsControl(raw.Secret) {
			return Config{}, "", false, fmt.Errorf("%w: webhook secret contains control chars", bizerr.ChannelConfigInvalid)
		}
		secret := strings.TrimSpace(raw.Secret)
		if len(secret) > maxChannelSecretLen {
			return Config{}, "", false, fmt.Errorf("%w: webhook secret exceeds limit", bizerr.ChannelConfigInvalid)
		}
		clean = Config{
			WebhookURL: webhook,
			Secret:     secret,
		}
		return clean, maskWebhookURL(parsed, ""), secret != "", nil
	}

	return Config{}, "", false, fmt.Errorf("%w: unsupported channel kind", bizerr.ChannelConfigInvalid)
}

// SealConfig marshals cfg with sonic and encrypts it using the keyring bound to (channelID, kind)
// (用 sonic 序列化凭据并经密钥环加密，绑定渠道 ID 与类型 AAD)
func (s *Service) SealConfig(channelID string, kind domain.ChannelKind, cfg Config) ([]byte, error) {
	if s.keyring == nil {
		return nil, fmt.Errorf("notifier: keyring is nil")
	}
	if channelID == "" || !kind.Valid() {
		return nil, fmt.Errorf("notifier: invalid channel id or kind for sealing")
	}
	plain, err := sonic.ConfigStd.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("notifier: marshal channel config: %w", err)
	}
	sealed, err := s.keyring.Seal(plain, ChannelAAD(channelID, kind))
	if err != nil {
		return nil, fmt.Errorf("notifier: seal channel config: %w", err)
	}
	return []byte(sealed), nil
}

// OpenConfig decrypts and unmarshals the sealed channel config bound to (channelID, kind)
// (按渠道 ID 与类型 AAD 解密并反序列化渠道凭据)
func (s *Service) OpenConfig(channelID string, kind domain.ChannelKind, cipherBytes []byte) (Config, error) {
	if s.keyring == nil {
		return Config{}, fmt.Errorf("notifier: keyring is nil")
	}
	if len(cipherBytes) == 0 {
		return Config{}, fmt.Errorf("notifier: empty config cipher")
	}
	plain, err := s.keyring.Open(string(cipherBytes), ChannelAAD(channelID, kind))
	if err != nil {
		return Config{}, fmt.Errorf("notifier: open channel config: %w", err)
	}
	var cfg Config
	if err := sonic.ConfigStd.Unmarshal(plain, &cfg); err != nil {
		return Config{}, fmt.Errorf("notifier: unmarshal channel config: %w", err)
	}
	return cfg, nil
}

func (s *Service) validateWebhookURL(raw string) (*url.URL, error) {
	if raw == "" || containsControlOrSpace(raw) {
		return nil, fmt.Errorf("webhook_url is required")
	}
	if len(raw) > maxWebhookURLLen {
		return nil, fmt.Errorf("webhook_url is too long")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("invalid webhook_url")
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("webhook_url must not contain userinfo")
	}
	if s.allowInsecureTest {
		if !strings.EqualFold(parsed.Scheme, "https") && !strings.EqualFold(parsed.Scheme, "http") {
			return nil, fmt.Errorf("webhook_url must use http or https")
		}
		return parsed, nil
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return nil, fmt.Errorf("webhook_url must use https")
	}
	if _, err := domain.NormalizeHost(parsed.Host); err != nil {
		return nil, fmt.Errorf("webhook_url host must be a public domain")
	}
	return parsed, nil
}

func containsControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f || unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func containsControlOrSpace(s string) bool {
	for _, r := range s {
		if r <= 0x20 || r == 0x7f || unicode.IsControl(r) || unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

// maskWebhookURL hides webhook secrets while keeping host and at most the last 4 chars of a long token
// (隐藏 Webhook 密钥，仅保留域名及足够长凭据的末 4 位)
func maskWebhookURL(u *url.URL, secretParam string) string {
	host := strings.ToLower(u.Host)
	if secretParam != "" {
		if val := u.Query().Get(secretParam); len(val) >= 8 {
			return host + "/..." + val[len(val)-4:]
		}
	}
	trimmedPath := strings.TrimRight(u.Path, "/")
	if idx := strings.LastIndex(trimmedPath, "/"); idx >= 0 {
		lastSeg := trimmedPath[idx+1:]
		if len(lastSeg) >= 12 {
			return host + "/..." + lastSeg[len(lastSeg)-4:]
		}
	}
	return host + "/***"
}

// maskTelegramChatID masks chat_id and never touches bot_token (仅脱敏展示 chat_id，绝不触碰 bot_token)
func maskTelegramChatID(chatID string) string {
	n := len(chatID)
	if n <= 4 {
		return "chat:***"
	}
	if n <= 8 {
		return "chat:***" + chatID[n-4:]
	}
	return "chat:" + chatID[:3] + "..." + chatID[n-4:]
}
