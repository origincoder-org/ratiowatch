// Package webpages serves server-rendered public marketing and documentation pages along
// with machine-readable SEO/GEO endpoints and embedded static media (/robots.txt, /sitemap.xml,
// /llms.txt, /og-cover.png).
// (提供公开官网与文档的服务端渲染 HTML 页面，以及 robots.txt、sitemap.xml、llms.txt 与 OG 封面图)
package webpages

import "embed"

//go:embed templates/*.html
var templateFS embed.FS

//go:embed assets/site.css
var siteCSS string

//go:embed assets/site.js
var siteJS string

//go:embed assets/og-cover.png
var ogCoverPNG []byte
