package webpages

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	// ratioMicroScale matches shared/domain.RatioScale (1.00x = 1,000,000) without importing shared/domain
	// (与 shared/domain.RatioScale 保持 1:1 一致的微倍率基准，避免跨包强耦合)
	ratioMicroScale int64 = 1_000_000
)

var cstZone = time.FixedZone("CST", 8*3600)

// FormatRatioMicros formats an int64 micro-ratio as a human-readable multiplier (e.g. 1500000 -> "1.50×")
// using pure integer arithmetic with zero floating-point rounding drift.
// (使用纯整数除法格式化 int64 微倍率为可读倍率串，最少保留两位小数，零浮点漂移)
func FormatRatioMicros(micros int64) string {
	return formatRatioMicrosSuffix(micros, "×")
}

// FormatRatioMicrosASCII formats an int64 micro-ratio using ASCII 'x' for bitmap OG image rendering
// (使用 ASCII 'x' 格式化微倍率，供纯 Go 点阵位图 OG 卡片渲染)
func FormatRatioMicrosASCII(micros int64) string {
	return formatRatioMicrosSuffix(micros, "x")
}

func formatRatioMicrosSuffix(micros int64, suffix string) string {
	if micros == 0 {
		return "0.00" + suffix
	}
	neg := micros < 0
	abs := micros
	if neg {
		abs = -abs
	}
	whole := abs / ratioMicroScale
	rem := abs % ratioMicroScale
	frac := fmt.Sprintf("%06d", rem)
	frac = strings.TrimRight(frac, "0")
	if len(frac) < 2 {
		frac = frac + strings.Repeat("0", 2-len(frac))
	}
	if neg {
		return fmt.Sprintf("-%d.%s%s", whole, frac, suffix)
	}
	return fmt.Sprintf("%d.%s%s", whole, frac, suffix)
}

// FormatInt64Grouped adds thousand separators to an int64 value (e.g. 1500000 -> "1,500,000")
// (为 int64 微倍率原值或计数添加千分位分隔符，便于透明核对)
func FormatInt64Grouped(v int64) string {
	neg := v < 0
	s := fmt.Sprintf("%d", v)
	if neg {
		s = s[1:]
	}
	n := len(s)
	if n <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	rem := n % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if n > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < n; i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// FormatDeltaBps formats an int64 basis-point delta (e.g. +5000 -> "+50.0%", -1500 -> "-15.0%", 0 -> "0.0%")
// using pure integer math (100 bps = 1.00%, 10 bps = 0.1%).
// (使用纯整数运算格式化万分比涨跌幅，+5000 bps -> "+50.0%")
func FormatDeltaBps(bps int64) string {
	if bps == 0 {
		return "0.0%"
	}
	sign := "+"
	abs := bps
	if bps < 0 {
		sign = "-"
		abs = -bps
	}
	// Round to nearest tenth of a percent using integer half-up rounding (整数四舍五入到 0.1%)
	tenths := (abs + 5) / 10
	whole := tenths / 10
	frac := tenths % 10
	return fmt.Sprintf("%s%d.%d%%", sign, whole, frac)
}

// FormatPercentRatio formats num/den as a percentage with one decimal using pure integer math
// (使用纯整数先乘后除格式化占比百分比，保留一位小数)
func FormatPercentRatio(num, den int) string {
	if den <= 0 || num <= 0 {
		return "0.0%"
	}
	tenths := (int64(num)*1000 + int64(den)/2) / int64(den)
	return fmt.Sprintf("%d.%d%%", tenths/10, tenths%10)
}

// FormatProtocolDisplay converts internal protocol keys into user-facing labels
// (将内部协议键转为规范展示名称)
func FormatProtocolDisplay(proto string) string {
	switch strings.ToLower(strings.TrimSpace(proto)) {
	case "sub2api":
		return "Sub2API"
	case "newapi":
		return "New API"
	default:
		if strings.TrimSpace(proto) == "" {
			return "Auto"
		}
		return proto
	}
}

// FormatCST formats a timestamp in Asia/Shanghai (UTC+8) as "2026-12-12 14:35:08 CST"
// (将时间戳格式化为北京时间全长串)
func FormatCST(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.In(cstZone).Format("2006-01-02 15:04:05 CST")
}

// FormatCSTShort formats a timestamp in Asia/Shanghai (UTC+8) as "12-12 14:35"
// (将时间戳格式化为北京时间短串，适用于公开榜表格列)
func FormatCSTShort(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.In(cstZone).Format("01-02 15:04")
}

// FormatCSTShortDash formats a timestamp in Asia/Shanghai (UTC+8) as "12-12 14:35",
// degrading safely to an em-dash "—" when t is zero.
// (将时间戳格式化为北京时间短串，零值时间安全降级为 "—")
func FormatCSTShortDash(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.In(cstZone).Format("01-02 15:04")
}

// SanitizeOfficialURL validates an external official URL, allowing only http:// or https://
// with a non-empty hostname and no embedded credentials so untrusted schemes are never rendered.
// (校验站点外部官网链接，仅允许带合法主机且不含认证信息的 http:// 或 https:// 地址，拦截非法协议注入)
func SanitizeOfficialURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n") {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	if u.Hostname() == "" || u.User != nil {
		return ""
	}
	return trimmed
}

