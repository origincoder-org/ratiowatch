// Display time is always Beijing time (UTC+8, no DST), independent of the browser time zone:
// with time `YYYY-MM-DD HH:mm:ss`, date only `YYYY-MM-DD`, clock time `HH:mm`. Never use toLocaleString.
// (展示时间统一北京时间，不随浏览器时区；带时间 YYYY-MM-DD HH:mm:ss，只到天 YYYY-MM-DD，时分 HH:mm；禁用 toLocaleString)
const CST_OFFSET = 8 * 3600
const pad = (n: number) => String(n).padStart(2, '0')

function cstParts(sec: number) {
  // Shift +8h then read the UTC fields (平移 8 小时后读 UTC 字段即北京时间)
  const d = new Date((Math.floor(sec) + CST_OFFSET) * 1000)
  return {
    date: `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`,
    clock: `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`,
    time: `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())}`,
  }
}

// 0 means "none" and shows as - (0 表示没有，显示成 -)
export function formatTime(sec: number): string {
  if (!sec) return '-'
  const p = cstParts(sec)
  return `${p.date} ${p.time}`
}

export const formatDate = (sec: number): string => (!sec ? '-' : cstParts(sec).date)

// Clock time `HH:mm` in Beijing time for compact sync timestamps (北京时间时分 HH:mm，用于紧凑展示更新时间)
export const formatClockTime = (sec: number): string => (!sec ? '-' : cstParts(sec).clock)

// Short month-day `MM-DD` extracted from `YYYY-MM-DD` biz_date (从 YYYY-MM-DD 业务日提取简短月日 MM-DD)
export function formatMonthDay(bizDate: string): string {
  const m = /^\d{4}-(\d{2}-\d{2})$/.exec(bizDate.trim())
  return m ? m[1]! : bizDate || '-'
}
