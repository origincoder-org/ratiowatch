// 字号下限 14px 的守门脚本：style.css 里没有 text-xs，这里再拦住绕过主题的写法
// （text-[12px]、font-size: 12px、:style 里写小字号）。pnpm lint 会跑它。
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'

const MIN = 14
const rules = [
  [/\btext-xs\b/g, () => 'text-xs 不存在（最小 text-sm = 14px）'],
  [/\btext-\[(\d+(?:\.\d+)?)px\]/g, (m) => Number(m[1]) < MIN && `text-[${m[1]}px] 小于 ${MIN}px`],
  [/\btext-\[(\d+(?:\.\d+)?)rem\]/g, (m) => Number(m[1]) * 16 < MIN && `text-[${m[1]}rem] 小于 ${MIN}px`],
  [
    /font-size\s*:\s*['"]?(\d+(?:\.\d+)?)px/g,
    (m) => Number(m[1]) < MIN && `font-size: ${m[1]}px 小于 ${MIN}px`,
  ],
  [/fontSize\s*:\s*['"]?(\d+(?:\.\d+)?)/g, (m) => Number(m[1]) < MIN && `fontSize: ${m[1]} 小于 ${MIN}px`],
]

const files = []
const walk = (d) => {
  for (const f of readdirSync(d)) {
    const p = join(d, f)
    if (statSync(p).isDirectory()) walk(p)
    else if (/\.(vue|ts|css)$/.test(f)) files.push(p)
  }
}
walk('src')

let bad = 0
for (const f of files) {
  readFileSync(f, 'utf8')
    .split('\n')
    .forEach((line, i) => {
      for (const [re, check] of rules) {
        for (const m of line.matchAll(re)) {
          const msg = check(m)
          if (msg) {
            bad++
            console.error(`${f}:${i + 1}: ${msg}`)
          }
        }
      }
    })
}
if (bad) {
  console.error(`\n字号检查失败：${bad} 处小于 ${MIN}px，见 README.md「设计 token」`)
  process.exit(1)
}