// FormatDateUTC formats a non-zero timestamp as YYYY-MM-DD in UTC, falling back to fallbackDate
// (格式化真实更新时间为 UTC YYYY-MM-DD；零值时回退指定日期)
func FormatDateUTC(t time.Time, fallbackDate string) string {
	if t.IsZero() {
		return fallbackDate
	}
	return t.UTC().Format("2006-01-02")
}

// PluralizeEN formats an English count using singular when n == 1 (or -1) and plural otherwise
// (英文单复数格式化：数量为 1 时使用单数，其余使用复数)
func PluralizeEN(n int, singular, plural string) string {
	if n == 1 || n == -1 {
		return fmt.Sprintf("%d %s", n, singular)
	}
	return fmt.Sprintf("%d %s", n, plural)
}

// PluralizeInt64EN formats an int64 English count using singular when n == 1 (or -1) and plural otherwise
// (int64 计数英文单复数格式化：数量为 1 时使用单数，其余使用复数)
func PluralizeInt64EN(n int64, singular, plural string) string {
	if n == 1 || n == -1 {
		return fmt.Sprintf("%d %s", n, singular)
	}
	return fmt.Sprintf("%d %s", n, plural)
}

// StepChartPoint represents one SVG coordinate point for a 30-day step curve
// (30 天阶梯曲线上的单个 SVG 坐标点)
type StepChartPoint struct {
	X      int
	Y      int
	Date   string
	ValStr string
	IsHigh bool
	IsLast bool
}

// StepChartView holds pre-computed integer SVG geometry for a site's 30-day step curve
// (预计算的整数 SVG 几何数据，用于在单站档案页直接 SSR 输出阶梯曲线)
type StepChartView struct {
	HasData     bool
	AriaLabel   string
	YTopLabel   string
	YMidLabel   string
	YBotLabel   string
	AreaPath    string
	LinePath    string
	Points      []StepChartPoint
	XLabels     []StepChartAxisLabel
	RangeLabel  string
	LatestLabel string
}

// StepChartAxisLabel positions an X-axis date label in the SVG viewBox
// (阶梯曲线 X 轴日期刻度定位)
type StepChartAxisLabel struct {
	X      int
	Anchor string
	Text   string
	IsNow  bool
}

