package domain

import (
	"time"
)

// CST is Beijing time (UTC+8), the fixed timezone for daily ratio cutoff
// (北京时间 UTC+8，每日倍率切日口径的固定时区)
var CST = time.FixedZone("Asia/Shanghai", 8*3600)

// BizDateLayout is the canonical YYYY-MM-DD layout for biz_date columns and API responses
// (biz_date 库列和接口响应的统一日期格式)
const BizDateLayout = "2006-01-02"

// BizDate returns the YYYY-MM-DD business date of t in Beijing time
// (返回 t 按北京时间换算的业务日 YYYY-MM-DD)
func BizDate(t time.Time) string {
	return t.In(CST).Format(BizDateLayout)
}

// YesterdayBizDate returns the previous YYYY-MM-DD business date of t in Beijing time
// (返回 t 按北京时间换算的昨日业务日 YYYY-MM-DD)
func YesterdayBizDate(t time.Time) string {
	return t.In(CST).AddDate(0, 0, -1).Format(BizDateLayout)
}
