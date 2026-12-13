package authx

// Purpose separates the kinds of secrets hashed with the same pepper. Each value is part
// of every stored hash of its kind, so changing one silently invalidates all of them
// (区分用同一个 pepper 哈希的各类秘密。每个取值都参与该类所有已存哈希，改了就会悄悄让它们全部失效)
type Purpose string

// Hash purposes; values are baked into stored hashes and never change (哈希用途；取值已写进存量哈希，永不修改)
const (
	PurposeSession  Purpose = "session"   // Session token (会话令牌)
	PurposePublicIP Purpose = "public_ip" // Public snapshot creator IP hash (公开快照创建者 IP 哈希)
)