// BuildStepChartView converts genuine daily observation points into an integer-coordinate SVG step chart
// (将真实公开观测日数据转换为整数坐标 SVG 阶梯图，绝不伪造接入前数据点)
func BuildStepChartView(host string, points []PublicDailyPoint, isEN bool) StepChartView {
	if len(points) == 0 {
		return StepChartView{HasData: false}
	}

	const (
		leftX   = 72
		rightX  = 744
		topY    = 28
		bottomY = 168
	)

	minVal := points[0].MedianRatioMicros
	maxVal := points[0].MedianRatioMicros
	for _, p := range points {
		v := p.MedianRatioMicros
		if v <= 0 {
			v = p.MaxRatioMicros
		}
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}

	// Pad Y range by at least 0.10x so flat curves sit cleanly in the middle (为平直线留出上下边距)
	span := maxVal - minVal
	pad := span / 5
	if pad < 100_000 {
		pad = 100_000
	}
	yMin := minVal - pad
	if yMin < 0 {
		yMin = 0
	}
	yMax := maxVal + pad
	if yMax <= yMin {
		yMax = yMin + 200_000
	}
	yMid := yMin + (yMax-yMin)/2

	mapY := func(val int64) int {
		// Integer linear mapping from [yMin, yMax] to [bottomY, topY] (纯整数坐标映射)
		num := (val - yMin) * int64(bottomY-topY)
		den := yMax - yMin
		if den <= 0 {
			return (topY + bottomY) / 2
		}
		y := bottomY - int(num/den)
		if y < topY {
			return topY
		}
		if y > bottomY {
			return bottomY
		}
		return y
	}

	n := len(points)
	chartPts := make([]StepChartPoint, 0, n)
	for i, p := range points {
		val := p.MedianRatioMicros
		if val <= 0 {
			val = p.MaxRatioMicros
		}
		x := leftX
		if n == 1 {
			x = (leftX + rightX) / 2
		} else {
			x = leftX + (i*(rightX-leftX))/(n-1)
		}
		y := mapY(val)
		shortDate := p.BizDate
		if len(shortDate) >= 10 {
			shortDate = shortDate[5:10]
		}
		chartPts = append(chartPts, StepChartPoint{
			X:      x,
			Y:      y,
			Date:   shortDate,
			ValStr: FormatRatioMicros(val),
			IsHigh: p.MaxHikeBps > 0,
			IsLast: i == n-1,
		})
	}

	var lineBuf strings.Builder
	var areaBuf strings.Builder
	if n == 1 {
		pt := chartPts[0]
		fmt.Fprintf(&lineBuf, "M%d %d H%d", leftX, pt.Y, rightX)
		fmt.Fprintf(&areaBuf, "M%d %d H%d V%d H%d Z", leftX, pt.Y, rightX, bottomY, leftX)
	} else {
		fmt.Fprintf(&lineBuf, "M%d %d", chartPts[0].X, chartPts[0].Y)
		fmt.Fprintf(&areaBuf, "M%d %d", chartPts[0].X, chartPts[0].Y)
		for i := 1; i < n; i++ {
			// Step line: horizontal to next X, then vertical to next Y (阶梯线先水平再垂直)
			fmt.Fprintf(&lineBuf, " H%d V%d", chartPts[i].X, chartPts[i].Y)
			fmt.Fprintf(&areaBuf, " H%d V%d", chartPts[i].X, chartPts[i].Y)
		}
		fmt.Fprintf(&areaBuf, " V%d H%d Z", bottomY, chartPts[0].X)
	}

	// Select up to 4 evenly spaced X axis labels (均匀选取最多 4 个 X 轴日期刻度)
	xLabels := make([]StepChartAxisLabel, 0, 4)
	if n == 1 {
		xLabels = append(xLabels, StepChartAxisLabel{
			X:      chartPts[0].X,
			Anchor: "middle",
			Text:   chartPts[0].Date,
			IsNow:  true,
		})
	} else {
		indices := []int{0}
		if n >= 4 {
			indices = append(indices, n/3, (2*n)/3)
		} else if n == 3 {
			indices = append(indices, 1)
		}
		indices = append(indices, n-1)
		seen := make(map[int]bool, len(indices))
		for pos, idx := range indices {
			if seen[idx] {
				continue
			}
			seen[idx] = true
			anchor := "middle"
			if pos == 0 {
				anchor = "start"
			} else if pos == len(indices)-1 {
				anchor = "end"
			}
			xLabels = append(xLabels, StepChartAxisLabel{
				X:      chartPts[idx].X,
				Anchor: anchor,
				Text:   chartPts[idx].Date,
				IsNow:  idx == n-1,
			})
		}
	}

	aria := fmt.Sprintf("%s 近 30 天公开观测倍率阶梯走势图", host)
	rangeLabel := fmt.Sprintf("区间波动 %s → %s", FormatRatioMicros(minVal), FormatRatioMicros(maxVal))
	if isEN {
		aria = fmt.Sprintf("30-day public multiplier step curve for %s", host)
		rangeLabel = fmt.Sprintf("Observed range %s to %s", FormatRatioMicros(minVal), FormatRatioMicros(maxVal))
	}

	return StepChartView{
		HasData:     true,
		AriaLabel:   aria,
		YTopLabel:   FormatRatioMicros(yMax),
		YMidLabel:   FormatRatioMicros(yMid),
		YBotLabel:   FormatRatioMicros(yMin),
		AreaPath:    areaBuf.String(),
		LinePath:    lineBuf.String(),
		Points:      chartPts,
		XLabels:     xLabels,
		RangeLabel:  rangeLabel,
		LatestLabel: chartPts[n-1].ValStr,
	}
}

