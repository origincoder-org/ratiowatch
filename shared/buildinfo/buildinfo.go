// Package buildinfo stores binary build metadata injected at link time via -ldflags.
// (保存通过 -ldflags 注入的二进制构建信息，支持并发安全读写。)
package buildinfo

import "sync/atomic"

// Info holds the version, git commit and build timestamp of the running binary.
// (记录当前运行二进制的版本号、提交哈希与构建时间。)
type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Date    string `json:"date,omitempty"`
}

var current atomic.Pointer[Info]

// Set replaces the process-wide build metadata atomically.
// (原子更新进程级构建信息。)
func Set(version, commit, date string) {
	info := &Info{
		Version: version,
		Commit:  commit,
		Date:    date,
	}
	current.Store(info)
}

// Get returns a snapshot of the current build metadata.
// (并发安全地读取当前构建信息快照。)
func Get() Info {
	if p := current.Load(); p != nil {
		return *p
	}
	return Info{}
}
