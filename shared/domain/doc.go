// Package domain holds persisted business states: a dedicated type per column, explicit
// stable values with gaps (10 / 20 / 30), Valid and String, never iota. Every value here is
// stored or sent to clients, so a shipped number or string never changes; new values go after
// the existing ones. Business enums are added next to these as one file per concept
// (持久化业务状态：每个列一个专用类型、显式稳定取值并留空档（10 / 20 / 30）、Valid 和 String，不用 iota。
// 这里的值都会落库或返回给客户端，已发布的数字和字符串永远不改，新值往后排。业务枚举按概念一个文件加在旁边)
package domain