const radarDotWindowDays = 30

// RadarDailyDot represents one Beijing calendar day cell in the 30-day homepage inspection dot matrix
// (首页近 30 天客观巡检留痕点阵中的单个北京自然日格点)
type RadarDailyDot struct {
	BizDate  string
	Status   string // "empty", "ok", or "warn"
	IsLatest bool
	Title    string
}

// RadarRowView holds pre-formatted, localized presentation fields for one row in the homepage radar board
// (首页「全网公开观察站速览」全宽行列表的单行本地化渲染视图)
type RadarRowView struct {
	Host             string
	ProfileHref      string
	ProtocolLabel    string
	IsPartner        bool
	Verified         bool
	RatioRangeText   string
	GroupCountText   string
	ChangeBadgeText  string
	ChangeBadgeClass string
	ChangeSubText    string
	ObservedDaysText string
	LastOKText       string
	DailyDots        []RadarDailyDot
	DotsAriaLabel    string
	OfficialURL      string
	OfficialLinkRel  string
}

// BuildRadarDailyDots aligns genuine daily observation records onto the recent 30 Asia/Shanghai calendar days
// [today-29d .. today]. Dates before onboarding or without records remain "empty" and are never fabricated.
// (按最近 30 个北京自然日严格对齐真实采集记录，接入前或无记录日期一律保持 empty 绝不伪造)
func BuildRadarDailyDots(points []PublicDailyPoint, now time.Time, isEN bool) ([]RadarDailyDot, string) {
	byDate := make(map[string]PublicDailyPoint, len(points))
	for _, pt := range points {
		key := strings.TrimSpace(pt.BizDate)
		if key == "" {
			continue
		}
		if prev, exists := byDate[key]; exists {
			if pt.ChangeCount > prev.ChangeCount {
				prev.ChangeCount = pt.ChangeCount
			}
			if pt.MaxHikeBps > prev.MaxHikeBps {
				prev.MaxHikeBps = pt.MaxHikeBps
			}
			byDate[key] = prev
			continue
		}
		byDate[key] = pt
	}

	todayCST := now.In(cstZone)
	dots := make([]RadarDailyDot, 0, radarDotWindowDays)
	observedCount := 0
	warnCount := 0

	for i := 0; i < radarDotWindowDays; i++ {
		bizDate := todayCST.AddDate(0, 0, i-(radarDotWindowDays-1)).Format("2006-01-02")
		pt, ok := byDate[bizDate]

		status := "empty"
		isLatest := false
		var tip string
		if !ok {
			if isEN {
				tip = bizDate + ": Not observed"
			} else {
				tip = bizDate + "：未观测"
			}
		} else {
			observedCount++
			isLatest = i == radarDotWindowDays-1
			if pt.ChangeCount == 0 && pt.MaxHikeBps <= 0 {
				status = "ok"
				if isEN {
					tip = bizDate + ": Checked · No hike"
				} else {
					tip = bizDate + "：正常巡检 · 无涨价"
				}
			} else {
				status = "warn"
				warnCount++
				if isEN {
					tip = bizDate + ": Ratio change detected"
				} else {
					tip = bizDate + "：当日检测到倍率调价"
				}
			}
		}

		dots = append(dots, RadarDailyDot{
			BizDate:  bizDate,
			Status:   status,
			IsLatest: isLatest,
			Title:    tip,
		})
	}

	var ariaLabel string
	switch {
	case observedCount == 0:
		if isEN {
			ariaLabel = "30-day inspection trace: no daily records yet"
		} else {
			ariaLabel = "近 30 天巡检留痕：暂无日级观测记录"
		}
	case warnCount == 0:
		if isEN {
			ariaLabel = fmt.Sprintf("30-day inspection trace: %s observed, no hikes", PluralizeEN(observedCount, "day", "days"))
		} else {
			ariaLabel = fmt.Sprintf("近 30 天巡检留痕：已观测 %d 天，无涨价", observedCount)
		}
	default:
		if isEN {
			ariaLabel = fmt.Sprintf(
				"30-day inspection trace: %s observed, %s with ratio changes",
				PluralizeEN(observedCount, "day", "days"),
				PluralizeEN(warnCount, "day", "days"),
			)
		} else {
			ariaLabel = fmt.Sprintf("近 30 天巡检留痕：已观测 %d 天，其中 %d 天发生调价", observedCount, warnCount)
		}
	}

	return dots, ariaLabel
}

