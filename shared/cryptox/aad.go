package cryptox

// AADKind names what a sealed value belongs to. A value sealed under one kind and id
// opens under no other, so a ciphertext copied to another row or column is useless; the
// strings are part of every stored ciphertext and never change
// (表示密文属于什么。某个类型和 ID 下加密的值，换任何别的都解不开，复制到别的行或列也没用；
// 这些字符串参与所有已存密文，永远不改)
type AADKind string

// AAD binds a sealed value to kind and id (把密文绑定到类型和 ID)
func AAD(kind AADKind, id string) string { return string(kind) + ":" + id }
