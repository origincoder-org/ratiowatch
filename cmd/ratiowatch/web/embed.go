package web

import (
	"embed"
	"io/fs"
	"net/http"
)

// The all: prefix keeps dot files; dist comes from pnpm build in cmd/ratiowatch/web, and the tracked
// dist/.gitkeep lets a fresh clone compile before the frontend is built
// (all: 前缀保留点号开头的文件；dist 由 cmd/ratiowatch/web 下执行 pnpm build 产出，入库的 dist/.gitkeep 让新克隆没构建前端也能编译)
//
//go:embed all:dist
var dist embed.FS

// Handler returns the default handler serving SSR public routes and the embedded SPA
// (返回默认站点配置的公开 SSR 与内嵌前端处理器)
func Handler() http.Handler {
	return Register(nil)
}

func embeddedDist() (fs.FS, bool) {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return sub, false
	}
	return sub, true
}