// BuildRadarRows prepares localized homepage radar rows in the exact neutral order supplied by the provider
// (按后端提供的客观顺序构造首页全宽观察站行列表视图，不附加主观评分或排名序号)
func BuildRadarRows(sites []PublicSiteSummary, now time.Time, isEN bool) []RadarRowView {
	if len(sites) == 0 {
		return nil
	}
	rows := make([]RadarRowView, 0, len(sites))
	for _, s := range sites {
		profileHref := "/site/" + url.PathEscape(s.Host)
		if isEN {
			profileHref = "/en" + profileHref
		}

		groupCountText := fmt.Sprintf("%d 个分组", s.GroupCount)
		if isEN {
			groupCountText = PluralizeEN(s.GroupCount, "group", "groups")
		}

		var changeBadgeText, changeBadgeClass, changeSubText string
		if s.MaxHikeBps30d > 0 {
			changeBadgeClass = "badge badge-up mono"
			if isEN {
				changeBadgeText = "Max " + FormatDeltaBps(s.MaxHikeBps30d)
			} else {
				changeBadgeText = "最高 " + FormatDeltaBps(s.MaxHikeBps30d)
			}
		} else {
			changeBadgeClass = "badge badge-down"
			if isEN {
				changeBadgeText = "30d zero hike"
			} else {
				changeBadgeText = "30 天零涨价"
			}
		}
		if s.Changes30d > 0 {
			if isEN {
				changeSubText = fmt.Sprintf("%s (30d)", PluralizeEN(s.Changes30d, "change", "changes"))
			} else {
				changeSubText = fmt.Sprintf("30 天变动 %d 次", s.Changes30d)
			}
		}

		observedDaysText := fmt.Sprintf("%d 天观测", s.ObservedDays)
		if isEN {
			observedDaysText = fmt.Sprintf("%dd observed", s.ObservedDays)
		}

		dots, dotsAria := BuildRadarDailyDots(s.DailyPoints, now, isEN)
		isPartner := s.IsFeaturedPartner || s.VerifiedBadge == PublicBadgeCommunitySponsor
		officialRel := "nofollow noopener noreferrer"
		if isPartner {
			officialRel = "sponsored noopener noreferrer"
		}

		rows = append(rows, RadarRowView{
			Host:             s.Host,
			ProfileHref:      profileHref,
			ProtocolLabel:    FormatProtocolDisplay(s.Protocol),
			IsPartner:        isPartner,
			Verified:         s.VerifiedBadge == PublicBadgeOfficialVerified,
			RatioRangeText:   FormatRatioMicros(s.MinRatioMicros) + " – " + FormatRatioMicros(s.MaxRatioMicros),
			GroupCountText:   groupCountText,
			ChangeBadgeText:  changeBadgeText,
			ChangeBadgeClass: changeBadgeClass,
			ChangeSubText:    changeSubText,
			ObservedDaysText: observedDaysText,
			LastOKText:       FormatCSTShortDash(s.LastOKAt),
			DailyDots:        dots,
			DotsAriaLabel:    dotsAria,
			OfficialURL:      SanitizeOfficialURL(s.OfficialURL),
			OfficialLinkRel:  officialRel,
		})
	}
	return rows
}
